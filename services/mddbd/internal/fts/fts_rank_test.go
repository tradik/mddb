package fts

import (
	"fmt"
	"reflect"
	"testing"
)

func docIDs(results []FTSResult) []string {
	ids := make([]string, len(results))
	for i, r := range results {
		ids[i] = r.DocID
	}
	return ids
}

func TestRankResultsOrdersEqualScoresByDocID(t *testing.T) {
	results := []FTSResult{
		{DocID: "c", Score: 1},
		{DocID: "a", Score: 1},
		{DocID: "z", Score: 2},
		{DocID: "b", Score: 1},
	}
	got := docIDs(rankResults(results, 3))
	if want := []string{"z", "a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ranked %v, want %v", got, want)
	}
}

func TestRankResultsKeepsAllWithoutLimit(t *testing.T) {
	results := []FTSResult{{DocID: "b", Score: 1}, {DocID: "a", Score: 1}}
	for _, limit := range []int{0, -1, 5} {
		if got := rankResults(results, limit); len(got) != 2 {
			t.Fatalf("limit %d kept %d results, want 2", limit, len(got))
		}
	}
}

func TestSortedKeys(t *testing.T) {
	got := sortedKeys(map[string]int{"b": 1, "c": 2, "a": 3})
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sortedKeys = %v, want %v", got, want)
	}
	if got := sortedKeys(map[string]bool{}); len(got) != 0 {
		t.Fatalf("sortedKeys of an empty map = %v", got)
	}
}

// tiedIndex holds documents that every algorithm scores alike: the same
// words, the same length.
func tiedIndex(t *testing.T) *FTSIndex {
	t.Helper()
	idx, cleanup := newLangFTS(t)
	t.Cleanup(cleanup)
	for i := 9; i >= 0; i-- {
		id := fmt.Sprintf("doc%d", i)
		content := "quick brown needle sharp thread"
		if err := idx.Index("c", id, content); err != nil {
			t.Fatal(err)
		}
		if err := idx.IndexPositions("c", id, content); err != nil {
			t.Fatal(err)
		}
		if err := idx.IndexFields("c", id, map[string]string{"content": content}); err != nil {
			t.Fatal(err)
		}
	}
	return idx
}

// Every search mode must answer a query the same way each time: with equal
// scores the order, and so the documents a limit keeps, used to follow map
// iteration.
func TestSearchModesBreakTiesByDocID(t *testing.T) {
	idx := tiedIndex(t)
	const query = "quick needle thread"
	want := []string{"doc0", "doc1", "doc2"}
	tokens := idx.TokenizeQuery("c", query)
	modes := map[string]func() ([]FTSResult, error){
		"tfidf":      func() ([]FTSResult, error) { return idx.Search("c", query, 3) },
		"bm25":       func() ([]FTSResult, error) { return idx.SearchBM25("c", query, 3, DefaultBM25) },
		"bm25f":      func() ([]FTSResult, error) { return idx.SearchBM25F("c", tokens, 3, nil, DefaultBM25) },
		"pmisparse":  func() ([]FTSResult, error) { return idx.SearchPMISparse("c", query, 3) },
		"fuzzy":      func() ([]FTSResult, error) { return idx.SearchFuzzy("c", query, 3, 1) },
		"bm25Fuzzy":  func() ([]FTSResult, error) { return idx.SearchBM25Fuzzy("c", query, 3, 1, DefaultBM25) },
		"bm25fFuzzy": func() ([]FTSResult, error) { return idx.SearchBM25FFuzzy("c", tokens, 3, 1, nil, DefaultBM25) },
		"pmiFuzzy":   func() ([]FTSResult, error) { return idx.SearchPMISparseFuzzy("c", query, 3, 1) },
		"boolean":    func() ([]FTSResult, error) { return idx.SearchBoolean("c", ParseAdvancedQuery("quick AND needle"), 3) },
		"phrase":     func() ([]FTSResult, error) { return idx.SearchPhrase("c", "quick brown", 3) },
		"proximity":  func() ([]FTSResult, error) { return idx.SearchProximity("c", "quick needle", 5, 3) },
		"wildcard":   func() ([]FTSResult, error) { return idx.SearchWildcard("c", "need*", 3) },
		"expression": func() ([]FTSResult, error) { return searchExpression(idx, "quick AND needle", 3) },
	}
	for name, search := range modes {
		t.Run(name, func(t *testing.T) {
			for run := 0; run < 20; run++ {
				results, err := search()
				if err != nil {
					t.Fatal(err)
				}
				if got := docIDs(results); !reflect.DeepEqual(got, want) {
					t.Fatalf("run %d answered %v, want %v", run, got, want)
				}
			}
		})
	}
}

func searchExpression(idx *FTSIndex, query string, limit int) ([]FTSResult, error) {
	expr, err := ParseQueryExpression(query)
	if err != nil {
		return nil, err
	}
	return idx.EvaluateExpression("c", expr, limit)
}

// A document's score is a sum over the query's terms. Summed in map order it
// differed in the last digit between calls, and two near-equal documents
// changed places.
func TestScoresAreIdenticalBetweenCalls(t *testing.T) {
	idx, cleanup := newLangFTS(t)
	defer cleanup()
	docs := map[string]string{
		"a": "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda",
		"b": "alpha alpha beta gamma gamma delta zeta zeta theta kappa kappa mu",
		"c": "beta delta epsilon epsilon eta iota iota lambda nu xi omicron",
	}
	for id, content := range docs {
		if err := idx.Index("c", id, content); err != nil {
			t.Fatal(err)
		}
	}
	const query = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda"
	first, err := idx.SearchBM25("c", query, 0, DefaultBM25)
	if err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 50; run++ {
		again, err := idx.SearchBM25("c", query, 0, DefaultBM25)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("run %d: %v, first %v", run, again, first)
		}
	}
}
