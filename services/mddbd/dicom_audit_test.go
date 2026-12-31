package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/audit"
	json "mddb/internal/jsonx"
)

const auditStudyKey = "dicom/2.25.1"

// auditServer holds one study of subject case-17 and a second series of it
// without pixels.
func auditServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	for key, date := range map[string]string{serKey: "2025-01-10", "dicom/2.25.3/2.25.4": "2025-03-10"} {
		c := serCT()
		c.meta[dicomMetaSubjectID], c.meta[dicomMetaBodyPart], c.meta[dicomMetaStudyDate] = "case-17", "CHEST", date
		c.meta[metaParent] = key[:len(auditStudyKey)]
		c.store(t, s, "docs", key)
	}
	addTestDoc(t, s, "docs", auditStudyKey, dicomDocumentLang, "A study.", map[string][]string{
		metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"case-17"}, dicomMetaStudyDate: {"2025-01-10"}})
	addTestDoc(t, s, "docs", "dicom/2.25.5/2.25.6", dicomDocumentLang, "No pixels.", map[string][]string{
		metaKind: {dicomKindSeries}, dicomMetaSubjectID: {"case-17"}, dicomMetaImportState: {dicomImportComplete}})
	return s
}

// auditedDuring runs call with an audit log and returns its events.
func auditedDuring(t *testing.T, s *Server, call func()) []audit.AuditEvent {
	t.Helper()
	am, cleanup := newAuditTestManager(t, 90)
	s.AuditManager = am
	call()
	s.AuditManager = nil
	// An event of the test itself ends the ones to wait for.
	am.Record(audit.AuditEvent{Action: "end", Timestamp: time.Now().Add(time.Second).UnixNano()})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		events, err := am.Query(audit.QueryFilter{Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if len(events) > 0 && events[0].Action == "end" {
			cleanup()
			return events[1:]
		}
		if time.Now().After(deadline) {
			t.Fatal("the audit log was not written")
		}
	}
}

// wantDicomEvent requires exactly one event with these fields and no UID in
// any of them.
func wantDicomEvent(t *testing.T, name string, events []audit.AuditEvent, want audit.AuditEvent, detail dicomAuditDetail) {
	t.Helper()
	if len(events) != 1 {
		t.Errorf("%s: %d events, want 1: %+v", name, len(events), events)
		return
	}
	got := events[0]
	var gotDetail dicomAuditDetail
	if err := json.Unmarshal([]byte(got.Detail), &gotDetail); err != nil || gotDetail != detail {
		t.Errorf("%s: detail %s (%v), want %+v", name, got.Detail, err, detail)
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "2.25") {
		t.Errorf("%s: a UID in %s", name, raw)
	}
	got.Timestamp, got.Detail, want.Timestamp, want.Detail = 0, "", 0, ""
	if got != want {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func TestDicomRequestsAreAudited(t *testing.T) {
	s := auditServer(t)
	alice := &JWTClaims{Username: "alice"}
	const series = "?collection=docs&key=" + serKey
	for _, c := range []struct {
		name, method, action, query, body string
		status                            int
		collection, subject               string
	}{
		{"timeline", "GET", "timeline", "?collection=docs&subjectId=case-17", "", 200, "docs", "case-17"},
		{"image", "GET", "image", series, "", 200, "docs", "case-17"},
		{"measure", "POST", "measure", "", `{"collection":"docs","key":"` + serKey + `"}`, 200, "docs", "case-17"},
		{"compare a subject", "POST", "compare", "", `{"collection":"docs","subjectId":"case-17","bodyPart":"CHEST","modality":"CT"}`, 200, "docs", "case-17"},
		{"compare series", "POST", "compare", "", `{"collection":"docs","series":["` + serKey + `","dicom/2.25.3/2.25.4"]}`, 200, "docs", "case-17"},
		{"surface", "GET", "surface", series + "&huMin=300&huMax=3071", "", 200, "docs", "case-17"},
		// What was asked for is not stored: a caller may have typed a name.
		{"unknown subject", "GET", "timeline", "?collection=docs&subjectId=KOWALSKI", "", 200, "docs", ""},
		{"unknown series", "GET", "image", "?collection=docs&key=dicom/2.25.9/2.25.9", "", 404, "docs", ""},
		{"series without pixels", "GET", "image", "?collection=docs&key=dicom/2.25.5/2.25.6", "", 409, "docs", "case-17"},
		{"refused by the check", "GET", "image", series + "&maxSize=1", "", 400, "docs", ""},
		{"not decoded", "GET", "image", series + "&index=first", "", 400, "", ""},
		{"another method", "DELETE", "image", series, "", 405, "", ""},
	} {
		path := "/v1/dicom/" + c.action
		events := auditedDuring(t, s, func() {
			rec := owuiCall(s, alice, c.method, path+c.query, strings.NewReader(c.body), map[string]string{"User-Agent": "viewer/1"})
			if rec.Code != c.status {
				t.Errorf("%s: %d %.300q", c.name, rec.Code, rec.Body.String())
			}
		})
		want := audit.AuditEvent{Actor: "alice", Action: "dicom." + c.action, Resource: path, Collection: c.collection, Result: "ok",
			IP: "192.0.2.1", UserAgent: "viewer/1"}
		if c.status >= 400 {
			want.Result = "fail"
		}
		wantDicomEvent(t, c.name, events, want, dicomAuditDetail{Status: c.status, SubjectID: c.subject})
	}

	// The collection the request decoded to, refused inside the handler, and
	// the API key a request came with.
	r := httptest.NewRequest(http.MethodGet, "/v1/dicom/image?collection=secret&key="+serKey, nil)
	r = r.WithContext(withAPIKeyID(context.WithValue(r.Context(), authContextKey, alice), "mddb_test"))
	events := auditedDuring(t, s, func() { s.handleDicomImage(httptest.NewRecorder(), r) })
	wantDicomEvent(t, "forbidden", events, audit.AuditEvent{Actor: "alice", Action: "dicom.image", Resource: "/v1/dicom/image",
		Collection: "secret", Result: "fail", IP: "192.0.2.1"}, dicomAuditDetail{Status: 403, APIKeyID: HashAPIKey("mddb_test")[:16]})
}

func TestDicomToolsAreAudited(t *testing.T) {
	s := auditServer(t)
	s.Dicom.AllowNoAuth = true
	alice := &JWTClaims{Username: "alice"}
	for _, c := range []struct {
		name, action string
		args         map[string]any
		status       int
		subject      string
	}{
		{"timeline", "timeline", map[string]any{"collection": "docs", "subjectId": "case-17"}, 200, "case-17"},
		{"image", "image", map[string]any{"collection": "docs", "key": serKey}, 200, "case-17"},
		{"measure", "measure", map[string]any{"collection": "docs", "key": serKey}, 200, "case-17"},
		{"compare", "compare", map[string]any{"collection": "docs", "subjectId": "case-17", "bodyPart": "CHEST", "modality": "CT"}, 200, "case-17"},
		{"refused", "image", map[string]any{"collection": "docs", "key": serKey, "maxSize": 2048}, 400, ""},
		{"arguments of another type", "image", map[string]any{"collection": "docs", "key": serKey, "index": "x"}, 400, ""},
	} {
		events := auditedDuring(t, s, func() { mcpCallAs(s, alice, "dicom_"+c.action, c.args) })
		want := audit.AuditEvent{Actor: "alice", Action: "dicom." + c.action, Resource: "dicom_" + c.action, Collection: "docs", Result: "ok"}
		if c.status >= 400 {
			want.Result = "fail"
		}
		wantDicomEvent(t, c.name, events, want, dicomAuditDetail{Status: c.status, SubjectID: c.subject})
	}
}

// An MCP key is named only when the key check is on: the name comes in a
// header, which any client can send.
func TestDicomActorOfAnMCPKey(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Header.Set("X-MCP-Key-Name", "ward-3")
	ctx := withMCPCaller(context.Background(), r)
	for want, s := range map[string]*Server{
		"mcpKey:ward-3": {mcpAuth: &MCPAPIKeyMiddleware{enabled: true}}, "": {mcpAuth: &MCPAPIKeyMiddleware{}},
	} {
		if got := s.dicomActor(ctx); got != want {
			t.Errorf("actor %q, want %q", got, want)
		}
	}
}

func TestDicomAuditIsOffWithTheAuditLog(t *testing.T) {
	s := auditServer(t)
	events := auditedDuring(t, s, func() {
		on := s.AuditManager
		for _, off := range []*audit.AuditManager{nil, audit.NewAuditManager(s.DB, false, 1)} {
			s.AuditManager = off
			if rec := serSurface(s, "&huMin=300&huMax=3071"); rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		}
		s.AuditManager = on
	})
	if len(events) != 0 {
		t.Errorf("events with the audit log off: %+v", events)
	}
}

// The status recorded for a tool is the one REST answers.
func TestDicomErrorStatusIsTheAnsweredOne(t *testing.T) {
	statuses := []int{}
	for _, err := range []error{dicomInvalid("x"), ErrSearchBusy, &TenantLimitError{}, context.Canceled, errors.New("disk on fire")} {
		rec := httptest.NewRecorder()
		writeDicomError(rec, err)
		if got := dicomErrorStatus(err); got != rec.Code {
			t.Errorf("%v: %d, answered with %d", err, got, rec.Code)
		}
		statuses = append(statuses, rec.Code)
	}
	if !slices.Equal(statuses, []int{400, 503, 429, 408, 500}) {
		t.Errorf("statuses %v", statuses)
	}
}
