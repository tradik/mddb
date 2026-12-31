package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"mddb/internal/segmenter"
	"mddb/internal/segmenter/fakeservice"
)

// Whatever goes wrong at the service, the job says so in the words of the server,
// nothing is stored, and the service is told to forget the volume.
func TestSegmenterFailures(t *testing.T) {
	hold := make(chan struct{}) // never closed
	for name, c := range map[string]struct {
		reason string
		ruin   func(*Server, *fakeservice.Service)
	}{
		"no place":      {"busy", func(_ *Server, m *fakeservice.Service) { m.Status["POST job"] = http.StatusTooManyRequests }},
		"refusal":       {"refused", func(_ *Server, m *fakeservice.Service) { m.Status["POST job"] = http.StatusForbidden }},
		"redirect":      {"refused", func(_ *Server, m *fakeservice.Service) { m.Status["POST job"] = http.StatusTemporaryRedirect }},
		"wrong token":   {"refused", func(s *Server, _ *fakeservice.Service) { s.Dicom.Segmenter.Token = "other" }},
		"model failed":  {"failed", func(_ *Server, m *fakeservice.Service) { m.State = `{"state":"failed"}` }},
		"forgotten":     {"lost", func(_ *Server, m *fakeservice.Service) { m.Status["GET job"] = http.StatusNotFound }},
		"unknown state": {"invalidAnswer", func(_ *Server, m *fakeservice.Service) { m.State = `{"state":"SECRET"}` }},
		"no gzip":       {"invalidAnswer", func(_ *Server, m *fakeservice.Service) { m.Packed = func([]byte) []byte { return []byte("SECRET") } }},
		"cut off":       {"invalidAnswer", func(_ *Server, m *fakeservice.Service) { m.Numbers = func(b []byte) []byte { return b[1:] } }},
		"another grid": {"invalidAnswer", func(_ *Server, m *fakeservice.Service) {
			m.Line = func(l map[string]any) { l["grid"] = segmenter.Grid{Slices: 1, Rows: 1, Columns: 1} }
		}},
		"unlisted label": {"invalidAnswer", func(_ *Server, m *fakeservice.Service) { m.Label = func(int, int, int, int16) uint8 { return 200 } }},
		"too slow": {"timeout", func(s *Server, m *fakeservice.Service) {
			m.Hold, s.Dicom.Segmenter.Timeout = hold, 300*time.Millisecond
		}},
		"no service": {"unreachable", func(_ *Server, m *fakeservice.Service) { m.Close() }},
	} {
		t.Run(name, func(t *testing.T) {
			s, m := smtServer(t)
			c.ruin(s, m)
			job := smtRun(t, s, smtSeries)
			if got := job.Series[0]; job.State != dicomJobFailed || got.State != dicomJobFailed || got.Reason != c.reason || got.Message == "" || len(got.Masks) != 0 {
				t.Errorf("%+v", job)
			}
			noneOf(t, "the job", smtJSON(job), "SECRET", "127.0.0.1", m.Token)
			if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 0 || m.Jobs() != 0 {
				t.Errorf("%v %+v, %d volumes left", err, masks, m.Jobs())
			}
		})
	}
	if own := errors.New("the disk"); dicomSegmenterError(own) != own || dicomSegmenterError(nil) != nil {
		t.Error("an error of the server was taken for one of the service")
	}
	if reason, message := segmenterFailure(errors.New("the disk")); reason != "internal" || strings.Contains(message, "disk") {
		t.Errorf("%s %s", reason, message)
	}
}

// smtHeld starts a job the service does not finish until the returned channel is
// closed.
func smtHeld(t *testing.T, s *Server, m *fakeservice.Service, fields string) (id string, hold chan struct{}) {
	t.Helper()
	hold = make(chan struct{})
	m.Hold = hold
	id = smtStart(t, s, fields)
	smtWait(t, s, id, func(j *dicomSegmenterJobState) bool { return j.Series[0].Progress != nil })
	return id, hold
}

