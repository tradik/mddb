package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	json "mddb/internal/jsonx"
	"mddb/internal/segmenter"
)

func TestSegmenterStoresMasks(t *testing.T) {
	s, m := smtServer(t)
	m.Table = append(m.Table, segmenter.Structure{Label: 3, Name: "Something else"}, segmenter.Structure{Label: 9, Name: "spleen"}, segmenter.Structure{Label: 4, Name: "table"})
	box := m.Label
	m.Label = func(slice, row, column int, hu int16) uint8 {
		switch {
		case slice == 0 && row == 2:
			return 3
		case slice == 1 && row == 0:
			return 4
		}
		return box(slice, row, column, hu)
	}
	s.Dicom.Segmenter.Names = map[string]string{"table": ""}
	job := smtRun(t, s, smtSeries)
	series := &job.Series[0]
	if job.State != dicomJobDone || job.FinishedAt == "" || series.State != dicomJobDone || series.Model == nil || *series.Model != m.Model || len(series.Masks) != 2 || series.Progress != nil {
		t.Fatalf("%+v", job)
	}
	if want := []dicomSegmenterProblem{{"spleen", "empty", "the model found no voxel of it"}, {"table", "leftOut", "the operator left this structure out"}}; !slices.Equal(series.NotStored, want) {
		t.Errorf("%+v", series.NotStored)
	}
	kidney, other := series.Masks[0], series.Masks[1]
	if kidney.Organ != "leftKidney" || kidney.Label != "Left kidney" || kidney.VoxelCount != mskBoxVoxels || kidney.VolumeMm3 == nil || *kidney.Confidence != 0.8 || kidney.Incomplete {
		t.Errorf("%+v", kidney)
	}
	if other.Organ != "" || other.Label != "Something else" || other.Structure != "model:Something else" || !other.Incomplete || !strings.HasSuffix(other.Key, "-something-else") {
		t.Errorf("%+v", other)
	}
	doc, err := s.loadDocByRef("docs", kidney.Key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	meta := dicomMeta(doc.Meta)
	for key, want := range map[string]string{
		dicomMetaMethod: dicomMaskOfSegmenter, dicomMetaModelID: "test model", dicomMetaModelVersion: "1", dicomMetaModelContract: "1", dicomMetaStructure: "leftKidney",
		dicomMetaOrgan: "leftKidney", dicomMetaReviewStatus: dicomReviewCandidate, dicomMetaConfidence: "0.8", dicomMetaSubjectID: "CASE-17", dicomMetaLocated: "",
	} {
		if meta.text(key) != want {
			t.Errorf("%s: %q, want %q", key, meta.text(key), want)
		}
	}
	if at, err := time.Parse(time.RFC3339, meta.text(dicomMetaModelMadeAt)); err != nil || time.Since(at) > time.Hour || !strings.Contains(doc.ContentMD, "outlined by the model test model, version 1") {
		t.Errorf("%v %s", err, doc.ContentMD)
	}
	// They are masks like the others.
	mask, err := s.loadDicomMask(t.Context(), "docs", kidney.Key)
	if err != nil || mask.Mask.Count() != mskBoxVoxels || !mask.Mask.At(2, 5, 6) || mask.Mask.At(0, 0, 0) {
		t.Errorf("%v", err)
	}
	for _, line := range timRead(t, s) {
		if line.Source != dicomSourceSegmenter || line.Model == nil || line.SegmentedAt == "" || line.Located != "" || !line.Current || line.Structure == "" {
			t.Errorf("%+v", line)
		}
	}
	// The service keeps nothing.
	if m.Jobs() != 0 {
		t.Errorf("%d volumes are left", m.Jobs())
	}
}

// Only values and geometry leave, and each time is recorded.
func TestSegmenterSendsNothingElse(t *testing.T) {
	s, m := smtServer(t)
	events := auditedDuring(t, s, func() { smtRun(t, s, smtSeries) })
	got := m.Received()
	if len(got) != 1 {
		t.Fatalf("%d volumes", len(got))
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(got[0].Line), &line); err != nil || len(line) != 5 {
		t.Errorf("%v %s", err, got[0].Line)
	}
	noneOf(t, "the request", got[0].Line+smtJSON(got[0].Header), dscSecrets...)
	if g := got[0].Grid; g.Slices != serSlices || g.ColumnStepMm != [3]float64{0.5, 0, 0} || g.SliceStepMm != [3]float64{0, 0, 2} {
		t.Errorf("%+v", g)
	}
	// Padding arrives as air.
	if got[0].Values[0] != segmenter.Outside || got[0].Values[(2*serRows+5)*serCols+6] != serDense {
		t.Errorf("%d", got[0].Values[0])
	}
	sent := 0
	for _, e := range events {
		if e.Action != "dicom.segmenter.send" {
			continue
		}
		sent++
		var d dicomAuditDetail
		if err := json.Unmarshal([]byte(e.Detail), &d); err != nil || e.Actor != "alice" || e.Collection != "docs" || d.SubjectID != "CASE-17" ||
			d.Host != strings.TrimPrefix(m.URL, "http://") || d.SeriesRef != dicomSeriesRef("docs", serKey) {
			t.Errorf("%+v", e)
		}
		noneOf(t, "the event", e.Detail+e.Resource, "2.25", m.Token)
	}
	if sent != 1 {
		t.Errorf("%d events: %+v", sent, events)
	}
}

func TestSegmenterOnAStudy(t *testing.T) {
	s, m := smtServer(t)
	job := smtRun(t, s, `"study":"`+smtStudy+`"`)
	if job.State != dicomJobDone || job.Study != smtStudy || len(job.Series) != 2 || len(m.Received()) != 1 {
		t.Fatalf("%+v", job)
	}
	for _, series := range job.Series {
		if series.Key == smtOther && (series.State != dicomSeriesSkipped || series.Reason != dicomReasonNotCT || series.Message == "") || series.Key == serKey && series.State != dicomJobDone {
			t.Errorf("%+v", series)
		}
	}
	// Nothing to send at all.
	smtMeta(t, s, serKey, map[string]string{dicomMetaBodyPart: "HEAD"})
	refused := smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs","study":"`+smtStudy+`"}`, http.StatusConflict)
	if messages, _ := refused["messages"].([]any); refused["reason"] != "noSeries" || len(messages) != 2 {
		t.Errorf("%v", refused)
	}
	smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs","study":"dicom/none"}`, http.StatusNotFound)
	// A person may send a head on purpose.
	if job := smtRun(t, s, smtSeries+`,"allowRecognizable":true`); job.State != dicomJobDone {
		t.Errorf("%+v", job)
	}
}

func TestSegmenterStatus(t *testing.T) {
	s, m := smtServer(t)
	m.Table = append(m.Table, segmenter.Structure{Label: 1, Name: "bone"}, segmenter.Structure{Label: 2, Name: "table"})
	m.Info = map[string]any{"embeddingDimension": 5}
	s.Dicom.Segmenter.Names = map[string]string{"table": ""}
	ask := func() *dicomSegmenterStatus {
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/segmenter?collection=docs", nil, nil)
		noneOf(t, "the status", rec.Body.String(), "127.0.0.1", m.Token)
		return mskDecode[*dicomSegmenterStatus](t, rec, http.StatusOK)
	}
	first, second := smtRun(t, s, smtSeries).ID, smtRun(t, s, smtSeries).ID
	got := ask()
	if !got.Ready || *got.Model != m.Model || got.EmbeddingDimension != 5 || got.ContractVersion != 1 || got.MaxJobs != 1 || got.Problem != "" ||
		!slices.Equal(got.Structures, []dicomSegmenterMeaning{{"kidney_left", "leftKidney", true}, {"bone", "", true}, {"table", "", false}}) {
		t.Errorf("%+v", got)
	}
	if len(got.Jobs) != 2 || got.Jobs[0].ID != second || got.Jobs[1].ID != first {
		t.Errorf("%+v", got.Jobs)
	}
	if other := s.segmenterJobs.of("other"); len(other) != 0 {
		t.Errorf("%+v", other)
	}
	if !s.FeaturesList().DicomSegmenter {
		t.Error("the feature is not listed")
	}
	m.Status["GET info"] = http.StatusTeapot
	if got = ask(); got.Ready || got.Model != nil || got.Problem == "" || len(got.Jobs) != 2 {
		t.Errorf("%+v", got)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.segmenterStatus(gone, &dicomSegmenterRequest{Collection: "docs"}); err == nil {
		t.Error("the client left")
	}
}

// Nothing is sent until every condition holds.
func TestSegmenterIsOffUntilItIsConfigured(t *testing.T) {
	s, m := smtServer(t)
	run := func(status int, reason string) {
		t.Helper()
		if got := smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs",`+smtSeries+`}`, status); got["reason"] != reason {
			t.Errorf("%v, want %s", got, reason)
		}
	}
	s.Dicom.Segmenter.URL = ""
	run(http.StatusConflict, "notConfigured")
	if s.FeaturesList().DicomSegmenter {
		t.Error("the feature is listed")
	}
	if rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/segmenter?collection=docs", nil, nil); rec.Code != http.StatusConflict {
		t.Errorf("%d", rec.Code)
	}
	t.Setenv("MDDB_OUTBOUND_ALLOW_PRIVATE", "false") // TestMain allows it for the whole binary
	s.Dicom.Segmenter.URL = "https://10.1.2.3"
	run(http.StatusConflict, "notConfigured")
	s.Dicom.Segmenter.URL = m.URL
	auth := s.AuthManager
	s.AuthManager, s.Dicom.AllowNoAuth = nil, true
	run(http.StatusForbidden, "noAuth")
	s.AuthManager = auth
	smtMeta(t, s, serKey, map[string]string{dicomMetaBodyPart: "HEAD"})
	run(http.StatusConflict, "recognizable")
	dscSeries(func(c *serSeries) { c.meta[dicomMetaBurnedIn] = dicomBurnedInYes }).store(t, s, "docs", serKey)
	run(http.StatusConflict, "burnedIn")
	if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	dscSeries(func(c *serSeries) { c.header.Geometry = nil }).store(t, s, "docs", serKey)
	run(http.StatusConflict, "geometry")
	smtRefused(t, s, "/v1/dicom/segmenter/run", `{"collection":"docs","key":"dicom/none"}`, http.StatusNotFound)
	for _, body := range []string{`{"collection":"docs"}`, `{"collection":"docs","key":"a","study":"b"}`} {
		smtRefused(t, s, "/v1/dicom/segmenter/run", body, http.StatusBadRequest)
	}
	if len(m.Received()) != 0 {
		t.Error("something was sent")
	}
	s.Mode = ModeRead
	if _, err := s.runSegmenter(t.Context(), &dicomSegmenterRunRequest{Collection: "docs", Key: serKey}); err == nil {
		t.Error("a job on a server that stores nothing")
	}
	if _, err := s.cancelSegmenterJob(t.Context(), &dicomSegmenterCancelRequest{dicomSegmenterJobRequest{"docs", "1"}}); err == nil {
		t.Error("cancelled by somebody who may only read")
	}
	for _, q := range []dicomRequest{&dicomSegmenterRequest{}, &dicomSegmenterJobRequest{Collection: "docs"}} {
		if q.validate() == nil {
			t.Errorf("%T: nothing is missing", q)
		}
	}
}

