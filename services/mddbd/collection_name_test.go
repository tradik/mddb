package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/binlog"
	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// roleCollections are the live collections with a reserved name.
func roleCollections(t *testing.T, s *Server) (found []string) {
	t.Helper()
	names, err := s.liveCollectionNames()
	if err != nil {
		t.Fatal(err)
	}
	for name := range names {
		if checkNewCollection(name) != nil {
			found = append(found, name)
		}
	}
	return found
}

// R-08: "role:zzz", a role no collection has, as the collection of a write next
// to one the caller may use, and as a target next to one they may not, in either
// order, on REST and MCP. The clinician is refused at the
// gate; the administrator, who may do anything, is refused for the name.
func TestRoleNameIsNoWayIn(t *testing.T) {
	e := e2eStart(t)
	const doc = `"key":"a","lang":"en","contentMd":"x"`
	search := func(targets string) string {
		return `{"query":"x","searchType":"fts","targetCollections":[` + targets + `]}`
	}
	for name, c := range map[string]struct{ path, body string }{
		"alone":             {"/v1/add", `{"collection":"role:zzz",` + doc + `}`},
		"role first":        {"/v1/add", `{"collection":"role:zzz","collections":["scans"],` + doc + `}`},
		"role last":         {"/v1/add", `{"collections":["scans"],"collection":"role:zzz",` + doc + `}`},
		"twice, role first": {"/v1/add", `{"collection":"role:zzz","sourceCollection":"scans",` + doc + `}`},
		"batch":             {"/v1/add-batch", `{"collections":["scans"],"collection":"role:zzz","documents":[{` + doc + `}]}`},
		"search, first":     {"/v1/cross-search", search(`"role:zzz","secret"`)},
		"search, last":      {"/v1/cross-search", search(`"secret","role:zzz"`)},
	} {
		if r := e.call("clinician", http.MethodPost, c.path, c.body); r.status != http.StatusForbidden {
			t.Errorf("REST, %s: %d %.200s", name, r.status, r.body)
		}
		if c.path == "/v1/cross-search" {
			continue
		}
		if r := e.call("root", http.MethodPost, c.path, c.body); r.status != http.StatusBadRequest || !strings.Contains(string(r.body), "reserved collection name") {
			t.Errorf("REST as root, %s: %d %.200s", name, r.status, r.body)
		}
	}
	for name, c := range map[string]struct {
		tool string
		args map[string]any
	}{
		"alone":         {"add_document", map[string]any{"collection": "role:zzz"}},
		"with another":  {"add_document", map[string]any{"collection": "role:zzz", "collections": []any{"scans"}}},
		"another way":   {"add_document", map[string]any{"collection": "role:zzz", "source_collection": "scans"}},
		"search, first": {"cross_search", map[string]any{"target_collections": []any{"role:zzz", "secret"}, "query": "x", "search_type": "fts"}},
		"search, last":  {"cross_search", map[string]any{"target_collections": []any{"secret", "role:zzz"}, "query": "x", "search_type": "fts"}},
	} {
		if c.tool == "add_document" {
			c.args["key"], c.args["lang"], c.args["content_md"] = "a", "en", "x"
			if r := e.tool("root", c.tool, c.args); !r.IsError || !strings.Contains(r.Content[0].Text, "reserved collection name") {
				t.Errorf("MCP as root, %s: %v %.200s", name, r.IsError, r.Content[0].Text)
			}
		}
		if r := e.tool("clinician", c.tool, c.args); !r.IsError || !strings.Contains(r.Content[0].Text, "forbidden") {
			t.Errorf("MCP, %s: %v %.200s", name, r.IsError, r.Content[0].Text)
		}
	}
	if made := roleCollections(t, e.s); made != nil {
		t.Errorf("created: %q", made)
	}
}

// A role some collection has still works where roles are meant, and only there.
func TestRoleNameWhereRolesAreMeant(t *testing.T) {
	e := e2eStart(t)
	if err := e.s.CollectionManager.Set("more", &CollectionConfig{Code: &CodeConfigDef{Role: CodeRoleReference}}); err != nil {
		t.Fatal(err)
	}
	const body = `{"query":"x","searchType":"fts","targetCollections":["scans","role:reference"]}`
	if r := e.call("clinician", http.MethodPost, "/v1/cross-search", body); r.status != http.StatusOK {
		t.Errorf("cross-search: %d %s", r.status, r.body)
	}
	if r := e.tool("clinician", "reference_search", map[string]any{"query": "x", "collections": []any{"role:reference"}}); r.IsError {
		t.Errorf("reference_search: %s", r.Content[0].Text)
	}
	if r := e.call("clinician", http.MethodPost, "/v1/fts", `{"collection":"role:reference","query":"x"}`); r.status != http.StatusForbidden {
		t.Errorf("a search in one collection: %d %s", r.status, r.body)
	}
	source := map[string]any{"source_collection": "role:reference", "source_doc_id": "x", "target_collections": []any{"scans"}}
	if r := e.tool("clinician", "cross_search", source); !r.IsError || !strings.Contains(r.Content[0].Text, "single collection") {
		t.Errorf("a role as the source: %v %s", r.IsError, r.Content[0].Text)
	}
	if err := e.s.CollectionManager.Set("scans", &CollectionConfig{Code: &CodeConfigDef{Role: "own"}}); err != nil {
		t.Fatal(err)
	}
	if got := e.s.namedCollections(ruleCross, []string{"", "role:none", "role:own"}); !slices.Equal(got, []string{"scans"}) {
		t.Errorf("named %q", got)
	}
	// A role no collection holds stands for none: the search answers for the
	// other targets. On its own it takes the permissions of a request that
	// names no collection, and then finds nothing to search.
	for _, targets := range []string{`"role:none","scans"`, `"scans","role:none"`} {
		r := e.call("clinician", http.MethodPost, "/v1/cross-search", `{"query":"x","searchType":"fts","targetCollections":[`+targets+`]}`)
		if r.status != http.StatusOK || !strings.Contains(string(r.body), `"targetCollections":["scans"]`) {
			t.Errorf("%s: %d %s", targets, r.status, r.body)
		}
	}
	if r := e.tool("clinician", "cross_search", map[string]any{"query": "x", "search_type": "fts", "target_collections": []any{"scans", "role:none"}}); r.IsError {
		t.Errorf("MCP: %s", r.Content[0].Text)
	}
	const alone = `{"query":"x","searchType":"fts","targetCollections":["role:none"]}`
	if r := e.call("root", http.MethodPost, "/v1/cross-search", alone); r.status != http.StatusBadRequest || !strings.Contains(string(r.body), "no collection matches") {
		t.Errorf("alone, as root: %d %s", r.status, r.body)
	}
	if r := e.call("clinician", http.MethodPost, "/v1/cross-search", alone); r.status != http.StatusForbidden {
		t.Errorf("alone: %d %s", r.status, r.body)
	}
}

