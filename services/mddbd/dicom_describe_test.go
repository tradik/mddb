package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/audit"
	"mddb/internal/describe"
	"mddb/internal/storage"
)

func TestDescribeStoresTheText(t *testing.T) {
	s, m := dscServer(t)
	made := dscMade(t, s, "")
	if made.Text != dscText || made.Model != "eyes-1" || made.Language != "en" || made.SeriesKey != serKey || made.Disclaimer != dicomDescribeDisclaimer ||
		made.ReviewStatus != dicomReviewCandidate || made.Warning != "" || len(made.SliceIndexes) != serSlices || made.Window.Width < 1 ||
		time.Since(time.Unix(made.CreatedAt, 0)) > time.Hour || !strings.HasPrefix(made.Key, serKey+"/descriptions/") {
		t.Errorf("%+v", made)
	}
	doc, err := s.loadDocByRef("docs", made.Key, dicomDocumentLang)
	if err != nil || doc.ContentMD != dscText {
		t.Fatalf("%+v %v", doc, err)
	}
	meta := dicomMeta(doc.Meta)
	for key, want := range map[string]string{
		metaKind: "dicomDescription", metaParent: serKey, dicomMetaSubjectID: "CASE-17", dicomMetaStudyUID: "2.25.1", dicomMetaStudyDate: "2025-01-10",
		dicomMetaDescribeModel: "eyes-1", dicomMetaSliceIndexes: "0", dicomMetaTextLanguage: "en", dicomMetaOrientation: "standard", dicomMetaDisclaimer: dicomDescribeDisclaimer,
		dicomMetaReviewStatus: "candidate",
	} {
		if meta.text(key) != want {
			t.Errorf("%s: %q, want %q", key, meta.text(key), want)
		}
	}
	if meta[dicomMetaPatientName] != nil || meta.text(dicomMetaSeriesDigest) == "" {
		t.Errorf("%v", meta)
	}

	// The timeline lists both, the older first, and says when they are stale.
	m.answer = `{"choices":[{"message":{"content":"Again."}}]}`
	time.Sleep(2 * time.Millisecond)
	dscMade(t, s, "")
	addTestDoc(t, s, "docs", "dicom/2.25.1", dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"CASE-17"}})
	listed := func() []dicomDescriptionInfo {
		series, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
		if err != nil {
			t.Fatal(err)
		}
		series.Meta[metaParent] = []string{"dicom/2.25.1"}
		addTestDoc(t, s, "docs", serKey, dicomDocumentLang, "A series.", series.Meta)
		line, err := s.dicomTimeline(t.Context(), &dicomTimelineRequest{Collection: "docs", SubjectID: "CASE-17"})
		if err != nil {
			t.Fatal(err)
		}
		return line.Studies[0].Series[0].Descriptions
	}
	got := listed()
	if len(got) != 2 || got[0].Text != dscText || got[1].Text != "Again." || got[0].Stale || got[0].Disclaimer == "" {
		t.Fatalf("%+v", got)
	}
	dscSeries(func(c *serSeries) { c.place(0, 2, 4, 6, 8, 10, 12) }).store(t, s, "docs", serKey) // one slice more
	if got = listed(); !got[0].Stale {
		t.Errorf("%+v", got[0])
	}
	if got := newDicomDescriptionInfo(&storage.Doc{Meta: map[string][]string{dicomMetaSliceIndexes: {"x", "3"}}}); len(got.SliceIndexes) != 1 || got.Window.Width != 0 {
		t.Errorf("metadata that cannot be read: %+v", got)
	}
}

// Describing is off until every switch is on, and says which one is not.
// MDDB_DICOM_ALLOW_NO_AUTH serves the module, but no image leaves.
// What the model's service says stays out of the answer and of the log.
func TestDescribeWhenTheModelFails(t *testing.T) {
	s, m := dscServer(t)
	log := &e2eTranscript{}
	standard := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(standard)
	fails := func(name, text string) {
		t.Helper()
		rec := dscCall(t, s, "")
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), text) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
		noneOf(t, name, rec.Body.String()+log.String(), "ECHO", "describe-key", "127.0.0.1", "2.25", "base64", "PHANTOM")
	}
	m.status, m.answer = http.StatusTooManyRequests, "ECHO data:image/png;base64,AAAA"
	fails("refused", `"providerStatus":429`)
	if !strings.Contains(log.String(), "status=429") {
		t.Errorf("the log: %s", log)
	}
	m.status, m.answer = http.StatusOK, "ECHO"
	fails("nonsense", "no text")
	m.answer = `{"choices":[{"message":{"content":"\u0007"}}]}`
	fails("an empty text", "no text")
	t.Setenv("MDDB_DESCRIBE_TIMEOUT_MS", "20")
	m.before = func() { time.Sleep(200 * time.Millisecond) }
	fails("too slow", "in time")
	m.Close()
	fails("gone", "cannot be reached")
	if docs, err := s.dicomDocsByMeta("docs", dicomKindDescription, map[string][]string{metaParent: {serKey}}); err != nil || len(docs) != 0 {
		t.Errorf("%d descriptions were stored, %v", len(docs), err)
	}
}

func TestDescribeOneAtATime(t *testing.T) {
	s, m := dscServer(t)
	var second *httptest.ResponseRecorder
	m.before = func() { second = dscCall(t, s, "") }
	dscMade(t, s, "")
	if second.Code != http.StatusServiceUnavailable || second.Header().Get("Retry-After") != "15" {
		t.Errorf("%d %v", second.Code, second.Header())
	}
	m.before = nil
	dscMade(t, s, "")
}