func TestSegmenterCancel(t *testing.T) {
	s, m := smtServer(t)
	id, hold := smtHeld(t, s, m, smtSeries)
	defer close(hold)
	if got := smtJob(t, s, id).Series[0]; got.State != dicomSeriesRunning || *got.Progress != 0.5 {
		t.Errorf("%+v", got)
	}
	// The same series again, and another one while there is one place.
	if refused := smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs",`+smtSeries+`}`, http.StatusConflict); refused["reason"] != "running" || refused["job"] != id {
		t.Errorf("%v", refused)
	}
	dscSeries(nil).store(t, s, "docs", regLater)
	rec := mskCall(t, s, "/v1/dicom/segmenter/run", "application/json", `{"collection":"docs","key":"`+regLater+`"}`)
	if refused := mskDecode[map[string]any](t, rec, http.StatusServiceUnavailable); refused["reason"] != "busy" || rec.Header().Get("Retry-After") != "60" {
		t.Errorf("%v", refused)
	}
	for body, status := range map[string]int{
		`{"collection":"docs","id":"` + id + `"}`:  http.StatusOK,
		`{"collection":"docs","id":"x"}`:           http.StatusNotFound,
		`{"collection":"docs"}`:                    http.StatusBadRequest,
		`{"collection":"other","id":"` + id + `"}`: http.StatusForbidden,
	} {
		if rec := mskCall(t, s, "/v1/dicom/segmenter/cancel", "application/json", body); rec.Code != status {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	job := smtWait(t, s, id, func(j *dicomSegmenterJobState) bool { return j.State != dicomJobRunning })
	if job.State != dicomJobCancelled || job.Series[0].State != dicomJobCancelled || job.FinishedAt == "" || m.Jobs() != 0 {
		t.Errorf("%+v", job)
	}
	if rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/segmenter/job?collection=docs&id=x", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("%d", rec.Code)
	}
}

// A server that shuts down ends its jobs and takes no more.
func TestSegmenterStops(t *testing.T) {
	s, m := smtServer(t)
	if s.segmenterJobs.any() {
		t.Error("there is no job yet")
	}
	id, hold := smtHeld(t, s, m, smtSeries)
	defer close(hold)
	if !s.segmenterJobs.any() {
		t.Error("there is a job")
	}
	s.segmenterJobs.stop()
	if job := smtJob(t, s, id); job.State != dicomJobCancelled || m.Jobs() != 0 {
		t.Errorf("%+v", job)
	}
	if refused := smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs",`+smtSeries+`}`, http.StatusServiceUnavailable); refused["reason"] != "busy" {
		t.Errorf("%v", refused)
	}
}

// What changed while the model was working counts.
func TestSegmenterChangesDuringAJob(t *testing.T) {
	t.Run("permission", func(t *testing.T) {
		s, m := smtServer(t)
		id, hold := smtHeld(t, s, m, smtSeries)
		s.Mode = ModeRead
		close(hold)
		job := smtWait(t, s, id, func(j *dicomSegmenterJobState) bool { return j.State != dicomJobRunning })
		if job.State != dicomJobFailed || job.Series[0].Message == "" {
			t.Errorf("%+v", job)
		}
	})
	t.Run("series", func(t *testing.T) {
		s, m := smtServer(t)
		id, hold := smtHeld(t, s, m, smtSeries)
		dscSeries(func(c *serSeries) {
			for i := range c.slices {
				c.slices[i].RescaleIntercept += 7
			}
		}).store(t, s, "docs", serKey)
		close(hold)
		job := smtWait(t, s, id, func(j *dicomSegmenterJobState) bool { return j.State != dicomJobRunning })
		if got := m.Received(); job.State != dicomJobDone || len(got) != 2 || slices.Equal(got[0].Values, got[1].Values) {
			t.Errorf("%d volumes: %+v", len(got), job)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		s, m := smtServer(t)
		id, hold := smtHeld(t, s, m, smtSeries)
		if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
			t.Fatal(err)
		}
		close(hold)
		if job := smtWait(t, s, id, func(j *dicomSegmenterJobState) bool { return j.State != dicomJobRunning }); job.State != dicomJobFailed {
			t.Errorf("%+v", job)
		}
	})
}

