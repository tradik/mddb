package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	json "mddb/internal/jsonx"

	gql "mddb/graphql"
	"mddb/internal/storage"
	proto "mddb/proto"
)

func sortedIDsBy(field string, asc bool, docs ...storage.Doc) string {
	sortDocs(docs, field, asc)
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
	}
	return strings.Join(ids, " ")
}

func metaDoc(id string, values ...string) storage.Doc {
	return storage.Doc{ID: id, Meta: map[string][]string{"v": values}}
}

func TestSortDocsByMetadata(t *testing.T) {
	none := storage.Doc{ID: "none"}
	for name, tc := range map[string]struct {
		docs      []storage.Doc
		asc, desc string
	}{
		"dates": {[]storage.Doc{metaDoc("b", "2026-02-01"), none, metaDoc("a", "2025-12-31"), metaDoc("c", "2026-10-01")},
			"a b c none", "c b a none"},
		"numbers": {[]storage.Doc{metaDoc("ten", "10"), metaDoc("nine", "9"), metaDoc("neg", "-1.5"), none},
			"neg nine ten none", "ten nine neg none"},
		"text":            {[]storage.Doc{metaDoc("y", "pear"), metaDoc("x", "apple")}, "x y", "y x"},
		"the first value": {[]storage.Doc{metaDoc("x", "2", "0"), metaDoc("y", "1", "9")}, "y x", "x y"},
		"equal values":    {[]storage.Doc{metaDoc("c", "1"), metaDoc("a", "1.0"), metaDoc("b", "1")}, "a b c", "a b c"},
		"no values":       {[]storage.Doc{metaDoc("z"), none, metaDoc("a", "")}, "a none z", "a none z"},
		// Pairwise, 10 < 1a < 9 as text and 9 < 10 as numbers: a circle.
		"numbers and text": {[]storage.Doc{metaDoc("t", "1a"), metaDoc("ten", "10"), metaDoc("nine", "9"), metaDoc("nan", "NaN"), metaDoc("inf", "inf")},
			"nine ten t nan inf", "inf nan t ten nine"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := sortedIDsBy("meta.v", true, append([]storage.Doc(nil), tc.docs...)...); got != tc.asc {
				t.Errorf("ascending %q, want %q", got, tc.asc)
			}
			if got := sortedIDsBy("meta.v", false, append([]storage.Doc(nil), tc.docs...)...); got != tc.desc {
				t.Errorf("descending %q, want %q", got, tc.desc)
			}
		})
	}
}

// The metadata sort through every surface whose sort is free text.
func TestMetadataSortOnEverySurface(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for _, d := range []struct{ key, date string }{{"a", "2026-03-01"}, {"b", "2024-01-01"}, {"c", "2025-06-01"}} {
		addTestDoc(t, s, "col", d.key, "en", "x", map[string][]string{"studyDate": {d.date}})
	}
	addTestDoc(t, s, "col", "undated", "en", "x", nil)
	ctx := context.Background()
	const field = "meta.studyDate"
	surfaces := map[string]func(asc bool) ([]string, error){
		"REST": func(asc bool) ([]string, error) {
			rec := doRequest(t, s.handleSearch, map[string]any{"collection": "col", "sort": field, "asc": asc})
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			var docs []storage.Doc
			err := json.Unmarshal(rec.Body.Bytes(), &docs)
			return keysIn(docs, func(d storage.Doc) string { return d.Key }), err
		},
		"gRPC": func(asc bool) ([]string, error) {
			resp, err := (&GRPCServer{server: s}).Search(ctx, &proto.SearchRequest{Collection: "col", Sort: field, Asc: asc})
			return keysIn(resp.GetDocuments(), (*proto.Document).GetKey), err
		},
		"MCP": func(asc bool) ([]string, error) {
			resp, err := (&DirectClient{server: s}).Search(ctx, &MCPSearchRequest{Collection: "col", Sort: field, Asc: asc, Limit: 10})
			if err != nil {
				return nil, err
			}
			return keysIn(resp.Documents, func(d MCPDocument) string { return d.Key }), nil
		},
		"GraphQL": func(asc bool) ([]string, error) {
			sortBy := field
			conn, err := (&GraphQLAdapter{server: s, mcp: NewDirectClient(s)}).SearchDocuments(ctx, gql.SearchInput{Collection: "col", Sort: &sortBy, Asc: &asc})
			if err != nil {
				return nil, err
			}
			return keysIn(conn.Edges, func(e *gql.DocumentEdge) string { return e.Node.Key }), nil
		},
	}
	for name, search := range surfaces {
		for asc, want := range map[bool]string{true: "b c a undated", false: "a c b undated"} {
			got, err := search(asc)
			if err != nil || strings.Join(got, " ") != want {
				t.Errorf("%s asc=%v: %v %v, want %s", name, asc, got, err, want)
			}
		}
	}
}

func keysIn[T any](in []T, key func(T) string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = key(v)
	}
	return out
}

// A sort value the server does not know keeps meaning what it did: key order
// for the shared search, last update for gRPC.
func TestUnknownSortKeepsItsMeaning(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for i, key := range []string{"b", "c", "a"} {
		d := addTestDoc(t, s, "col", key, "en", "x", nil)
		covCRewrite(t, s, "col", d, func(d *storage.Doc) { d.UpdatedAt = int64(100 + i) })
	}
	for _, field := range []string{"", "size", "meta", "meta.", "Meta.x"} {
		page, _, err := s.searchDocuments("col", nil, field, true, 0, 10)
		if got := strings.Join(keysIn(page, func(d DocResponse) string { return d.Key }), " "); err != nil || got != "a b c" {
			t.Errorf("sort %q: %s %v, want key order", field, got, err)
		}
		resp, err := (&GRPCServer{server: s}).Search(context.Background(), &proto.SearchRequest{Collection: "col", Sort: field, Asc: true})
		if got := strings.Join(keysIn(resp.GetDocuments(), (*proto.Document).GetKey), " "); err != nil || got != "b c a" {
			t.Errorf("gRPC sort %q: %s %v, want update order", field, got, err)
		}
	}
}
