package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	gql "mddb/graphql"
	json "mddb/internal/jsonx"
	"mddb/internal/storage"
	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Every way to write a document over REST, gRPC and GraphQL is asked for what
// dicom_owned.go refuses. The MCP tools are in mcp_identifiers_write_test.go.

// ownPath writes meta to scans/<key> and returns what the client is told: the
// status over REST, the code over gRPC, and the text.
type ownPath struct {
	name string
	// refusal is how the path says no.
	refusal string
	// merges: the metadata is added to what is stored.
	merges bool
	write  func(e *e2eEnv, key string, meta map[string][]string) (answer, text string)
}

func ownREST(e *e2eEnv, method, path string, body map[string]any) (string, string) {
	e.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	r := e.call("clinician", method, path, string(data))
	return fmt.Sprint(r.status), string(r.body)
}

func ownGRPC(err error) (string, string) {
	if err == nil {
		return codes.OK.String(), ""
	}
	return status.Code(err).String(), err.Error()
}

func ownError(err error) (string, string) {
	if err == nil {
		return "OK", ""
	}
	return "error", err.Error()
}

// ownFrontmatter is a Markdown file with single values of meta.
func ownFrontmatter(meta map[string][]string) string {
	var b strings.Builder
	for k, v := range meta {
		fmt.Fprintf(&b, "%s: %s\n", k, v[0])
	}
	return "---\n" + b.String() + "---\ntext\n"
}

func ownPaths(t *testing.T) []ownPath {
	t.Helper()
	doc := func(key string, meta map[string][]string) map[string]any {
		return map[string]any{"collection": "scans", "key": key, "lang": "en_US", "contentMd": "text", "meta": meta}
	}
	list := func(key string, meta map[string][]string) map[string]any {
		return map[string]any{"collection": "scans", "documents": []any{doc(key, meta)}}
	}
	page := ""
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, page) }))
	t.Cleanup(web.Close)
	adapter := func(e *e2eEnv) *GraphQLAdapter { return &GraphQLAdapter{server: e.s, mcp: NewDirectClient(e.s)} }
	root := asContext(&JWTClaims{Username: "root", Admin: true})
	return []ownPath{
		{"add", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			return ownREST(e, http.MethodPost, "/v1/add", doc(key, meta))
		}},
		{"update", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			return ownREST(e, http.MethodPatch, "/v1/update", doc(key, meta))
		}},
		{"add-batch", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			return ownREST(e, http.MethodPost, "/v1/add-batch", list(key, meta))
		}},
		{"ingest", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			return ownREST(e, http.MethodPost, "/v1/ingest", list(key, meta))
		}},
		{"import-url", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			page = ownFrontmatter(meta)
			return ownREST(e, http.MethodPost, "/v1/import-url", map[string]any{"collection": "scans", "key": key, "lang": "en_US", "url": web.URL + "/p.md"})
		}},
		{"upload", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			var b bytes.Buffer
			form := multipart.NewWriter(&b)
			for k, v := range map[string]string{"collection": "scans", "lang": "en_US", "key": key} {
				_ = form.WriteField(k, v)
			}
			part, _ := form.CreateFormFile("file", "note.md")
			_, _ = io.WriteString(part, ownFrontmatter(meta))
			_ = form.Close()
			r := e.send("clinician", http.MethodPost, e.rest.URL+"/v1/upload", form.FormDataContentType(), &b)
			return fmt.Sprint(r.status), string(r.body)
		}},
		{"updateWhere", "200", true, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			return ownREST(e, http.MethodPost, "/v1/documents:updateWhere", map[string]any{"collection": "scans", "filterMeta": map[string]any{"mark": []any{key}}, "meta": meta})
		}},
		{"gRPC Add", "FailedPrecondition", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			_, err := NewGRPCServer(e.s).Add(root, &proto.AddRequest{Collection: "scans", Key: key, Lang: "en_US", ContentMd: "text", Meta: protoMetaOf(meta)})
			return ownGRPC(err)
		}},
		{"gRPC UpdateDocument", "FailedPrecondition", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			_, err := NewGRPCServer(e.s).UpdateDocument(root, &proto.UpdateDocumentRequest{Collection: "scans", Key: key, Lang: "en_US", Meta: protoMetaOf(meta), UpdateMeta: true})
			return ownGRPC(err)
		}},
		{"gRPC AddBatch", "OK", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			res, err := NewGRPCServer(e.s).AddBatch(root, &proto.AddBatchRequest{Collection: "scans",
				Documents: []*proto.BatchDocument{{Key: key, Lang: "en_US", ContentMd: "text", Meta: protoMetaOf(meta)}}})
			answer, text := ownGRPC(err)
			return answer, text + strings.Join(res.GetErrors(), "")
		}},
		{"gRPC UpdateBatch", "OK", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			res, err := NewGRPCServer(e.s).UpdateBatch(root, &proto.UpdateBatchRequest{Collection: "scans",
				Documents: []*proto.UpdateDocument{{Key: key, Lang: "en_US", Meta: protoMetaOf(meta)}}})
			answer, text := ownGRPC(err)
			return answer, text + strings.Join(res.GetErrors(), "")
		}},
		{"GraphQL add", "error", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			_, err := adapter(e).AddDocument(root, gql.AddDocumentInput{Collection: "scans", Key: key, Lang: "en_US", ContentMd: "text", Meta: gqlMeta(meta)})
			return ownError(err)
		}},
		{"GraphQL update", "error", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			_, err := adapter(e).UpdateDocument(root, gql.UpdateDocumentInput{Collection: "scans", Key: key, Lang: "en_US", Meta: gqlMeta(meta)})
			return ownError(err)
		}},
		{"_doc", "409", false, func(e *e2eEnv, key string, meta map[string][]string) (string, string) {
			if err := e.s.Features.Set(FeatureESCompat, true, "test"); err != nil {
				e.t.Fatal(err)
			}
			body := map[string]any{"content": "text"}
			for k, v := range meta {
				body[k] = v
			}
			return ownREST(e, http.MethodPut, "/es/scans/_doc/"+key+"?lang=en_US", body)
		}},
	}
}