// smtResult is a result the service gave for the series, with a run to store it.
func smtResult(t *testing.T, s *Server) (*dicomSegmenterRun, *segmenter.Result, string) {
	t.Helper()
	client, err := s.segmenter()
	if err != nil {
		t.Fatal(err)
	}
	job := &dicomSegmenterJob{dicomSegmenterJobState: dicomSegmenterJobState{Collection: "docs", Series: []dicomSegmenterSeries{newSegmenterSeries(serKey)}}, cancel: func() {}}
	r := &dicomSegmenterRun{s: s, client: client, job: job}
	var result *segmenter.Result
	digest := ""
	err = s.readDicomSeries(t.Context(), "docs", serKey, func(d *dicomSeries) error {
		digest = dicomSeriesDigest(d.manifest)
		v, err := s.outgoingVolume(d, "", false)
		if err == nil {
			result, err = client.Segment(t.Context(), v, nil)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, result, digest
}

func smtAlice(t *testing.T) context.Context {
	return context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
}

func TestSegmenterStoreErrors(t *testing.T) {
	s, _ := smtServer(t)
	r, result, digest := smtResult(t, s)
	if err := r.store(smtAlice(t), 0, result, "another"); !errors.Is(err, errDicomMaskStale) {
		t.Errorf("%v", err)
	}
	if err := r.store(t.Context(), 0, result, digest); !errors.Is(err, errDicomForbidden) {
		t.Errorf("%v", err)
	}
	gone, cancel := context.WithCancel(smtAlice(t))
	cancel()
	if err := r.store(gone, 0, result, digest); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	empty := &segmenter.Result{Structures: []segmenter.Structure{{Label: 1, Name: "bone"}}}
	if err := r.store(smtAlice(t), 0, empty, digest); err != nil || len(r.job.Series[0].NotStored) != 1 {
		t.Errorf("%v %+v", err, r.job.Series[0])
	}
	if err := r.store(smtAlice(t), 0, result, digest); err != nil || len(r.job.Series[0].Masks) != 1 {
		t.Errorf("%v %+v", err, r.job.Series[0])
	}
	closeStorage(t, s, "docs")
	if err := r.keep(smtAlice(t), 0, &dicomNewMask{label: "x", slug: "x"}); err == nil {
		t.Error("stored in a closed database")
	}
}

// Two structures that mean the same organ are both kept under their own names,
// and names that come out equal do not overwrite each other.
func TestSegmenterNamesOfStructures(t *testing.T) {
	c := &dicomSegmenterConfig{Names: map[string]string{"a part": "liver"}}
	named, problems := c.nameStructures(&segmenter.Result{Model: segmenter.Model{ID: "m"}, Structures: []segmenter.Structure{
		{Label: 1, Name: "Liver", Voxels: 5}, {Label: 2, Name: "part_a", Voxels: 5}, {Label: 3, Name: "x-1", Voxels: 5}, {Label: 4, Name: "x 1", Voxels: 5}, {Label: 5, Name: "骨", Voxels: 5},
	}})
	if len(problems) != 0 || len(named) != 5 {
		t.Fatalf("%+v %+v", named, problems)
	}
	slugs := map[string]bool{}
	for _, n := range named {
		slugs[n.slug] = true
		if n.organ != "" || n.structure() != "model:"+n.Name {
			t.Errorf("%+v", n)
		}
	}
	if len(slugs) != 5 {
		t.Errorf("%v", slugs)
	}
	if modelSlug(segmenter.Model{ID: "m", Version: "1"}) == modelSlug(segmenter.Model{ID: "m", Version: "2"}) {
		t.Error("two versions share their masks")
	}
	if got := labelsOf([]dicomSegmented{{Structure: segmenter.Structure{Label: 9}}, {Structure: segmenter.Structure{Label: 2}}}); !slices.Equal(got, []uint8{2, 9}) {
		t.Errorf("%v", got)
	}
}

func TestSegmenterForgetsOldJobs(t *testing.T) {
	var jobs dicomSegmenterJobs
	for range dicomKeptJobs + 3 {
		job := &dicomSegmenterJob{dicomSegmenterJobState: dicomSegmenterJobState{Collection: "c"}, cancel: func() {}}
		if err := jobs.add(job, 1); err != nil {
			t.Fatal(err)
		}
		jobs.finish(job)
	}
	running := &dicomSegmenterJob{dicomSegmenterJobState: dicomSegmenterJobState{Collection: "c"}, cancel: func() {}}
	if err := jobs.add(running, 1); err != nil || len(jobs.of("c")) != dicomKeptJobs+1 {
		t.Errorf("%v, %d jobs", err, len(jobs.of("c")))
	}
	jobs.finish(running)
}

func TestSegmenterIsPatient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tries := 0
		err := patiently(t.Context(), func() error {
			if tries++; tries < 3 {
				return errDicomSegmentBusy
			}
			return nil
		})
		if err != nil || tries != 3 {
			t.Errorf("%v after %d", err, tries)
		}
		short, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := patiently(short, func() error { return errDicomSegmentBusy }); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%v", err)
		}
	})
}
