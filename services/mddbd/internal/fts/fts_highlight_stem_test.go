package fts

import (
	"reflect"
	"testing"
)

func fragments(hs []Highlight) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.Fragment
	}
	return out
}

// A result's matched terms are stems. "needl" stands in no document, so
// nothing was marked for a stemmed query.
func TestHighlightMarksWordsWhoseStemMatched(t *testing.T) {
	stemmer := NewPorterStemmer()
	if stemmer.Stem("needles") != "needl" {
		t.Skip("the stemmer no longer reduces needles to needl")
	}
	got := ExtractHighlights("Two Needles and one needle; needless to say.", []string{"needl"},
		HighlightOptions{Stemmer: stemmer})
	want := []string{"Two <mark>Needles</mark> and one <mark>needle</mark>; needless to say."}
	if stemmer.Stem("needless") == "needl" {
		want = []string{"Two <mark>Needles</mark> and one <mark>needle</mark>; <mark>needless</mark> to say."}
	}
	if !reflect.DeepEqual(fragments(got), want) {
		t.Fatalf("fragments %q, want %q", fragments(got), want)
	}
	if !reflect.DeepEqual(got[0].MatchedTerms, []string{"needl"}) {
		t.Fatalf("matched terms %v, want [needl]", got[0].MatchedTerms)
	}
}

func TestHighlightWithoutAStemmerMarksOnlyWholeTerms(t *testing.T) {
	got := ExtractHighlights("Two needles and one needl.", []string{"needl"}, HighlightOptions{})
	want := []string{"Two needles and one <mark>needl</mark>."}
	if !reflect.DeepEqual(fragments(got), want) {
		t.Fatalf("fragments %q, want %q", fragments(got), want)
	}
}

// A word equal to its stem is found both as written and by its stem; it is
// marked once.
func TestHighlightMarksAWordOnce(t *testing.T) {
	hits := findTermHits("cat cats", []string{"cat"}, NewPorterStemmer())
	want := []termHit{{term: "cat", start: 0, end: 3}, {term: "cat", start: 4, end: 8}}
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("hits %+v, want %+v", hits, want)
	}
}

// The index splits words on "_", so the document matched by the word after
// it; the highlight marks that word.
func TestHighlightMarksAStemInsideAnIdentifier(t *testing.T) {
	got := ExtractHighlights("see sewing_needles here", []string{"needl"}, HighlightOptions{Stemmer: NewPorterStemmer()})
	want := []string{"see sewing_<mark>needles</mark> here"}
	if !reflect.DeepEqual(fragments(got), want) {
		t.Fatalf("fragments %q, want %q", fragments(got), want)
	}
}

func TestHighlightStemOffsetsSurviveCaseFolding(t *testing.T) {
	// "Ⱥ" is two bytes and its lowercase three: offsets in the folded text
	// are not offsets in the content.
	content := "Ⱥ Needles"
	hits := findTermHits(content, []string{"needl"}, NewPorterStemmer())
	if len(hits) != 1 || content[hits[0].start:hits[0].end] != "Needles" {
		t.Fatalf("hits %+v do not span \"Needles\"", hits)
	}
}

// A fuzzy match is labelled "query~indexed" and an expansion "~indexed";
// the document holds the indexed term.
func TestHighlightMarksFuzzyAndExpandedTerms(t *testing.T) {
	cases := []struct {
		name    string
		content string
		terms   []string
		want    []string
	}{
		{"fuzzy", "a sharp needle", []string{"neddle~needle"}, []string{"a sharp <mark>needle</mark>"}},
		{"fuzzy with the exact spelling too", "neddle or needle", []string{"neddle~needle"},
			[]string{"<mark>neddle</mark> or <mark>needle</mark>"}},
		{"expansion", "a sharp pin", []string{"~pin"}, []string{"a sharp <mark>pin</mark>"}},
		{"negation marker", "plain text", []string{negatedMarker, "plain"}, []string{"<mark>plain</mark> text"}},
		{"blank terms", "plain text", []string{" ", "~", "Plain "}, []string{"<mark>plain</mark> text"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ExtractHighlights(c.content, c.terms, HighlightOptions{})
			if !reflect.DeepEqual(fragments(got), c.want) {
				t.Fatalf("fragments %q, want %q", fragments(got), c.want)
			}
		})
	}
}

func TestHighlightStemsInTheQueryLanguage(t *testing.T) {
	idx, cleanup := newLangFTS(t)
	defer cleanup()
	german := idx.ForLang("de")
	terms := make([]string, 0, 1)
	for term := range german.TokenizeQuery("c", "Häuser") {
		terms = append(terms, term)
	}
	got := ExtractHighlights("Wir wohnen in alten Häusern.", terms, HighlightOptions{Stemmer: german.Stemmer()})
	want := []string{"Wir wohnen in alten <mark>Häusern</mark>."}
	if !reflect.DeepEqual(fragments(got), want) {
		t.Fatalf("fragments %q, want %q (terms %v)", fragments(got), want, terms)
	}
}
