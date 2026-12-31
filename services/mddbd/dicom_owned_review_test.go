package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The sequences the second security review found (R-03, R-04, R-05), end to
// end.

// ownHook is an endpoint that keeps what it is sent.
func ownHook(t *testing.T) (url string, bodies chan string) {
	t.Helper()
	t.Setenv("MDDB_WEBHOOK_ALLOW_PRIVATE", "true")
	bodies = make(chan string, 100)
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- r.URL.String() + " " + r.Header.Get("X-Who") + " " + string(body)
	}))
	t.Cleanup(hook.Close)
	return hook.URL, bodies
}

// ownNext is the next body the endpoint is sent that holds text.
func ownNext(t *testing.T, bodies chan string, text string) string {
	t.Helper()
	for deadline := time.After(10 * time.Second); ; {
		select {
		case body := <-bodies:
			if strings.Contains(body, text) {
				return body
			}
		case <-deadline:
			t.Fatalf("nothing with %q arrives", text)
		}
	}
}

// R-03: renaming a study over MCP or REST made its identifiers readable.
func TestReviewKindKeepsIdentifiersHidden(t *testing.T) {
	e := s3Identified(t)
	study := e2eHistory[0].studyKey()
	rename := map[string]any{"collection": "scans", "filter_meta": map[string]any{"kind": []any{dicomKindStudy}}, "meta": map[string]any{"kind": []any{"note"}}}
	e.tool("clinician", "update_where", rename)
	e.call("clinician", http.MethodPost, "/v1/documents:updateWhere", `{"collection":"scans","filterMeta":{"kind":["dicomStudy"]},"meta":{"kind":["note"]}}`)
	for tool, args := range map[string]map[string]any{
		"search_documents":  {"collection": "scans", "include_content": false},
		"get_document_meta": {"collection": "scans", "key": study, "lang": "en_US"},
	} {
		text := e.tool("clinician", tool, args).Content[0].Text
		allOf(t, tool, text, "subjectId", dicomKindStudy)
		noneOf(t, tool, text, s3Private...)
	}
}

// R-03: a finding renamed to a note went to the embedding provider.
func TestReviewKindKeepsFindingsHere(t *testing.T) {
	s, p := embedServer(t, false)
	addTestDoc(t, s, "c", "k", "en", "red", map[string][]string{metaKind: {dicomKindFinding}})
	mcpCall(s, "update_where", map[string]any{"collection": "c", "filter_meta": map[string]any{"kind": []any{dicomKindFinding}}, "meta": map[string]any{"kind": []any{"note"}}})
	if _, err := s.RunWhere(WhereUpdate, WhereRequest{Collection: "c", FilterMeta: map[string][]string{metaKind: {dicomKindFinding}}, Meta: map[string][]string{metaKind: {"note"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.reindexVectors(t.Context(), "c", true, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the queue", func() bool { return s.IndexingStatus("c").PendingEmbeddings == 0 })
	if n := p.textCalls.Load(); n != 0 {
		t.Errorf("%d texts sent", n)
	}
}

// R-04: after an ordinary write named another subject, that subject's slices
// joined the series.
func TestReviewSubjectCannotBeRewritten(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "A"}, impFile(1)), 200)
	other := map[string]string{"subjectId": "B"}
	impWant(t, impUpload(t, s, other, impFile(2)), http.StatusConflict)
	mcpCall(s, "update_where", map[string]any{"collection": "docs", "filter_meta": map[string]any{"subjectId": []any{"A"}},
		"meta": map[string]any{"subjectId": []any{"B"}, "burnedIn": []any{"no"}, "recognizable": []any{"no"}}})
	impWant(t, impUpload(t, s, other, impFile(2)), http.StatusConflict)
	impMeta(t, impDoc(t, s, impSeriesKey), "subjectId", "A")
	impMeta(t, impDoc(t, s, impSeriesKey), "sliceCount", "1")
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "A"}, impFile(2)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "subjectId", "A")
	impMeta(t, impDoc(t, s, impSeriesKey), "sliceCount", "2")
	// The pixels say it too, whatever the documents say.
	for _, key := range []string{impStudyKey, impSeriesKey} {
		meta := impDoc(t, s, key).Meta
		meta[dicomMetaSubjectID] = []string{"B"}
		addTestDoc(t, s, "docs", key, "en_US", "x", meta)
	}
	answer := impWant(t, impUpload(t, s, other, impFile(3)), http.StatusConflict)
	allOf(t, "the import", answer.Error, "another subject")
	r, err := s.openVolume("docs", genID("docs", impSeriesKey, "en_US"))
	if err != nil || r.manifest.SubjectId != "A" || len(r.manifest.Slices) != 2 {
		t.Fatalf("the pixels: %+v %v", r, err)
	}
	// Left behind without documents, they do not join the next subject's.
	for _, key := range []string{impSeriesKey, impStudyKey} {
		if err := s.deleteDocumentInternal("docs", key, "en_US"); err != nil {
			t.Fatal(err)
		}
	}
	cmpStoredVolume(t, s, genID("docs", impSeriesKey, "en_US"), cmpHeader(nil), make([]uint16, 100))
	impWant(t, impUpload(t, s, other, impFile(3)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "sliceCount", "1")
}

// R-05: a webhook registered over MCP received the identifiers MCP withholds.
func TestReviewWebhookWithholdsIdentifiers(t *testing.T) {
	url, bodies := ownHook(t)
	operatorURL, operatorBodies := ownHook(t)
	e := s3Identified(t)
	if r := e.tool("clinician", "register_webhook", map[string]any{"collection": "scans", "url": url, "events": []any{"doc.added", "doc.updated"}}); r.IsError {
		t.Fatal(r.Content[0].Text)
	}
	e.want(http.StatusOK, http.MethodPost, "/v1/webhooks", `{"collection":"scans","url":"`+operatorURL+`","events":["doc.updated"]}`, nil)
	study := `"key":"` + e2eHistory[0].studyKey() + `"`
	touch := func(value string) {
		t.Helper()
		e.want(http.StatusOK, http.MethodPost, "/v1/documents:updateWhere", `{"collection":"scans","filterMeta":{"kind":["dicomStudy"]},"meta":{"seen":["`+value+`"]}}`, nil)
	}
	touch("1")
	body := ownNext(t, bodies, study)
	allOf(t, "the MCP client's hook", body, "subjectId", `"seen"`)
	noneOf(t, "the MCP client's hook", body, append(s3Private, dicomIdentifierKeys...)...)
	allOf(t, "the operator's hook", ownNext(t, operatorBodies, study), s3Private...)
	// Other documents, and a server that lets MCP clients see them, as ever.
	e.want(http.StatusOK, http.MethodPost, "/v1/add", `{"collection":"scans","key":"dog","lang":"en_US","contentMd":"x","meta":{"kind":["note"],"patientName":["Rex the dog"]}}`, nil)
	allOf(t, "a note", ownNext(t, bodies, `"key":"dog"`), "Rex the dog")
	e.s.Dicom.McpIdentifiers = true
	touch("2")
	allOf(t, "with the setting on", ownNext(t, bodies, study), s3Private...)
}
