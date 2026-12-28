package fts

import (
	"errors"
	"slices"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"
)

// newPositionIndex holds the given documents' positions, keyed by ID.
func newPositionIndex(t *testing.T, docs map[string]string) *FTSIndex {
	t.Helper()
	idx := newBulkTestIndex(t)
	for id, content := range docs {
		if err := idx.IndexPositionsWithLang("c", id, content, "en"); err != nil {
			t.Fatal(err)
		}
	}
	return idx
}

func phraseIDs(t *testing.T, idx *FTSIndex, phrase string, limit int) []string {
	t.Helper()
	results, err := idx.SearchPhrase("c", phrase, limit)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.DocID)
	}
	slices.Sort(ids)
	return ids
}

func TestSearchPhrase_KeepsStopWordDistance(t *testing.T) {
	idx := newPositionIndex(t, map[string]string{
		"quoted":  "we describe the state of the art today",
		"touches": "state art funding",
		"far":     "the state pays for all of the art",
	})
	cases := map[string][]string{
		"state of the art":        {"quoted"},
		"State, of THE art":       {"quoted"},
		"the state of the art to": {"quoted"},
		"state art":               {"touches"},
		"state of art":            {},
		"of the":                  {},
	}
	for phrase, want := range cases {
		if got := phraseIDs(t, idx, phrase, 0); !slices.Equal(got, want) {
			t.Errorf("%q found %v, want %v", phrase, got, want)
		}
	}
}

// A phrase cut out of a text finds the text, whichever words it starts and
// ends with, as long as it holds a word that is indexed.
func TestSearchPhrase_EveryQuoteFindsItsText(t *testing.T) {
	text := "The end of the line is a place where all of the trains that run on it have to stop."
	idx := newPositionIndex(t, map[string]string{"doc": text})
	words := strings.Fields(text)
	for from := range words {
		for to := from + 1; to <= len(words); to++ {
			phrase := strings.Join(words[from:to], " ")
			if len(idx.tokenizeOrdered(phrase)) == 0 {
				continue
			}
			if got := phraseIDs(t, idx, phrase, 0); len(got) != 1 {
				t.Errorf("%q does not find the text it comes from", phrase)
			}
		}
	}
}

func TestSearchPhrase_LimitAndRepeats(t *testing.T) {
	idx := newPositionIndex(t, map[string]string{
		"once":  "blue whale",
		"twice": "blue whale, blue whale",
	})
	if got := phraseIDs(t, idx, "blue whale", 1); !slices.Equal(got, []string{"twice"}) {
		t.Errorf("got %v, want the document that holds the phrase twice", got)
	}
}

func TestMergePhraseResults(t *testing.T) {
	got := mergePhraseResults(
		[]FTSResult{{DocID: "a", Score: 1}, {DocID: "b", Score: 3}},
		[]FTSResult{{DocID: "a", Score: 2}, {DocID: "b", Score: 1}, {DocID: "c", Score: 1}})
	want := map[string]float64{"a": 2, "b": 3, "c": 1}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, r := range got {
		if r.Score != want[r.DocID] {
			t.Errorf("%s scored %v, want %v", r.DocID, r.Score, want[r.DocID])
		}
	}
}

func TestSearchProximity_WindowAndLimit(t *testing.T) {
	idx := newPositionIndex(t, map[string]string{
		"near":    "rust compiler systems",
		"reverse": "systems compiler rust",
		"wide":    "rust one two three four five six seven compiler systems",
		"partial": "rust compiler",
		"outside": "rust systems compiler",
	})
	results, err := idx.SearchProximity("c", "rust compiler systems", 9, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, r := range results {
		got[r.DocID] = r.Score
	}
	if len(got) != 3 || got["near"] <= got["wide"] || got["near"] != got["reverse"] {
		t.Errorf("got %v, want near and reverse ahead of wide and nothing else", got)
	}
	if results, err = idx.SearchProximity("c", "rust compiler systems", 9, 1); err != nil || len(results) != 1 {
		t.Errorf("limit 1 returned %v, %v", results, err)
	}
	// The furthest match allowed still scores above zero.
	if results, err = idx.SearchProximity("c", "rust three", 40, 0); err != nil || len(results) != 1 {
		t.Fatalf("got %v, %v", results, err)
	}
	if got := findMinSpan([]string{"one"}, nil, 5); got != 0 {
		t.Errorf("a single term spans %d, want 0", got)
	}
}

func TestSearchProximity_ScoreFloor(t *testing.T) {
	idx := newPositionIndex(t, map[string]string{"doc": "rust " + strings.Repeat("word ", 19) + "systems"})
	results, err := idx.SearchProximity("c", "rust systems", 20, 0)
	if err != nil || len(results) != 1 || results[0].Score != 0.1 {
		t.Errorf("got %+v, %v, want one result scored 0.1", results, err)
	}
}

func TestIndexPositions_ReplacesAndSkipsEmpty(t *testing.T) {
	idx := newPositionIndex(t, map[string]string{"doc": "green apple"})
	if err := idx.IndexPositions("c", "doc", "red cherry"); err != nil {
		t.Fatal(err)
	}
	if got := phraseIDs(t, idx, "green apple", 0); len(got) != 0 {
		t.Errorf("the replaced text is still found: %v", got)
	}
	if got := phraseIDs(t, idx, "red cherry", 0); len(got) != 1 {
		t.Errorf("the new text is not found: %v", got)
	}
	if err := errors.Join(idx.IndexPositions("c", "empty", "the of"),
		idx.IndexPositionsWithLang("c", "empty", "the of", "en")); err != nil {
		t.Fatal(err)
	}
}

// Entries that hold no readable positions are passed over.
func TestPositions_UnreadableEntries(t *testing.T) {
	if got := decodePositions([]byte{9, 0, 0, 0, 1}); got != nil {
		t.Errorf("a truncated entry decoded to %v", got)
	}
	idx := newPositionIndex(t, map[string]string{"doc": "green apple"})
	err := idx.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketFTSPos)
		return errors.Join(b.Put(ftspKey("c", "green", ""), encodePositions([]uint32{0})),
			b.Put(ftspKey("c", "green", "broken"), []byte{1}))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := phraseIDs(t, idx, "green apple", 0); !slices.Equal(got, []string{"doc"}) {
		t.Errorf("got %v", got)
	}
	results, err := idx.SearchProximity("c", "green apple", 3, 0)
	if err != nil || len(results) != 1 {
		t.Errorf("got %v, %v", results, err)
	}
}

func TestPositions_NoBucket(t *testing.T) {
	idx := newPositionIndex(t, nil)
	if err := idx.db.Update(func(tx *bolt.Tx) error { return tx.DeleteBucket(bucketFTSPos) }); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(idx.IndexPositions("c", "doc", "green apple"), idx.RemovePositions("c", "doc")); err != nil {
		t.Errorf("without a position bucket: %v", err)
	}
	if got := phraseIDs(t, idx, "green apple", 0); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if results, err := idx.SearchProximity("c", "green apple", 3, 0); err != nil || len(results) != 0 {
		t.Errorf("got %v, %v", results, err)
	}
}

func TestPositions_ClosedDatabase(t *testing.T) {
	idx := newPositionIndex(t, nil)
	if err := idx.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := idx.SearchPhrase("c", "green apple", 0); err == nil {
		t.Error("phrase search on a closed database reported no error")
	}
	if _, err := idx.SearchProximity("c", "green apple", 3, 0); err == nil {
		t.Error("proximity search on a closed database reported no error")
	}
}
