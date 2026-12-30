package fts

import (
	"reflect"
	"testing"
)

// Edit distance counts characters. In bytes, one changed non-ASCII letter
// cost two or more edits and fell outside the distance asked for.
func TestLevenshteinDistanceCountsCharacters(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"żółw", "żółć", 1},
		{"żółw", "zolw", 3},
		{"łódź", "łódźi", 1},
		{"naïve", "naive", 1},
		{"日本語", "日本", 1},
		{"", "żół", 3},
		{"kitten", "sitting", 3},
		{"abc", "", 3},
	}
	for _, c := range cases {
		if got := levenshteinDistance(c.a, c.b); got != c.want {
			t.Errorf("levenshteinDistance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := levenshteinDistance(c.b, c.a); got != c.want {
			t.Errorf("levenshteinDistance(%q, %q) = %d, want %d", c.b, c.a, got, c.want)
		}
	}
}

func TestWithinEditDistanceMeasuresLengthInCharacters(t *testing.T) {
	// Three characters apart, but six bytes: the length bound must not let
	// the byte count decide.
	if !withinEditDistance("żółć", "żółćąęś", 3) {
		t.Error("three added characters are within distance 3")
	}
	if withinEditDistance("żółć", "żółćąęś", 2) {
		t.Error("three added characters are not within distance 2")
	}
	if !withinEditDistance("cat", "cut", 1) || withinEditDistance("cat", "dog", 1) {
		t.Error("ASCII distances changed")
	}
}

func TestFuzzyExpandCreditsATermToTheSameQueryTermEachTime(t *testing.T) {
	indexed := map[string]struct{}{"cat": {}, "cot": {}, "cut": {}}
	// "cut" is one edit from both query terms.
	want := map[string]string{"cat": "cat", "cot": "cot", "cut": "cat"}
	for run := 0; run < 50; run++ {
		got := fuzzyExpand(indexed, map[string]int{"cot": 1, "cat": 1}, 1)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %v, want %v", run, got, want)
		}
	}
}

// unstemmedIndex indexes words as written, so a test controls the terms.
func unstemmedIndex(t *testing.T, docs map[string]string) *FTSIndex {
	t.Helper()
	idx := NewFTSIndex(openTestDB(t))
	if err := idx.EnsureBuckets(); err != nil {
		t.Fatal(err)
	}
	for id, content := range docs {
		if err := idx.Index("c", id, content); err != nil {
			t.Fatal(err)
		}
		if err := idx.IndexFields("c", id, map[string]string{"content": content}); err != nil {
			t.Fatal(err)
		}
	}
	return idx
}

func TestFuzzySearchFindsOneChangedNonASCIILetter(t *testing.T) {
	idx := unstemmedIndex(t, map[string]string{"turtle": "stary żółw", "other": "stary pies"})
	tokens := idx.TokenizeQuery("c", "żółć")
	searches := map[string]func() ([]FTSResult, error){
		"tfidf":     func() ([]FTSResult, error) { return idx.SearchFuzzy("c", "żółć", 10, 1) },
		"bm25":      func() ([]FTSResult, error) { return idx.SearchBM25Fuzzy("c", "żółć", 10, 1, DefaultBM25) },
		"bm25f":     func() ([]FTSResult, error) { return idx.SearchBM25FFuzzy("c", tokens, 10, 1, nil, DefaultBM25) },
		"pmisparse": func() ([]FTSResult, error) { return idx.SearchPMISparseFuzzy("c", "żółć", 10, 1) },
	}
	for name, search := range searches {
		t.Run(name, func(t *testing.T) {
			results, err := search()
			if err != nil {
				t.Fatal(err)
			}
			if got := docIDs(results); !reflect.DeepEqual(got, []string{"turtle"}) {
				t.Fatalf("found %v, want [turtle]", got)
			}
			if want := []string{"żółć~żółw"}; !reflect.DeepEqual(results[0].MatchedTerms, want) {
				t.Fatalf("matched terms %v, want %v", results[0].MatchedTerms, want)
			}
		})
	}
}

func TestWildcardMatchCountsCharacters(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          bool
	}{
		{"ż?łw", "żółw", true},
		{"?", "ż", true},
		{"??", "ż", false},
		{"?ółw", "żółw", true},
		{"*ó*", "żółw", true},
		{"ż*", "żółw", true},
		{"ż?", "żółw", false},
		{"日?語", "日本語", true},
		{"c?t", "cat", true},
		{"c?t", "caat", false},
		{"c*t", "caat", true},
		{"*", "", true},
		{"a*b*c", "aXbYd", false},
	}
	for _, c := range cases {
		if got := wildcardMatch(c.pattern, c.text); got != c.want {
			t.Errorf("wildcardMatch(%q, %q) = %v, want %v", c.pattern, c.text, got, c.want)
		}
	}
}

func TestSearchWildcardQuestionMarkMatchesANonASCIILetter(t *testing.T) {
	idx := unstemmedIndex(t, map[string]string{"turtle": "stary żółw", "other": "stary pies"})
	results, err := idx.SearchWildcard("c", "ż?łw", 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := docIDs(results); !reflect.DeepEqual(got, []string{"turtle"}) {
		t.Fatalf("found %v, want [turtle]", got)
	}
}