// refused checks that a write was turned down as the path does it, that the
// answer names the key and none of the values, and that nothing was stored.
func (p ownPath) refused(e *e2eEnv, key, names string, meta map[string][]string) {
	e.t.Helper()
	before, err := e.s.loadDocByRef("scans", key, "en_US")
	if err != nil {
		e.t.Fatal(err)
	}
	answer, text := p.write(e, key, meta)
	if answer != p.refusal || !strings.Contains(text, names) {
		e.t.Errorf("%s of %v: %s %s, want %s and %q", p.name, slices.Collect(maps.Keys(meta)), answer, text, p.refusal, names)
	}
	noneOf(e.t, p.name, text, "S1", "S2", "PHANTOM", "FORGED")
	after, err := e.s.loadDocByRef("scans", key, "en_US")
	if err != nil || after.UpdatedAt != before.UpdatedAt || !maps.EqualFunc(before.Meta, after.Meta, slices.Equal) {
		e.t.Errorf("%s of %v stored %v %v", p.name, meta, after, err)
	}
}

// Whatever the path, a study keeps what the module wrote, no document becomes
// one, and everything else is written as ever.
func TestDicomOwnedOnEveryPath(t *testing.T) {
	for _, extreme := range []bool{false, true} {
		e := s4Server(t, extreme)
		for i, p := range ownPaths(t) {
			key := fmt.Sprintf("study-%d", i)
			s4Doc(t, e.s, key, s4Study())
			p.refused(e, key, "meta.subjectId", map[string][]string{"subjectId": {"S2"}, "color": {"red"}})
			p.refused(e, key, "meta.kind", map[string][]string{metaKind: {"note"}})
			p.refused(e, key, "meta.patientName", map[string][]string{"patientName": {"FORGED"}})
			p.refused(e, key, "meta.modality", map[string][]string{"modality": {"MR"}}) // it has none
			s4Doc(t, e.s, key+"-note", map[string][]string{metaKind: {"note"}})
			p.refused(e, key+"-note", "meta.kind", map[string][]string{metaKind: {dicomKindMask}})
			s4Doc(t, e.s, key+"-finding", map[string][]string{metaKind: {dicomKindFinding}})
			p.refused(e, key+"-finding", "delete the document and add it again", map[string][]string{metaKind: {"note"}})

			want := s4Study()
			want["color"], want["mark"] = []string{"red"}, []string{key}
			p.write(e, key, map[string][]string{"color": {"red"}, "mark": {key}, "subjectId": {"S1"}})
			if after := s4Meta(t, e.s, key); !maps.EqualFunc(ownWithoutUpload(after), want, slices.Equal) {
				t.Errorf("%s: %v, want %v", p.name, after, want)
			}
			// Other documents use the same keys for what they like.
			plain := map[string][]string{metaKind: {"article"}, "subjectId": {"maths"}, "mark": {key + "-note"}}
			p.write(e, key+"-note", plain)
			if after := s4Meta(t, e.s, key+"-note"); !maps.EqualFunc(ownWithoutUpload(after), plain, slices.Equal) {
				t.Errorf("%s of a note: %v", p.name, after)
			}
			if !p.merges {
				p.write(e, key+"-note", map[string][]string{"mark": {"x"}})
				if after := s4Meta(t, e.s, key+"-note"); after[metaKind] != nil || after["subjectId"] != nil {
					t.Errorf("%s of a note keeps %v", p.name, after)
				}
			}
		}
	}
}

