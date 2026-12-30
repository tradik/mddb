package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"mddb/internal/fts"
)

// stemmingTestServer is a handler test server whose index stems as a started
// server does: English by default, each document in its own language.
func stemmingTestServer(t *testing.T) *Server {
	t.Helper()
	s, cleanup := newHandlerTestServer(t)
	t.Cleanup(cleanup)
	reg := fts.NewLangRegistry("en")
	fts.RegisterDefaultLanguages(reg)
	s.FTSIndex.SetStemmer(fts.NewPorterStemmer())
	s.FTSIndex.SetLangRegistry(reg)
	return s
}

// A search request's lang decides how every mode tokenizes the query, and a
// highlight marks the words whose stem matched. Only bm25f used to honour
// lang; "Häuser" stemmed as English never met the German stem in the index.
func TestSearchRequestLanguageReachesEveryMode(t *testing.T) {
	s := stemmingTestServer(t)
	addTestDoc(t, s, "wohnen", "haus", "de", "Wir wohnen in alten Häusern am Fluss", nil)

	for name, req := range map[string]FTSSearchRequest{
		"bm25":      {Query: "Häuser", Algorithm: "bm25"},
		"tfidf":     {Query: "Häuser", Algorithm: "tfidf"},
		"bm25f":     {Query: "Häuser", Algorithm: "bm25f"},
		"pmisparse": {Query: "Häuser", Algorithm: "pmisparse"},
		"fuzzy":     {Query: "Häuser", Algorithm: "bm25", Fuzzy: 1},
		"phrase":    {Query: `"alte Häuser"`},
		"boolean":   {Query: "Häuser AND Flüsse"},
	} {
		t.Run(name, func(t *testing.T) {
			req.Collection, req.Lang, req.Highlight = "wohnen", "de", true
			resp, err := s.searchFTS(context.Background(), req, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if resp.Total != 1 {
				t.Fatalf("found %d documents in German, want 1", resp.Total)
			}
			if got := resp.Results[0].Highlights; len(got) != 1 || !strings.Contains(got[0].Fragment, "<mark>Häusern</mark>") {
				t.Fatalf("highlights %+v do not mark Häusern", got)
			}
			req.Lang = ""
			resp, err = s.searchFTS(context.Background(), req, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if resp.Total != 0 && name != "fuzzy" {
				t.Fatalf("the default language found %d documents; the test no longer tells the languages apart", resp.Total)
			}
		})
	}
}

func TestHybridKeywordHalfUsesTheRequestLanguage(t *testing.T) {
	s := stemmingTestServer(t)
	doc := addTestDoc(t, s, "wohnen", "haus", "de", "Wir wohnen in alten Häusern am Fluss", nil)
	for _, algorithm := range []string{"bm25", "pmisparse", "bm25f"} {
		res, err := s.runFTSSearch(HybridSearchRequest{Collection: "wohnen", Query: "Häuser", TopK: 5, Algorithm: algorithm, Lang: "de"})
		if err != nil || len(res) != 1 || res[0].DocID != doc.ID {
			t.Errorf("%s: %+v %v", algorithm, res, err)
		}
	}
}

func TestHighlightMarksInflectedWords(t *testing.T) {
	s := stemmingTestServer(t)
	addTestDoc(t, s, "sewing", "kit", "en", "A box of sharp needles and thread", nil)
	resp, err := s.searchFTS(context.Background(),
		FTSSearchRequest{Collection: "sewing", Query: "needle", Highlight: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.Results[0].Highlights) != 1 ||
		!strings.Contains(resp.Results[0].Highlights[0].Fragment, "<mark>needles</mark>") {
		t.Fatalf("results %+v do not mark needles", resp.Results)
	}
}
