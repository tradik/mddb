package main

import (
	"net/http"
	"testing"
	"time"

	json "mddb/internal/jsonx"
	"mddb/internal/segmenter"
	"mddb/internal/segmenter/fakeservice"
)

const (
	smtStudy = "dicom/2.25.1"
	smtOther = "dicom/2.25.1/2.25.99" // an X-ray image, which cannot be sent
)

// smtConnect connects a server to a model that a test controls.
func smtConnect(t *testing.T, s *Server) *fakeservice.Service {
	t.Helper()
	m := fakeservice.New()
	t.Cleanup(m.Close)
	t.Cleanup(s.segmenterJobs.stop)
	m.Token = "segmenter-word"
	s.Dicom.Segmenter = dicomSegmenterConfig{MaxJobs: 1, Config: segmenter.Config{URL: m.URL, Token: m.Token, Poll: time.Millisecond}}
	return m
}

// smtServer holds a study with a CT that has every kind of metadata, and an X-ray
// image. The model calls the box of the CT a left kidney.
func smtServer(t *testing.T) (*Server, *fakeservice.Service) {
	t.Helper()
	s := dicomTestServer(t)
	dscSeries(func(c *serSeries) { c.meta[metaParent] = smtStudy }).store(t, s, "docs", serKey)
	xray := serXray()
	xray.meta[metaParent] = smtStudy
	xray.store(t, s, "docs", smtOther)
	addTestDoc(t, s, "docs", smtStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"CASE-17"}})
	m := smtConnect(t, s)
	m.Table = []segmenter.Structure{{Label: 7, Name: "kidney_left", Confidence: new(0.8)}}
	m.Label = func(_, _, _ int, hu int16) uint8 {
		if hu == serDense {
			return 7
		}
		return 0
	}
	return s, m
}

// smtStart starts a job and returns its id.
func smtStart(t *testing.T, s *Server, fields string) string {
	t.Helper()
	// The answer names series by key, as the timeline does.
	job := mskDecode[*dicomSegmenterJobState](t, mskCall(t, s, "/v1/dicom/segmenter/run", "application/json", `{"collection":"docs",`+fields+`}`), http.StatusAccepted)
	if job.ID == "" || job.State != dicomJobRunning || job.StartedAt == "" {
		t.Fatalf("%+v", job)
	}
	return job.ID
}

func smtJob(t *testing.T, s *Server, id string) *dicomSegmenterJobState {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/segmenter/job?collection=docs&id="+id, nil, nil)
	return mskDecode[*dicomSegmenterJobState](t, rec, http.StatusOK)
}

// smtWait waits until a job is ready.
func smtWait(t *testing.T, s *Server, id string, ready func(*dicomSegmenterJobState) bool) *dicomSegmenterJobState {
	t.Helper()
	for range 6000 {
		if job := smtJob(t, s, id); ready(job) {
			return job
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the job did not get there: %+v", smtJob(t, s, id))
	return nil
}

// smtRun runs a job to its end.
func smtRun(t *testing.T, s *Server, fields string) *dicomSegmenterJobState {
	t.Helper()
	return smtWait(t, s, smtStart(t, s, fields), func(j *dicomSegmenterJobState) bool { return j.State != dicomJobRunning })
}

const smtSeries = `"key":"` + serKey + `"`

// smtRefused sends a request that is refused.
func smtRefused(t *testing.T, s *Server, path, body string, status int) map[string]any {
	t.Helper()
	return mskDecode[map[string]any](t, mskCall(t, s, path, "application/json", body), status)
}

// smtMeta changes metadata of a stored document; an empty value removes a key.
func smtMeta(t *testing.T, s *Server, key string, change map[string]string) {
	t.Helper()
	doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range change {
		if doc.Meta[name] = []string{value}; value == "" {
			delete(doc.Meta, name)
		}
	}
	addTestDoc(t, s, "docs", key, dicomDocumentLang, doc.ContentMD, doc.Meta)
}

func smtJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}
