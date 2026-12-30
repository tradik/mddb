package fts

import (
	"bytes"
	"encoding/binary"
	"math"
	"mddb/internal/sliceutil"
	"strings"
	"unicode/utf8"

	bolt "go.etcd.io/bbolt"
)

// levenshteinDistance is the edit distance between two terms, counted in
// characters: "żółw" and "żółć" are one edit apart, as "abcd" and "abce" are.
// Counted in bytes, a changed non-ASCII letter cost two or more edits and
// fell outside the distance the query asked for.
func levenshteinDistance(a, b string) int {
	if isASCII(a) && isASCII(b) {
		return editDistance([]byte(a), []byte(b))
	}
	return editDistance([]rune(a), []rune(b))
}

// isASCII reports whether every character of s takes one byte.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// editDistance is the Levenshtein distance between two sequences, in two
// rows of the shorter one's length.
func editDistance[T byte | rune](a, b []T) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	prev := make([]int, len(a)+1)
	curr := make([]int, len(a)+1)
	for i := range prev {
		prev[i] = i
	}
	for j := 1; j <= len(b); j++ {
		curr[0] = j
		for i := 1; i <= len(a); i++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[i] = min(prev[i]+1, curr[i-1]+1, prev[i-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(a)]
}

// withinEditDistance checks the cheap length bound before the Levenshtein
// distance. Lengths are in characters, as the distance is.
func withinEditDistance(a, b string, maxDist int) bool {
	diff := utf8.RuneCountInString(a) - utf8.RuneCountInString(b)
	if diff < 0 {
		diff = -diff
	}
	return diff <= maxDist && levenshteinDistance(a, b) <= maxDist
}

// fuzzyExpand maps every indexed term within maxDist of a query term to that
// query term; an indexed query term maps to itself. Query terms are tried in
// order, so an indexed term near two of them is always credited to the same one.
func fuzzyExpand(indexed map[string]struct{}, queryTerms map[string]int, maxDist int) map[string]string {
	expanded := make(map[string]string)
	for _, qt := range sortedKeys(queryTerms) {
		if _, ok := indexed[qt]; ok {
			expanded[qt] = qt
		}
		for it := range indexed {
			if it == qt || !withinEditDistance(qt, it, maxDist) {
				continue
			}
			if _, exists := expanded[it]; !exists {
				expanded[it] = qt
			}
		}
	}
	return expanded
}

// expandFuzzyTerms scans the FTS bucket for indexed terms matching query terms
// within the given edit distance. Returns a map of expandedTerm -> originalQueryTerm.
func (f *FTSIndex) expandFuzzyTerms(tx *bolt.Tx, collection string, queryTerms map[string]int, maxDist int) map[string]string {
	bFTS := tx.Bucket(bucketFTS)
	if bFTS == nil {
		return nil
	}

	// Collect unique indexed terms for this collection
	collPrefix := []byte("fts|" + collection + "|")
	indexedTerms := make(map[string]struct{})

	c := bFTS.Cursor()
	for k, _ := c.Seek(collPrefix); k != nil && bytes.HasPrefix(k, collPrefix); k, _ = c.Next() {
		rest := string(k[len(collPrefix):])
		pipe := strings.IndexByte(rest, '|')
		if pipe <= 0 {
			continue
		}
		term := rest[:pipe]
		indexedTerms[term] = struct{}{}
	}

	return fuzzyExpand(indexedTerms, queryTerms, maxDist)
}

const fuzzyPenalty = 0.8 // Score multiplier for fuzzy (non-exact) matches

// fuzzyLabelSeparator joins the query term and the indexed term it matched in
// a result's matched terms ("neddle~needle"); alone in front, it marks a term
// the query was expanded with ("~pin"). No indexed term contains it.
const fuzzyLabelSeparator = "~"

// SearchFuzzy performs TF-IDF search with fuzzy term matching.
func (f *FTSIndex) SearchFuzzy(collection, query string, limit, maxDist int) ([]FTSResult, error) {
	queryTerms := f.TokenizeQuery(collection, query)
	if len(queryTerms) == 0 {
		return nil, nil
	}

	type docScore struct {
		id           string
		totalTF      float64
		matchedTerms []string
	}
	scores := make(map[string]*docScore)

	err := f.view(collection, func(tx *bolt.Tx) error {
		bFTS := tx.Bucket(bucketFTS)
		if bFTS == nil {
			return nil
		}

		expanded := f.expandFuzzyTerms(tx, collection, queryTerms, maxDist)
		if len(expanded) == 0 {
			return nil
		}

		for _, term := range sortedKeys(expanded) {
			origTerm := expanded[term]
			isExact := term == origTerm
			prefix := ftsKey(collection, term, "")
			c := bFTS.Cursor()
			for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
				docID := string(k[len(prefix):])
				if docID == "" {
					continue
				}

				tf := float64(1)
				if len(v) >= 4 {
					tf = float64(binary.LittleEndian.Uint32(v))
				}
				logTF := math.Log1p(tf)
				if !isExact {
					logTF *= fuzzyPenalty
				}

				ds, ok := scores[docID]
				if !ok {
					ds = &docScore{id: docID}
					scores[docID] = ds
				}
				ds.totalTF += logTF
				// Attribute to the original query term with fuzzy indicator
				if isExact {
					ds.matchedTerms = append(ds.matchedTerms, origTerm)
				} else {
					ds.matchedTerms = append(ds.matchedTerms, origTerm+fuzzyLabelSeparator+term)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	queryTermCount := float64(len(queryTerms))
	results := make([]FTSResult, 0, len(scores))
	for _, ds := range scores {
		matchRatio := float64(len(sliceutil.Unique(ds.matchedTerms))) / queryTermCount
		avgTF := ds.totalTF / float64(len(ds.matchedTerms))
		score := matchRatio * (0.5 + 0.5*math.Min(avgTF/5.0, 1.0))

		results = append(results, FTSResult{
			DocID:        ds.id,
			Score:        score,
			MatchedTerms: sliceutil.Unique(ds.matchedTerms),
		})
	}

	return rankResults(results, limit), nil
}

// SearchBM25Fuzzy performs BM25 search with fuzzy term matching.
func (f *FTSIndex) SearchBM25Fuzzy(collection, query string, limit, maxDist int, p BM25Params) ([]FTSResult, error) {
	queryTerms := f.TokenizeQuery(collection, query)
	if len(queryTerms) == 0 {
		return nil, nil
	}

	type docScore struct {
		id           string
		score        float64
		matchedTerms []string
	}
	scores := make(map[string]*docScore)

	err := f.view(collection, func(tx *bolt.Tx) error {
		bFTS := tx.Bucket(bucketFTS)
		if bFTS == nil {
			return nil
		}
		bRev := tx.Bucket(bucketFTSRev)
		if bRev == nil {
			return nil
		}

		// Load collection stats for avgdl
		statKey := ftsStatKey(collection)
		stats := collectionStats{}
		if raw := bRev.Get(statKey); raw != nil {
			stats = decodeCollectionStats(raw)
		}
		totalDocs := float64(stats.TotalDocs)
		avgdl := float64(0)
		if stats.TotalDocs > 0 {
			avgdl = float64(stats.TotalTerms) / totalDocs
		}
		if avgdl == 0 {
			avgdl = 1
		}

		expanded := f.expandFuzzyTerms(tx, collection, queryTerms, maxDist)
		if len(expanded) == 0 {
			return nil
		}

		for _, term := range sortedKeys(expanded) {
			origTerm := expanded[term]
			isExact := term == origTerm

			// Count document frequency
			var df int
			prefix := ftsKey(collection, term, "")
			c := bFTS.Cursor()
			for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
				docID := string(k[len(prefix):])
				if docID != "" {
					df++
				}
			}

			idf := math.Log((totalDocs-float64(df)+0.5)/(float64(df)+0.5) + 1)

			c = bFTS.Cursor()
			for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
				docID := string(k[len(prefix):])
				if docID == "" {
					continue
				}

				tf := float64(1)
				if len(v) >= 4 {
					tf = float64(binary.LittleEndian.Uint32(v))
				}

				dl := avgdl
				if meta := bRev.Get(ftsMetaKey(collection, docID)); len(meta) >= 4 {
					dl = float64(binary.LittleEndian.Uint32(meta))
				}

				bm25Score := p.termScore(idf, tf, dl, avgdl)
				if !isExact {
					bm25Score *= fuzzyPenalty
				}

				ds, ok := scores[docID]
				if !ok {
					ds = &docScore{id: docID}
					scores[docID] = ds
				}
				ds.score += bm25Score
				if isExact {
					ds.matchedTerms = append(ds.matchedTerms, origTerm)
				} else {
					ds.matchedTerms = append(ds.matchedTerms, origTerm+fuzzyLabelSeparator+term)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	results := make([]FTSResult, 0, len(scores))
	for _, ds := range scores {
		results = append(results, FTSResult{
			DocID:        ds.id,
			Score:        ds.score,
			MatchedTerms: sliceutil.Unique(ds.matchedTerms),
		})
	}

	return rankResults(results, limit), nil
}
