package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

// #465: over HTTP a search of a collection that does not exist answers 404
// with "collectionExists": false; over MCP the answer carries the field. An
// answer about an existing collection does not carry it at all.

const presenceMissing = `"collectionExists":false`

// presenceNotFound is the whole body of the HTTP 404.
const presenceNotFound = `{"collectionExists":false,"error":"collection not found"}`

// presenceServer is a handler test server with one existing collection,
// "repo", that has a document and vectors, and a configured collection
// without documents, "configured".
func presenceServer(t *testing.T) *Server {
	t.Helper()
	s, cleanup := newHandlerTestServer(t)
	t.Cleanup(cleanup)
	s.VectorIndex.SetReady()
	s.Embedding = &mockEmbedding{dims: 3, model: "test-model"}
	doc := addTestDoc(t, s, "repo", "a.go", "en", "package a\n\nfunc Foo() {}\n", map[string][]string{"path": {"a.go"}})
	_ = s.VectorIndex.Add("repo", doc.ID+"#0", []float32{1, 0, 0})
	if err := s.CollectionManager.Set("configured", &CollectionConfig{}); err != nil {
		t.Fatal(err)
	}
	return s
}

// presenceCalls are the HTTP searches that report presence, each asked of a
// collection with a query that matches nothing in an existing one.
func presenceCalls(t *testing.T, s *Server) map[string]func(coll string) *httptest.ResponseRecorder {
	return map[string]func(coll string) *httptest.ResponseRecorder{
		"fts": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleFTS, map[string]any{"collection": c, "query": "zzqx"})
		},
		"fts passages": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleFTS, map[string]any{"collection": c, "query": "zzqx", "format": "passages"})
		},
		"hybrid": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleHybridSearch, map[string]any{"collection": c, "query": "zzqx", "threshold": 0.99})
		},
		"hybrid passages": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleHybridSearch, map[string]any{"collection": c, "query": "zzqx", "threshold": 0.99, "format": "passages"})
		},
		"vector": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleVectorSearch, map[string]any{"collection": c, "queryVector": []float32{0, 0, 1}, "threshold": 0.99})
		},
		"vector passages": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleVectorSearch, map[string]any{"collection": c, "queryVector": []float32{0, 0, 1}, "threshold": 0.99, "format": "passages"})
		},
		"symbol": func(c string) *httptest.ResponseRecorder {
			return doRequest(t, s.handleSymbol, SymbolRequest{Collection: c, Name: "Nowhere"})
		},
	}
}

func TestCollectionPresence_HTTP(t *testing.T) {
	for _, layout := range corpusLayouts {
		t.Run(layout, func(t *testing.T) {
			t.Setenv("MDDB_STORAGE_LAYOUT", layout)
			s := presenceServer(t)
			if (layout == "per-collection") != (s.collectionStore() != nil) {
				t.Fatalf("layout %s not in effect", layout)
			}
			for name, call := range presenceCalls(t, s) {
				if rec := call("nope"); rec.Code != 404 || rec.Body.String() != presenceNotFound {
					t.Errorf("%s, unknown collection: %d %s", name, rec.Code, rec.Body.String())
				}
				for _, coll := range []string{"repo", "configured"} {
					if rec := call(coll); rec.Code != 200 || strings.Contains(rec.Body.String(), "collectionExists") {
						t.Errorf("%s, collection %s: %d %s", name, coll, rec.Code, rec.Body.String())
					}
				}
			}
			// A hit needs no question to the store.
			rec := doRequest(t, s.handleFTS, map[string]any{"collection": "repo", "query": "foo"})
			if !strings.Contains(rec.Body.String(), `"total":1`) || strings.Contains(rec.Body.String(), "collectionExists") {
				t.Errorf("fts with a hit: %s", rec.Body.String())
			}
		})
	}
}

func TestCollectionPresence_HybridGeoEmpty(t *testing.T) {
	s, cleanup := newTestServerForHybridGeo(t)
	defer cleanup()
	seedHybridGeoDoc(t, s, "places", "berlin", "pump station", 52.52, 13.405)
	geo := `,"geo":{"lat":-33.86,"lng":151.2,"radiusMeters":1000}}`
	rec, _ := postHybrid(t, s, `{"collection":"nope","query":"pump"`+geo)
	if rec.Code != 404 || rec.Body.String() != presenceNotFound {
		t.Fatalf("unknown collection: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postHybrid(t, s, `{"collection":"places","query":"pump"`+geo)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "collectionExists") {
		t.Fatalf("existing collection, nothing in the radius: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCollectionPresence_MCP(t *testing.T) {
	for _, layout := range corpusLayouts {
		t.Run(layout, func(t *testing.T) {
			t.Setenv("MDDB_STORAGE_LAYOUT", layout)
			s := presenceServer(t)
			tools := &MCPToolServer{client: NewDirectClient(s)}
			ctx := context.Background()
			call := func(tool string, args map[string]interface{}) string {
				t.Helper()
				out, err := tools.mcpCallTool(ctx, tool, args)
				if err != nil {
					t.Fatalf("%s %v: %v", tool, args, err)
				}
				return out
			}
			want := `collection "nope" does not exist`
			for _, mode := range []string{"exact", "words", "meaning"} {
				if out := call("code_search", map[string]interface{}{"collection": "nope", "query": "Foo", "mode": mode}); out != want {
					t.Errorf("code_search %s, unknown collection: %q", mode, out)
				}
				if out := call("code_search", map[string]interface{}{"collection": "repo", "query": "zzqx", "mode": mode}); strings.Contains(out, "does not exist") {
					t.Errorf("code_search %s, no match: %q", mode, out)
				}
			}
			if out := call("code_symbol", map[string]interface{}{"collection": "nope", "name": "Foo", "format": "lines"}); out != want {
				t.Errorf("code_symbol lines: %q", out)
			}
			if out := call("code_symbol", map[string]interface{}{"collection": "repo", "name": "Foo", "format": "lines"}); !strings.Contains(out, "a.go:3-3") {
				t.Errorf("code_symbol lines, existing: %q", out)
			}
			for tool, args := range map[string]map[string]interface{}{
				"code_symbol":      {"collection": "nope", "name": "Foo"},
				"search_documents": {"collection": "nope"},
				"full_text_search": {"collection": "nope", "query": "foo"},
				"semantic_search":  {"collection": "nope", "query": "foo"},
				"hybrid_search":    {"collection": "nope", "query": "foo"},
			} {
				if out := call(tool, args); !strings.Contains(out, presenceMissing) {
					t.Errorf("%s JSON, unknown collection: %s", tool, out)
				}
				args["collection"] = "repo"
				if out := call(tool, args); strings.Contains(out, "collectionExists") {
					t.Errorf("%s JSON, existing collection: %s", tool, out)
				}
			}
		})
	}
}

func TestCollectionPresence_Helpers(t *testing.T) {
	s := presenceServer(t)
	if p := s.collectionPresence("", 0); p.Missing() || p.CollectionExists != nil {
		t.Fatalf("no single collection: %+v", p)
	}
	if p := s.collectionPresence("nope", 3); p.Missing() {
		t.Fatal("an answer with hits reported a missing collection")
	}
	missing := s.collectionPresence("nope", 0)
	if !missing.Missing() || *missing.CollectionExists {
		t.Fatalf("unknown collection: %+v", missing)
	}
	if got := missing.withPresence(map[string]interface{}{}); got["collectionExists"] != false {
		t.Fatalf("projected: %v", got)
	}
	if got := (CollectionPresence{}).withPresence(map[string]interface{}{}); len(got) != 0 {
		t.Fatalf("projected, existing: %v", got)
	}
}
