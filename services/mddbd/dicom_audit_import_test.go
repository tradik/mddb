package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/audit"
	json "mddb/internal/jsonx"
)

// importEvents are the events of uploads done by call: each is checked for
// what all have in common and given as "result status subject collection".
func importEvents(t *testing.T, s *Server, call func()) []string {
	t.Helper()
	var out []string
	for _, e := range dicomEvents(auditedDuring(t, s, call)) {
		var d dicomAuditDetail
		if err := json.Unmarshal([]byte(e.Detail), &d); err != nil {
			t.Fatal(err)
		}
		if e.Action != "dicom.import" || e.Resource != "/v1/upload" || e.Actor != "alice" || e.IP != "192.0.2.1" || e.Key != "" {
			t.Errorf("event %+v", e)
		}
		raw, _ := json.Marshal(e)
		noneOf(t, "the event", string(raw), "2.25", "PHANTOM", "SECRET")
		out = append(out, strings.Join([]string{e.Result, http.StatusText(d.Status), d.SubjectID, e.Collection}, "|"))
	}
	return out
}

func wantEvents(t *testing.T, name string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n got %q\nwant %q", name, got, want)
	}
}

func TestDicomImportIsAudited(t *testing.T) {
	s := impServer(t)
	otherStudy := dicomElement{0x0020, 0x000D, "UI", "2.25.99"}
	upload := func(want int, fields map[string]string, files ...[]byte) func() {
		return func() { impWant(t, impUpload(t, s, fields, files...), want) }
	}
	case17, case18 := map[string]string{"subjectId": "case-17"}, map[string]string{"subjectId": "case-18"}

	wantEvents(t, "two studies", importEvents(t, s, upload(200, case17, impFile(1), impFile(1, impOtherSeries), impFile(1, otherStudy))),
		"ok|OK|case-17|docs", "ok|OK|case-17|docs")
	// The caller's attempt, not whose study it is.
	wantEvents(t, "a study of another subject", importEvents(t, s, upload(409, case18, impFile(2))), "fail|Conflict|case-18|docs")
	wantEvents(t, "stored next to refused", importEvents(t, s, upload(200, case18, impFile(1),
		impFile(1, dicomElement{0x0020, 0x000D, "UI", "2.25.100"}))), "fail|Conflict|case-18|docs", "ok|OK|case-18|docs")
	many := impJPEG(1, impOtherSeries, dicomElement{0x0028, 0x0008, "IS", "4001"})
	wantEvents(t, "one series of two", importEvents(t, s, upload(200, case17, impFile(3), many)), "ok|OK|case-17|docs")

	// Refused as a whole: nobody knows whose images they were.
	wantEvents(t, "no permission on the form's collection", importEvents(t, s, func() {
		impUpload(t, s, map[string]string{"collection": "secret"}, impFile(1))
	}), "fail|Forbidden||secret")
	wantEvents(t, "metadata the import sets", importEvents(t, s, upload(400, map[string]string{"meta": `{"kind":["x"]}`}, impFile(1))), "fail|Bad Request||docs")
	wantEvents(t, "no image", importEvents(t, s, upload(400, case17, impFile(1, dicomElement{0x7FE0, 0x0010, "OW", ""}))), "fail|Bad Request||docs")
	var release []func()
	for range dicomMaxImports {
		give, err := takeDicomImportSlot()
		if err != nil {
			t.Fatal(err)
		}
		release = append(release, give)
	}
	wantEvents(t, "busy", importEvents(t, s, upload(503, case17, impFile(1))), "fail|Service Unavailable||docs")
	for _, give := range release {
		give()
	}

	// Refused before the form is read: it may have held DICOM.
	post := func(query, body string) func() {
		return func() {
			r := httptest.NewRequest(http.MethodPost, "/v1/upload"+query, strings.NewReader(body))
			r.Header.Set("Content-Type", mskFormType)
			asUser(alice, http.HandlerFunc(s.handleUpload)).ServeHTTP(httptest.NewRecorder(), r)
		}
	}
	wantEvents(t, "no permission", importEvents(t, s, post("?collection=secret", "")), "fail|Forbidden||secret")
	limit := s.Dicom.MaxUploadBytes
	s.Dicom.MaxUploadBytes = -uploadBodyLimit + 100
	wantEvents(t, "too large", importEvents(t, s, post("?collection=docs", mskForm("docs", "", "", strings.Repeat("x", 1000)))),
		"fail|Request Entity Too Large||docs")
	s.Dicom.MaxUploadBytes = limit

	// Not DICOM: an ordinary upload, stored or refused.
	markdown := covJFile{"a.md", []byte("x")}
	wantEvents(t, "markdown", importEvents(t, s, func() {
		impPost(t, s, nil, markdown)
		impPost(t, s, map[string]string{"meta": "{"}, markdown)
	}))
	wantEvents(t, "markdown nobody looked at", importEvents(t, s, func() {
		impPost(t, s, map[string]string{"collection": "secret"}, markdown)
	}), "fail|Forbidden||secret")
}

// An import that ends early: the studies before the end are stored, the rest
// share the fate of the request.
func TestDicomImportCutShortIsAudited(t *testing.T) {
	s := impServer(t)
	result := &dicomImportResult{imported: []*dicomImportStudy{{subject: "A", status: 200}, {subject: "B"}}}
	r := httptest.NewRequest(http.MethodPost, "/v1/upload?collection=docs", nil)
	r = r.WithContext(asContext(alice))
	wantEvents(t, "cut short", importEvents(t, s, func() { s.auditDicomUpload(r, result, 500) }),
		"ok|OK|A|docs", "fail|Internal Server Error|B|docs")

	// The stored study cannot be read: the import fails.
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "case-17"}, impFile(1)), 200)
	cmpBreakDoc(t, s, impStudyKey, dicomDocumentLang)
	events := importEvents(t, s, func() { impUpload(t, s, map[string]string{"subjectId": "case-17"}, impFile(2)) })
	wantEvents(t, "a broken study", events, "fail|Internal Server Error|case-17|docs")
}

func TestDicomImportAuditOff(t *testing.T) {
	s := impServer(t)
	events := auditedDuring(t, s, func() {
		on := s.AuditManager
		for _, off := range []*audit.AuditManager{nil, audit.NewAuditManager(s.DB, false, 1)} {
			s.AuditManager = off
			impWant(t, impUpload(t, s, nil, impFile(1)), 200)
		}
		s.AuditManager = on
		if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
			t.Error(err)
		}
		impUpload(t, s, nil, impFile(1))
	})
	if len(dicomEvents(events)) != 0 {
		t.Errorf("%+v", events)
	}
}