// ownWithoutUpload leaves out what an upload says about its file.
func ownWithoutUpload(meta map[string][]string) map[string][]string {
	maps.DeleteFunc(meta, func(k string, _ []string) bool { return strings.HasPrefix(k, "upload_") })
	return meta
}

// An old revision comes back only where it does not differ in owned keys, over
// REST, gRPC and MCP.
func TestDicomOwnedRestore(t *testing.T) {
	e := s4Server(t, false)
	stamp := func(key string) int64 {
		t.Helper()
		revisions, err := e.s.listRevisions("scans", genID("scans", key, "en_US"))
		if err != nil || len(revisions) == 0 {
			t.Fatal(revisions, err)
		}
		return revisions[len(revisions)-1].Timestamp
	}
	// This key held a note that names what a study does, then the study.
	addTestDoc(t, e.s, "scans", "was", "en_US", "old", map[string][]string{metaKind: {"note"}, "patientName": {"FORGED"}})
	old := stamp("was")
	waitFor(t, "another second", func() bool { return time.Now().Unix() > old })
	s4Doc(t, e.s, "was", s4Study())
	body := map[string]any{"collection": "scans", "key": "was", "lang": "en_US", "timestamp": old}
	if answer, text := ownREST(e, http.MethodPost, "/v1/revisions/restore", body); answer != "409" || !strings.Contains(text, "meta.kind") {
		t.Errorf("REST: %s %s", answer, text)
	}
	_, err := NewGRPCServer(e.s).RestoreRevision(asContext(&JWTClaims{Username: "root", Admin: true}), &proto.RestoreRevisionRequest{Collection: "scans", Key: "was", Lang: "en_US", Timestamp: old})
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("gRPC: %v", err)
	}
	if r := e.tool("clinician", "restore_revision", body); !r.IsError || !strings.Contains(r.Content[0].Text, "meta.kind") {
		t.Errorf("MCP: %v", r)
	}
	if doc, err := e.s.loadDocByRef("scans", "was", "en_US"); err != nil || doc.ContentMD != "text" || first(doc.Meta["patientName"]) != "PHANTOM" {
		t.Errorf("stored: %+v %v", doc, err)
	}
	// A stored document that cannot be read is not replaced.
	if err := e.s.DBUpdateC("scans", func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("docs")).Put(storage.DocKey("scans", genID("scans", "was", "en_US")), []byte("{"))
	}); err != nil {
		t.Fatal(err)
	}
	if r := e.tool("clinician", "restore_revision", body); !r.IsError {
		t.Errorf("MCP, unreadable: %v", r)
	}
}

