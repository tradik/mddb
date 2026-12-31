package main

import (
	"errors"
	"maps"
	proto "mddb/proto"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// decPut writes a decision as a client does.
func decPut(t *testing.T, s *Server, user, path, key, status, more string) {
	t.Helper()
	series, _, _ := strings.Cut(key, "/findings/")
	method := map[bool]string{true: http.MethodPatch, false: http.MethodPost}[path == "/v1/update"]
	body := `{"collection":"docs","key":"` + key + `","lang":"en_US","contentMd":"x","meta":{"kind":["dicomFinding"],"parent":["` + series + `"],"subjectId":["S1"],"reviewStatus":["` + status + `"]` + more + `}}`
	rec := owuiCall(s, &JWTClaims{Username: user}, method, path, strings.NewReader(body), map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
}

func decAuthor(t *testing.T, s *Server, key string) (by, at string) {
	t.Helper()
	doc, err := s.loadDocByRef("docs", key, "en_US")
	if err != nil {
		t.Fatal(err)
	}
	return first(doc.Meta[dicomMetaDecidedBy]), first(doc.Meta[dicomMetaDecidedAt])
}

func TestDicomDecisionsAreSigned(t *testing.T) {
	s := evtServer(t)
	if _, err := s.AuthManager.CreateTenantUser("bob", "password-123", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthManager.SetPermission(&Permission{Username: "bob", Collection: "docs", Read: true, Write: true}); err != nil {
		t.Fatal(err)
	}
	const key, forged = "dicom/1/2/findings/focus-1-2-3", `,"decidedBy":["mallory"],"decidedAt":["5"]`
	decPut(t, s, "alice", "/v1/add", key, "confirmed", forged)
	by, at := decAuthor(t, s, key)
	if seconds, err := strconv.ParseInt(at, 10, 64); by != "alice" || err != nil || time.Now().Unix()-seconds > 60 {
		t.Errorf("by %q at %q", by, at)
	}
	// Somebody else writes the document again: the decision is still alice's.
	decPut(t, s, "bob", "/v1/add", key, "confirmed", forged+`,"label":["stone"]`)
	if again, when := decAuthor(t, s, key); again != "alice" || when != at {
		t.Errorf("by %q at %q", again, when)
	}
	decPut(t, s, "bob", "/v1/update", key, "rejected", "")
	if by, _ = decAuthor(t, s, key); by != "bob" {
		t.Errorf("changed by %q", by)
	}
	decPut(t, s, "bob", "/v1/add", key, "open", "")
	if by, at = decAuthor(t, s, key); by != "" || at != "" {
		t.Errorf("no decision by %q at %q", by, at)
	}
	// A batch signs too, and does not keep what a client claims.
	batch := `{"collection":"docs","documents":[{"key":"` + key + `","lang":"en_US","contentMd":"x","meta":{"kind":["dicomFinding"],"reviewStatus":["confirmed"]` + forged + `}}]}`
	if rec := mskCall(t, s, "/v1/add-batch", "application/json", batch); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if by, at = decAuthor(t, s, key); by != "alice" || at == "" || at == "5" {
		t.Errorf("a batch: by %q at %q", by, at)
	}
	res := mcpCallAs(s, &JWTClaims{Username: "alice"}, "add_document", map[string]any{"collection": "docs", "key": key, "lang": "en_US", "content_md": "x",
		"meta": map[string]any{"kind": []any{"dicomFinding"}, "reviewStatus": []any{"rejected"}}})
	if by, _ = decAuthor(t, s, key); by != "alice" {
		t.Errorf("over MCP: %q %v", by, res)
	}
}

func TestDicomDecisionAuthorOfOtherDocuments(t *testing.T) {
	note := map[string][]string{metaKind: {"note"}, dicomMetaReviewStatus: {"confirmed"}, dicomMetaDecidedBy: {"x"}}
	if got := keepDecisionAuthor(nil, note); len(got) != 3 || len(signDecision(nil, note, "alice", 1)) != 3 {
		t.Errorf("%v", got)
	}
	finding := map[string][]string{metaKind: {dicomKindFinding}, dicomMetaReviewStatus: {"confirmed"}}
	if got := signDecision(nil, finding, "", 7); got[dicomMetaDecidedBy] != nil || first(got[dicomMetaDecidedAt]) != "7" || len(finding) != 2 {
		t.Errorf("without a user: %v, the input %v", got, finding)
	}
}

// The report and the history name who decided; without identification they do not.
func TestDicomDecisionAuthorInAnswers(t *testing.T) {
	s, a := hisServer(t)
	f := a.DenseFoci[0]
	decPut(t, s, "alice", "/v1/add", regLater+"/findings/focus"+centrePlace(f.Centre), "confirmed", "")
	r := repOf(t, s, "")
	if len(r.Findings.Confirmed) != 1 || r.Findings.Confirmed[0].DecidedBy != "alice" {
		t.Fatalf("%s", hisJSON(r.Findings))
	}
	allOf(t, "report", r.text(), "decided by: alice")
	allOf(t, "history", hisJSON(hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)), `"decidedBy":"alice"`)
	noneOf(t, "de-identified report", hisJSON(repOf(t, s, "&deidentify=true")), "alice", "decidedBy")
	noneOf(t, "de-identified history", hisJSON(hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1&deidentify=true", http.StatusOK)), "alice", "decidedBy")
	noneOf(t, "report over MCP", hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_report", map[string]any{"collection": "docs", "study": expStudy, "deidentify": false})), "alice")
}

// Every way to write several documents signs a changed decision with the user, and
// takes no other name.
func TestDicomDecisionsOfBatchesAreSigned(t *testing.T) {
	s := evtServer(t)
	const key = "dicom/1/2/findings/focus-1-2-3"
	alice := asContext(&JWTClaims{Username: "alice"})
	forged := map[string][]string{metaKind: {dicomKindFinding}, dicomMetaDecidedBy: {"mallory"}, dicomMetaDecidedAt: {"5"}}
	with := func(status string) map[string][]string {
		meta := maps.Clone(forged)
		meta[dicomMetaReviewStatus] = []string{status}
		return meta
	}
	batch := func(status string) []*proto.BatchDocument {
		return []*proto.BatchDocument{{Key: key, Lang: "en_US", ContentMd: "x", Meta: protoMetaOf(with(status))}}
	}
	client := &DirectClient{server: s}
	s.BulkIngest = NewBulkIngestManager(s, 1)
	s.BulkIngest.Start()
	defer s.BulkIngest.Stop()
	filter := map[string][]string{metaKind: {dicomKindFinding}}
	for _, c := range []struct {
		name, status string
		write        func(status string) error
	}{
		{"batch", "confirmed", func(status string) error {
			_, err := NewBatchProcessor(s, 1).ProcessBatch(alice, "docs", batch(status))
			return err
		}},
		{"a batch with the document twice", "rejected", func(status string) error {
			resp, err := NewBatchProcessor(s, 1).ProcessBatch(alice, "docs", append(batch("open"), batch(status)...))
			if err == nil && resp.Failed > 0 {
				err = errors.New(strings.Join(resp.Errors, "; "))
			}
			return err
		}},
		{"batch update", "confirmed", func(status string) error {
			resp, err := NewBatchUpdater(s, 1).ProcessBatchUpdate(alice, "docs", []*proto.UpdateDocument{{Key: key, Lang: "en_US", Meta: protoMetaOf(with(status))}})
			if err == nil && resp.Failed > 0 {
				err = errors.New(strings.Join(resp.Errors, "; "))
			}
			return err
		}},
		{"update by filter over MCP", "rejected", func(status string) error {
			_, err := client.Where(alice, WhereUpdate, WhereRequest{Collection: "docs", FilterMeta: filter, Meta: with(status)})
			return err
		}},
		{"update by filter over gRPC", "confirmed", func(status string) error {
			_, err := NewGRPCServer(s).UpdateWhere(alice, &proto.WhereRequest{Collection: "docs", FilterMeta: protoMetaOf(filter), Meta: protoMetaOf(with(status))})
			return err
		}},
		{"after the request has ended", "rejected", func(status string) error {
			_, _, err := s.processBatchWithDocs(withDecisionActor(t.Context(), "alice"), "docs", batch(status))
			return err
		}},
		{"background job", "confirmed", func(status string) error {
			job, err := s.BulkIngest.Submit(alice, "docs", batch(status), "")
			for err == nil && (job.Status == BulkJobPending || job.Status == BulkJobProcessing) {
				time.Sleep(time.Millisecond)
				job, err = s.BulkIngest.Get(job.ID)
			}
			return err
		}},
		{"search engine API", "rejected", func(status string) error {
			_, _, err := s.esPut("docs", key, &esDocument{Content: "x", Meta: with(status)}, "en_US", false, "alice")
			return err
		}},
	} {
		before := time.Now().Unix()
		if err := c.write(c.status); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		by, at := decAuthor(t, s, key)
		if seconds, _ := strconv.ParseInt(at, 10, 64); by != "alice" || seconds < before {
			t.Errorf("%s: by %q at %q", c.name, by, at)
		}
		doc, err := s.loadDocByRef("docs", key, "en_US")
		if err != nil || first(doc.Meta[dicomMetaReviewStatus]) != c.status {
			t.Errorf("%s: %v %v", c.name, doc, err)
		}
	}
}