func TestSegmenterTools(t *testing.T) {
	s, m := smtServer(t)
	ts := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRW}
	ctx := context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
	call := func(name string, args map[string]any) string {
		t.Helper()
		args["collection"] = "docs"
		text, err := ts.mcpCallTool(ctx, name, args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return text
	}
	s.Dicom.McpSegmenter = true
	if text := call("dicom_segmenter", map[string]any{}); !strings.Contains(text, `"ready":true`) {
		t.Error(text)
	}
	var job dicomSegmenterJobState
	if err := json.Unmarshal([]byte(call("dicom_segmenter_run", map[string]any{"key": serKey})), &job); err != nil {
		t.Fatal(err)
	}
	smtWait(t, s, job.ID, func(j *dicomSegmenterJobState) bool { return j.State == dicomJobDone })
	for _, name := range []string{"dicom_segmenter_job", "dicom_segmenter_cancel"} {
		if text := call(name, map[string]any{"id": job.ID}); !strings.Contains(text, `"state":"done"`) {
			t.Errorf("%s: %s", name, text)
		}
	}
	// A tool cannot send a head.
	smtMeta(t, s, serKey, map[string]string{dicomMetaBodyPart: "HEAD"})
	if _, err := ts.mcpCallTool(ctx, "dicom_segmenter_run", map[string]any{"collection": "docs", "key": serKey, "allowRecognizable": true}); err == nil || len(m.Received()) != 1 {
		t.Errorf("%v", err)
	}
}
