package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// s4Write is a tool that writes the metadata meta to the document key.
type s4Write struct {
	tool string
	args func(key string, meta map[string]any) map[string]any
	// merges: the metadata is added to what is stored.
	merges bool
}

// s4Writes are the tools a client can write a document's metadata with.
func s4Writes(t *testing.T) []s4Write {
	t.Helper()
	document := func(key string, meta map[string]any) map[string]any {
		return map[string]any{"key": key, "lang": "en_US", "contentMd": "text", "content_md": "text", "content": "text", "meta": meta}
	}
	list := func(key string, meta map[string]any) map[string]any {
		return map[string]any{"documents": []any{document(key, meta)}}
	}
	// A page and a file whose frontmatter is the metadata.
	frontmatter := func(meta map[string]any) string {
		var b strings.Builder
		for k, v := range meta {
			fmt.Fprintf(&b, "%s: %s\n", k, v.([]any)[0])
		}
		return "---\n" + b.String() + "---\ntext\n"
	}
	page := ""
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) }))
	t.Cleanup(web.Close)
	return []s4Write{
		{tool: "add_document", args: document},
		{tool: "update_document", args: document},
		{tool: "add_documents_batch", args: list},
		{tool: "ingest_documents", args: list},
		{tool: "ingest_documents", args: func(key string, meta map[string]any) map[string]any {
			return map[string]any{"documents": []any{map[string]any{"key": key, "lang": "en_US", "content_md": frontmatter(meta), "extract_frontmatter": true}}}
		}},
		{tool: "bulk_ingest_submit", args: list},
		{tool: "import_url", args: func(key string, meta map[string]any) map[string]any {
			page = frontmatter(meta)
			return map[string]any{"key": key, "lang": "en_US", "url": web.URL + "/page.md"}
		}},
		{tool: "upload_file", args: func(key string, meta map[string]any) map[string]any {
			return map[string]any{"key": key, "lang": "en_US", "filename": "note.md", "content": base64.StdEncoding.EncodeToString([]byte(frontmatter(meta)))}
		}},
		{tool: "update_where", merges: true, args: func(key string, meta map[string]any) map[string]any {
			return map[string]any{"filter_meta": map[string]any{"mark": []any{key}}, "meta": meta}
		}},
	}
}

// s4Doc stores a document over the single write path, marked for update_where.
func s4Doc(t *testing.T, s *Server, key string, meta map[string][]string) {
	t.Helper()
	meta["mark"] = []string{key}
	addTestDoc(t, s, "scans", key, "en_US", "text", meta)
}

func s4Meta(t *testing.T, s *Server, key string) map[string][]string {
	t.Helper()
	doc, err := s.loadDocByRef("scans", key, "en_US")
	if err != nil {
		t.Fatal(err)
	}
	return doc.Meta
}

// s4Server is s3Identified on both batch paths, with the bulk worker running.
func s4Server(t *testing.T, extreme bool) *e2eEnv {
	t.Helper()
	t.Setenv("MDDB_OUTBOUND_ALLOW_PRIVATE", "true")
	e := s3Identified(t)
	if extreme {
		e.s.UseExtreme, e.s.finalBatchProcessor = true, NewFinalBatchProcessor(e.s, 2)
	}
	e.s.BulkIngest = NewBulkIngestManager(e.s, 8)
	e.s.BulkIngest.Start()
	t.Cleanup(e.s.BulkIngest.Stop)
	return e
}