// A bulk job and _bulk report the refusal for the document; the others of the
// batch are stored.
func TestDicomOwnedInMixedBatches(t *testing.T) {
	e := s4Server(t, false)
	s4Doc(t, e.s, "study", s4Study())
	docs := []IngestDocumentHTTP{
		{Key: "study", Lang: "en_US", ContentMD: "x", Meta: map[string][]string{"subjectId": {"S2"}}},
		{Key: "fresh", Lang: "en_US", ContentMD: "x", Meta: map[string][]string{metaKind: {"note"}}},
	}
	res, err := e.s.ingestDocuments(context.Background(), "scans", docs, IngestOptionsHTTP{})
	if err != nil || res.Added != 1 || res.Failed != 1 || !strings.Contains(strings.Join(res.Errors, ""), "meta.subjectId") {
		t.Errorf("ingest: %+v %v", res, err)
	}
	if err := e.s.Features.Set(FeatureESCompat, true, "test"); err != nil {
		t.Fatal(err)
	}
	r := e.send("clinician", http.MethodPost, e.rest.URL+"/es/scans/_bulk", esNDJSON, strings.NewReader(
		`{"index":{"_id":"study"}}`+"\n"+`{"content":"x","lang":"en_US","subjectId":"S2"}`+"\n"+`{"index":{"_id":"next"}}`+"\n"+`{"content":"x","lang":"en_US"}`+"\n"))
	allOf(t, "_bulk", string(r.body), "meta.subjectId", `"errors":true`)
	if meta := s4Meta(t, e.s, "study"); first(meta["subjectId"]) != "S1" {
		t.Errorf("stored %v", meta)
	}
	s4Meta(t, e.s, "next")
	allOf(t, "_bulk of a bad document", string(r.body), `"status":400`)

	var out struct{ ID string }
	e.want(http.StatusAccepted, http.MethodPost, "/v1/bulk-ingest-job", `{"collection":"scans","documents":[{"key":"study","lang":"en_US","contentMd":"x","meta":{"kind":["note"]}}]}`, &out)
	waitFor(t, "the job", func() bool { job, err := e.s.BulkIngest.Get(out.ID); return err == nil && job.CompletedAt > 0 })
	if job, err := e.s.BulkIngest.Get(out.ID); err != nil || job.Failed != 1 || !strings.Contains(strings.Join(job.Errors, ""), "meta.kind") {
		t.Errorf("job: %+v %v", job, err)
	}
}

// A dry run of an update tells what would be refused.
func TestDicomOwnedDryRun(t *testing.T) {
	e := s4Server(t, false)
	s4Doc(t, e.s, "study", s4Study())
	_, text := ownREST(e, http.MethodPost, "/v1/documents:updateWhere", map[string]any{"collection": "scans", "dryRun": true,
		"filterMeta": map[string]any{"mark": []any{"study"}}, "meta": map[string]any{"subjectId": []any{"S2"}}})
	allOf(t, "the dry run", text, "meta.subjectId")
	_, text = ownREST(e, http.MethodPost, "/v1/documents:deleteWhere", map[string]any{"collection": "scans", "dryRun": true, "filterMeta": map[string]any{"mark": []any{"study"}}})
	noneOf(t, "a dry delete", text, "meta.")
	e.want(http.StatusOK, http.MethodPost, "/v1/delete", `{"collection":"scans","key":"study","lang":"en_US"}`, nil)
}
