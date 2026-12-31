package main

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

// A stored study belongs to one subject: a series that arrives later under
// another subject ID is refused, and what is stored stays as it was. After the
// study was deleted, the same upload is stored for the new subject.
func TestDicomEndToEndStudyKeepsOneSubject(t *testing.T) {
	e := e2eStart(t)
	c := e2eHistory[0]
	stored := e.imported("scans", c.files(0, 2)...).Studies[0]
	send := func() e2eReply {
		body, contentType := covJMultipart(t, map[string]string{"collection": "scans", "subjectId": "case-17"},
			[]covJFile{{"a", c.file(3, dicomElement{0x0020, 0x000E, "UI", "2.25.7299"})}})
		return e.send("clinician", http.MethodPost, e.rest.URL+"/v1/upload", contentType, body)
	}
	reply := send()
	if reply.status != http.StatusConflict {
		t.Fatalf("%d %s, want 409", reply.status, reply.body)
	}
	allOf(t, "the refusal", string(reply.body), "another subject")
	noneOf(t, "the refusal", string(reply.body), stored.SubjectID, "case-17", "2.25.")
	for _, key := range []string{stored.Key, stored.Series[0].Key} {
		if subject := e2eStoredSubject(t, e, key); subject != stored.SubjectID {
			t.Errorf("a document belongs to %q now", subject)
		}
	}
	if _, err := e.s.loadDocByRef("scans", dicomSeriesKey(c.studyUID(), "2.25.7299"), dicomDocumentLang); !errors.Is(err, errDocNotFound) {
		t.Errorf("the refused series: %v", err)
	}
	e.want(http.StatusOK, http.MethodPost, "/v1/documents:deleteWhere",
		fmt.Sprintf(`{"collection":"scans","filterMeta":{"studyInstanceUid":[%q]}}`, c.studyUID()), nil)
	if reply := send(); reply.status != http.StatusOK {
		t.Errorf("after the study was deleted: %d %s", reply.status, reply.body)
	}
	if subject := e2eStoredSubject(t, e, stored.Key); subject != "case-17" {
		t.Errorf("the study belongs to %q", subject)
	}
}

// e2eStoredSubject is the subject a stored document names.
func e2eStoredSubject(t *testing.T, e *e2eEnv, key string) string {
	t.Helper()
	doc, err := e.s.loadDocByRef("scans", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	return first(doc.Meta[dicomMetaSubjectID])
}