// While the model writes, the client can leave and the series can go.
func TestDescribeWhenThingsChangeMeanwhile(t *testing.T) {
	s, m := dscServer(t)
	m.before = func() {
		if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
			t.Error(err)
		}
	}
	if rec := dscCall(t, s, ""); rec.Code != http.StatusNotFound {
		t.Errorf("series deleted: %d %s", rec.Code, rec.Body)
	}
	dscSeries(nil).store(t, s, "docs", serKey)
	model, err := s.describingModel()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	m.before = func() {
		cancel()
		// An answer sent at once can still win against the cancellation.
		time.Sleep(200 * time.Millisecond)
	}
	if _, err := askDescribingModel(ctx, model, "", "", []describe.Image{}); dicomErrorStatus(err) != http.StatusRequestTimeout {
		t.Errorf("the client left: %v", err)
	}
	m.before = nil
	mskConfigure(t, s, &CollectionConfig{Quota: &CollectionQuota{MaxDocuments: 1}})
	if rec := dscCall(t, s, ""); rec.Code < 400 || rec.Code == http.StatusInternalServerError {
		t.Errorf("over the quota: %d %s", rec.Code, rec.Body)
	}
}

// A stored default configuration decides, and an incomplete one is not completed
// from the environment.
func TestDescribeStoredConfiguration(t *testing.T) {
	s, m := dscServer(t)
	save := func(c EmbeddingConfig) {
		t.Helper()
		c.ID, c.Name, c.Kind, c.Provider, c.IsDefault = "d1", "Eyes", ConfigKindDescribe, "http", true
		if err := s.SaveEmbeddingConfig(&c); err != nil {
			t.Fatal(err)
		}
	}
	save(EmbeddingConfig{APIURL: m.URL, APIKey: "stored-key", Model: "eyes-2", TimeoutMs: 5000})
	if made := dscMade(t, s, ""); made.Model != "eyes-2" || m.header.Get("Authorization") != "Bearer stored-key" {
		t.Errorf("%+v %v", made, m.header)
	}
	m.bodies = nil
	save(EmbeddingConfig{APIURL: m.URL, Model: "eyes-2"})
	dscRefused(t, "without a key", m, dscCall(t, s, ""), http.StatusConflict, "notConfigured", "kind describe")
}

// The audit log says who sent how many images to which model, also when it
// failed.
func TestDescribeIsAudited(t *testing.T) {
	s, m := dscServer(t)
	event := audit.AuditEvent{Actor: "alice", Action: "dicom.describe", Resource: "/v1/dicom/describe", Collection: "docs", Result: "ok", IP: "192.0.2.1"}
	for _, c := range []struct {
		fields string
		status int
		result string
		sent   dicomSentImages
	}{
		{`,"count":3`, http.StatusOK, "ok", dicomSentImages{3, "eyes-1"}},
		{`,"count":2`, http.StatusBadGateway, "fail", dicomSentImages{2, "eyes-1"}},
		{`,"count":99`, http.StatusBadRequest, "fail", dicomSentImages{}},
	} {
		if c.status == http.StatusBadGateway {
			m.status = http.StatusInternalServerError
		}
		var rec *httptest.ResponseRecorder
		events := auditedDuring(t, s, func() { rec = dscCall(t, s, c.fields) })
		// The write guard adds its own event for every writing route.
		events = slices.DeleteFunc(events, func(e audit.AuditEvent) bool { return strings.HasPrefix(e.Action, "write.") })
		if rec.Code != c.status {
			t.Fatalf("%s: %d %s", c.fields, rec.Code, rec.Body)
		}
		detail := dicomAuditDetail{Status: c.status, dicomSentImages: c.sent}
		if c.status != http.StatusBadRequest {
			detail.SubjectID = "CASE-17"
		}
		event.Result = c.result
		wantDicomEvent(t, c.fields, events, event, detail)
		noneOf(t, "the event", fmt.Sprint(events), dscText)
	}
}

// Erasing a subject takes the descriptions along, and an ordinary write cannot
// change what they say about their origin.
func TestDescribedSubjectIsErased(t *testing.T) {
	s, _ := dscServer(t)
	made := dscMade(t, s, "")
	write := func(meta string) *httptest.ResponseRecorder {
		return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/add", strings.NewReader(
			`{"collection":"docs","key":"`+made.Key+`","lang":"en_US","contentMd":"Reviewed text.","meta":{`+meta+`}}`), nil)
	}
	for _, meta := range []string{`"disclaimer":["none"]`, `"describeModel":["a person"]`, `"kind":["note"]`} {
		if rec := write(meta); rec.Code != http.StatusConflict {
			t.Errorf("%s: %d %s", meta, rec.Code, rec.Body)
		}
	}
	if rec := write(`"reviewStatus":["confirmed"]`); rec.Code != http.StatusOK {
		t.Errorf("a review: %d %s", rec.Code, rec.Body)
	}
	if _, err := s.RunWhere(WhereDelete, WhereRequest{Collection: "docs", FilterMeta: map[string][]string{dicomMetaSubjectID: {"CASE-17"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadDocByRef("docs", made.Key, dicomDocumentLang); !errors.Is(err, errDocNotFound) {
		t.Errorf("%v", err)
	}
}

func TestCleanModelText(t *testing.T) {
	for text, want := range map[string]string{
		" a\r\n\tb\x00\x1b[31m\u202ec\xff ": "a\n\tb[31mc", strings.Repeat("ż", dicomMaxModelText): strings.Repeat("ż", dicomMaxModelText/2),
		"x" + strings.Repeat("ż", dicomMaxModelText): "x" + strings.Repeat("ż", dicomMaxModelText/2-1),
	} {
		if got := cleanModelText(text); got != want {
			t.Errorf("%.40q: %.40q", text, got)
		}
	}
	if errors.Is(dicomModelError(errors.New("x")), describe.ErrInvalidResponse) {
		t.Error("the cause is passed on")
	}
}