// Every other way to a collection refuses the names as well.
func TestReservedCollectionNames(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	s.Aliases = NewAliasManager(s.DB)
	batch := []*proto.BatchDocument{{Key: "k", Lang: "en", ContentMd: "x"}}
	for _, name := range []string{"*", "role:", "role:x"} {
		for path, err := range map[string]error{
			"one document": func() error { _, _, err := s.addDocument(name, "k", "en", nil, "x", 0, true); return err }(),
			"batch":        func() error { _, err := NewBatchProcessor(s, 1).ProcessBatch(t.Context(), name, batch); return err }(),
			"final batch": func() error {
				_, err := NewFinalBatchProcessor(s, 1).ProcessBatch(t.Context(), name, batch)
				return err
			}(),
			"ingest": func() error {
				_, err := s.ingestDocuments(t.Context(), name, []IngestDocumentHTTP{{URL: "https://example.com/a", Lang: "en", ContentMD: "x"}}, IngestOptionsHTTP{AutoConfigureCollection: true})
				return err
			}(),
			"settings": s.CollectionManager.Set(name, &CollectionConfig{}),
			"alias":    s.Aliases.set("al", name, func(string) bool { return false }),
			"bulk job": func() error { _, err := (&BulkIngestManager{}).Submit(t.Context(), name, batch, ""); return err }(),
		} {
			if !errors.Is(err, errCollectionName) {
				t.Errorf("%s to %q: %v", path, name, err)
			}
		}
		_, err := (&GRPCServer{server: s}).Add(t.Context(), &proto.AddRequest{Collection: name, Key: "k", Lang: "en", ContentMd: "x"})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("gRPC to %q: %v", name, err)
		}
		if validPackName(name) == nil {
			t.Errorf("a pack named %q", name)
		}
	}
	if made := roleCollections(t, s); made != nil || len(s.CollectionManager.ListAll()) != 0 {
		t.Errorf("created: %q", made)
	}
	if checkNewCollection("roles") != nil || checkNewCollection("t1/role:x") != nil || checkNewCollection("Role:x") != nil {
		t.Error("an ordinary name is refused")
	}
}

// A collection made under such a name by an earlier version is the
// administrator's: to read and to delete. No grant opens it, "*" included.
func TestExistingRoleCollection(t *testing.T) {
	s := accessServer(t)
	for _, p := range []*Permission{
		{Username: "alice", Collection: "*", Read: true, Write: true},
		{Username: "alice", Collection: "role:old", Read: true, Write: true},
	} {
		if err := s.AuthManager.SetPermission(p); err != nil {
			t.Fatal(err)
		}
	}
	as := func(c *JWTClaims) context.Context { return context.WithValue(t.Context(), authContextKey, c) }
	// Where roles are taken the name is a role, never this collection.
	if got := s.namedCollections(ruleCross, []string{"role:old"}); len(got) != 0 {
		t.Errorf("named %q", got)
	}
	for _, rule := range []accessRule{ruleRead, ruleWrite} {
		if err := s.authorize(as(alice), rule, []string{"role:old"}); !errors.Is(err, ErrForbidden) {
			t.Errorf("alice: %v", err)
		}
		if err := s.authorize(as(alice), rule, []string{"docs"}); err != nil {
			t.Errorf("alice, docs: %v", err)
		}
		if err := s.authorize(as(root), rule, []string{"role:old"}); err != nil {
			t.Errorf("root: %v", err)
		}
	}
	// As the earlier version wrote it.
	if err := s.updateLogged("role:old", func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		_, err := s.putDocTx(tx, bo, docWrite{collection: "role:old", key: "k", lang: "en", contentMD: "x"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadDocByRef("role:old", "k", "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deleteCollection("role:old"); err != nil || roleCollections(t, s) != nil {
		t.Errorf("deleting it: %v %q", err, roleCollections(t, s))
	}
}

// The gRPC call that stores a collection's configuration says whose fault a
// reserved name is.
func TestSetCollectionConfigReservedNameGRPC(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for _, name := range []string{"role:zzz", "*"} {
		_, err := NewGRPCServer(s).SetCollectionConfig(t.Context(), &proto.SetCollectionConfigRequest{Collection: name})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
}
