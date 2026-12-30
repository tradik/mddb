package fts

import (
	"reflect"
	"testing"
)

// germanIndex holds one document indexed in German: its terms are German
// stems, which the default (English) stemmer does not produce.
func germanIndex(t *testing.T) *FTSIndex {
	t.Helper()
	idx, cleanup := newLangFTS(t)
	t.Cleanup(cleanup)
	const content = "Wir wohnen in alten Häusern am Fluss"
	if err := idx.IndexWithLang("c", "de1", content, "de"); err != nil {
		t.Fatal(err)
	}
	if err := idx.IndexPositionsWithLang("c", "de1", content, "de"); err != nil {
		t.Fatal(err)
	}
	if err := idx.IndexFieldsWithLang("c", "de1", map[string]string{"content": content}, "de"); err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestForLangWithoutALanguageIsTheIndexItself(t *testing.T) {
	idx, cleanup := newLangFTS(t)
	defer cleanup()
	if idx.ForLang("") != idx {
		t.Error("an empty language must not copy the index")
	}
	var none *FTSIndex
	if none.ForLang("de") != nil {
		t.Error("a nil index has no view")
	}
}

func TestForLangLeavesTheSharedIndexUnchanged(t *testing.T) {
	idx, cleanup := newLangFTS(t)
	defer cleanup()
	before := idx.Stemmer()
	view := idx.ForLang("de")
	if view == idx || view.Stemmer() == before {
		t.Fatal("the German view must carry its own stemmer")
	}
	if idx.Stemmer() != before {
		t.Fatal("the shared index's stemmer changed")
	}
}

func TestForLangKeepsStemmingOffOnAnUnstemmedView(t *testing.T) {
	idx, cleanup := newLangFTS(t)
	defer cleanup()
	if view := idx.QueryView(true, false).ForLang("de"); view.Stemmer() != nil {
		t.Fatal("disableStem must hold for the language view too")
	}
}

// Every mode tokenizes the query in the request's language. Only bm25f did;
// the others stemmed in the default language and missed the document.
func TestSearchModesTokenizeInTheRequestLanguage(t *testing.T) {
	shared := germanIndex(t)
	idx := shared.ForLang("de")
	modes := map[string]func(*FTSIndex) ([]FTSResult, error){
		"tfidf":     func(i *FTSIndex) ([]FTSResult, error) { return i.Search("c", "Häuser", 10) },
		"bm25":      func(i *FTSIndex) ([]FTSResult, error) { return i.SearchBM25("c", "Häuser", 10, DefaultBM25) },
		"pmisparse": func(i *FTSIndex) ([]FTSResult, error) { return i.SearchPMISparse("c", "Häuser", 10) },
		"fuzzy":     func(i *FTSIndex) ([]FTSResult, error) { return i.SearchBM25Fuzzy("c", "Häuser", 10, 1, DefaultBM25) },
		"phrase":    func(i *FTSIndex) ([]FTSResult, error) { return i.SearchPhrase("c", "alte Häuser", 10) },
		"proximity": func(i *FTSIndex) ([]FTSResult, error) { return i.SearchProximity("c", "wohnen Häuser", 5, 10) },
		"boolean": func(i *FTSIndex) ([]FTSResult, error) {
			return i.SearchBoolean("c", ParseAdvancedQuery("Häuser AND Flüsse"), 10)
		},
		"expression": func(i *FTSIndex) ([]FTSResult, error) { return searchExpression(i, "Häuser AND \"alte Häuser\"", 10) },
		"wildcard":   func(i *FTSIndex) ([]FTSResult, error) { return i.SearchWildcard("c", "Häuser", 10) },
	}
	for name, search := range modes {
		t.Run(name, func(t *testing.T) {
			results, err := search(idx)
			if err != nil {
				t.Fatal(err)
			}
			if got := docIDs(results); !reflect.DeepEqual(got, []string{"de1"}) {
				t.Fatalf("in German found %v, want [de1]", got)
			}
			// The defect: the same query in the default language.
			results, err = search(shared)
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 0 {
				t.Fatalf("the default language found %v; the test no longer tells the languages apart", docIDs(results))
			}
		})
	}
}

// A phrase keeps its distances in the request's language: "in" is a German
// stop word and stands for any one word.
func TestPhraseUsesTheRequestLanguageStopWords(t *testing.T) {
	idx := germanIndex(t).ForLang("de")
	results, err := idx.SearchPhrase("c", "wohnen in alten Häusern", 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := docIDs(results); !reflect.DeepEqual(got, []string{"de1"}) {
		t.Fatalf("found %v, want [de1]", got)
	}
}