// write runs a tool and waits until it has written or refused.
func (e *e2eEnv) write(w s4Write, key string, meta map[string]any) {
	e.t.Helper()
	args := w.args(key, meta)
	args["collection"] = "scans"
	res := e.tool("clinician", w.tool, args)
	if w.tool != "bulk_ingest_submit" {
		return
	}
	id := strings.SplitN(strings.SplitN(res.Content[0].Text, `"id":"`, 2)[1], `"`, 2)[0]
	for range 500 {
		if job, err := e.s.BulkIngest.Get(id); err == nil && job.CompletedAt > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("the job does not end")
}

func s4Study() map[string][]string {
	return map[string][]string{metaKind: {dicomKindStudy}, "patientName": {"PHANTOM"}, "patientId": {"SECRET-4711"}, "patientBirthDate": {"1970-01-02"}, "subjectId": {"S1"}}
}

// No tool changes the kind that keeps the identifiers of a document hidden.
func TestMCPWritesKeepTheKind(t *testing.T) {
	for _, extreme := range []bool{false, true} {
		e := s4Server(t, extreme)
		for i, w := range s4Writes(t) {
			for name, kind := range map[string]map[string]any{"another": {"kind": []any{"note"}}, "none": {"color": []any{"red"}}, "a second": {"kind": []any{"dicomSeries"}}} {
				if w.merges && name == "none" {
					continue // it leaves the kind as it is
				}
				key := fmt.Sprintf("study-%d-%s", i, name)
				s4Doc(t, e.s, key, s4Study())
				before := s4Meta(t, e.s, key)
				e.write(w, key, kind)
				after := s4Meta(t, e.s, key)
				if name == "none" { // what the call leaves out stays, the rest is stored
					before["color"] = []string{"red"}
					after["mark"] = before["mark"]
					maps.DeleteFunc(after, func(k string, _ []string) bool { return strings.HasPrefix(k, "upload_") })
				}
				if !maps.EqualFunc(before, after, slices.Equal) {
					t.Errorf("%s, %s: %v", w.tool, name, after)
				}
				// The other way: no document becomes a study.
				other := key + "-other"
				s4Doc(t, e.s, other, map[string][]string{metaKind: {"note"}, "patientName": {"Rex the dog"}})
				e.write(w, other, map[string]any{"kind": []any{dicomKindStudy}})
				if after := s4Meta(t, e.s, other); first(after[metaKind]) != "note" || first(after["patientName"]) != "Rex the dog" {
					t.Errorf("%s: a note became %v", w.tool, after)
				}
			}
		}
	}
}

// A client that writes back what it was shown deletes no identifier, and what
// it says about them is not stored.
func TestMCPWritesKeepTheIdentifiers(t *testing.T) {
	for _, extreme := range []bool{false, true} {
		e := s4Server(t, extreme)
		for i, w := range s4Writes(t) {
			key := fmt.Sprintf("study-%d", i)
			s4Doc(t, e.s, key, s4Study())
			back := map[string]any{"kind": []any{dicomKindStudy}, "subjectId": []any{"S1"}, "reviewed": []any{"yes"}, "patientId": []any{"FORGED"}}
			e.write(w, key, back)
			after := s4Meta(t, e.s, key)
			if after["reviewed"] == nil || first(after["patientName"]) != "PHANTOM" || first(after["patientId"]) != "SECRET-4711" || first(after["patientBirthDate"]) != "1970-01-02" {
				t.Errorf("%s: %v", w.tool, after)
			}
			if w.merges || w.tool == "update_document" {
				continue // these need a document
			}
			// A new finding gets none from a client either.
			back["kind"] = []any{dicomKindFinding}
			e.write(w, key+"-new", back)
			if after := s4Meta(t, e.s, key+"-new"); namesPatient(after) || after["reviewed"] == nil {
				t.Errorf("%s, new: %v", w.tool, after)
			}
		}
	}
}

// With the setting on, and over REST, a write stores what it says about a
// patient in a finding; in a study nobody can.
func TestIdentifierWritesAllowed(t *testing.T) {
	e := s4Server(t, false)
	finding := func(key string) {
		s4Doc(t, e.s, key, map[string][]string{metaKind: {dicomKindFinding}, "patientId": {"OLD"}, "patientName": {"PHANTOM"}})
	}
	finding("a")
	e.want(http.StatusOK, http.MethodPost, "/v1/add", `{"collection":"scans","key":"a","lang":"en_US","contentMd":"x","meta":{"kind":["dicomFinding"],"patientId":["NEW"]}}`, nil)
	if meta := s4Meta(t, e.s, "a"); first(meta["patientId"]) != "NEW" || meta["patientName"] != nil {
		t.Errorf("REST: %v", meta)
	}
	e.s.Dicom.McpIdentifiers = true
	for i, w := range s4Writes(t) {
		key := fmt.Sprintf("finding-%d", i)
		finding(key)
		e.write(w, key, map[string]any{"kind": []any{dicomKindFinding}, "patientId": []any{"NEW"}})
		if meta := s4Meta(t, e.s, key); first(meta["patientId"]) != "NEW" {
			t.Errorf("%s: %v", w.tool, meta)
		}
		study := fmt.Sprintf("study-%d", i)
		s4Doc(t, e.s, study, s4Study())
		e.write(w, study, map[string]any{"kind": []any{dicomKindStudy}, "patientId": []any{"NEW"}})
		if meta := s4Meta(t, e.s, study); first(meta["patientId"]) != "SECRET-4711" {
			t.Errorf("%s, a study: %v", w.tool, meta)
		}
	}
}

func TestMCPRestoreKeepsKindAndIdentifiers(t *testing.T) {
	e := s4Server(t, false)
	ctx := (&identifierGuard{}).lockIdentity(t.Context())
	s4Doc(t, e.s, "a", map[string][]string{metaKind: {"note"}})
	s4Doc(t, e.s, "a", map[string][]string{metaKind: {dicomKindStudy}, "patientId": {"OLD"}})
	s4Doc(t, e.s, "a", s4Study())
	revisions, err := e.s.listRevisions("scans", genID("scans", "a", "en_US"))
	if err != nil || len(revisions) != 3 {
		t.Fatalf("%v %v", revisions, err)
	}
	refused := 0
	for _, r := range revisions {
		doc, err := e.s.restoreRevision(ctx, "scans", "a", "en_US", r.Timestamp)
		if asOwnedError(err) != nil {
			refused++
		} else if err != nil || first(doc.Meta["patientId"]) != "SECRET-4711" {
			t.Errorf("%v %v", doc.Meta, err)
		}
	}
	if refused != 1 {
		t.Errorf("%d refused", refused)
	}
}

// What is stored has to be known before it is replaced.
func TestIdentifierWritesFailClosed(t *testing.T) {
	e := s4Server(t, false)
	s4Doc(t, e.s, "a", s4Study())
	closeStorage(t, e.s, "scans")
	ctx := (&identifierGuard{}).lockIdentity(t.Context())
	c := NewDirectClient(e.s)
	meta := map[string][]string{metaKind: {"note"}}
	if _, err := c.Add(ctx, &MCPAddRequest{Collection: "scans", Key: "a", Lang: "en_US", Meta: meta}); err == nil {
		t.Error("add")
	}
	if _, err := c.UpdateDocument(ctx, &MCPUpdateDocumentRequest{Collection: "scans", Key: "a", Lang: "en_US", Meta: meta}); err == nil {
		t.Error("update")
	}
	if (*identifierGuard)(nil).lockIdentity(t.Context()) != t.Context() || identityLocked(context.Background()) {
		t.Error("a call without a guard is locked")
	}
}
