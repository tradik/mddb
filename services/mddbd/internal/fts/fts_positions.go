package fts

import (
	"bytes"
	"encoding/binary"
	"slices"
	"sort"
	"strings"
	"unicode"

	bolt "go.etcd.io/bbolt"
)

var bucketFTSPos = []byte("ftsp") // positional index

// ftspKey builds the positional-index bucket key.
func ftspKey(collection, term, docID string) []byte {
	return []byte("ftsp|" + collection + "|" + term + "|" + docID)
}

// ftspRevKey builds the positional reverse lookup key.
func ftspRevKey(collection, docID string) []byte {
	return []byte("ftsprev|" + collection + "|" + docID)
}

// encodePositions encodes a slice of uint32 positions as little-endian bytes.
func encodePositions(positions []uint32) []byte {
	buf := make([]byte, 4+len(positions)*4)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(len(positions))) // #nosec G115 -- position index always positive and bounded
	for i, p := range positions {
		binary.LittleEndian.PutUint32(buf[4+i*4:8+i*4], p)
	}
	return buf
}

// decodePositions decodes a little-endian encoded position slice.
func decodePositions(data []byte) []uint32 {
	if len(data) < 4 {
		return nil
	}
	count := binary.LittleEndian.Uint32(data[0:4])
	if uint32(len(data)) < 4+count*4 { // #nosec G115 -- position index always positive and bounded
		return nil
	}
	positions := make([]uint32, count)
	for i := uint32(0); i < count; i++ {
		positions[i] = binary.LittleEndian.Uint32(data[4+i*4 : 8+i*4])
	}
	return positions
}

// positionedTerm is a term and its word position in the text it came from.
type positionedTerm struct {
	term string
	pos  uint32
}

// eachPositionedTerm passes the terms of a text to emit, in order. A stop
// word yields no term but still takes up a position, so the distance between
// two terms is the same in a document and in a phrase quoted from it. A
// one-byte word takes none.
func eachPositionedTerm(text string, stemmer Stemmer, stopWords map[string]bool, emit func(positionedTerm)) {
	var pos uint32
	separator := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	for w := range strings.FieldsFuncSeq(strings.ToLower(text), separator) {
		if len(w) < 2 {
			continue
		}
		if !stopWords[w] {
			if stemmer != nil {
				w = stemmer.Stem(w)
			}
			emit(positionedTerm{term: w, pos: pos})
		}
		pos++
	}
}

// TokenizePositions splits text into a map of term -> positions (word offsets).
func (f *FTSIndex) TokenizePositions(text string) map[string][]uint32 {
	return tokenizePositions(text, f.stemmer, f.stopWords)
}

// TokenizePositionsLang splits text into a map of term -> positions using language-specific processing.
func (f *FTSIndex) TokenizePositionsLang(text, lang string) map[string][]uint32 {
	stemmer, stopWords := f.resolveLang(lang)
	return tokenizePositions(text, stemmer, stopWords)
}

func tokenizePositions(text string, stemmer Stemmer, stopWords map[string]bool) map[string][]uint32 {
	positions := make(map[string][]uint32)
	eachPositionedTerm(text, stemmer, stopWords, func(t positionedTerm) {
		positions[t.term] = append(positions[t.term], t.pos)
	})
	return positions
}

// IndexPositionsWithLang stores term positions using language-specific tokenization.
func (f *FTSIndex) IndexPositionsWithLang(collection, docID, content, lang string) error {
	positions := f.TokenizePositionsLang(content, lang)
	if len(positions) == 0 {
		return nil
	}

	return f.update(collection, func(tx *bolt.Tx) error {
		return f.indexPositionsInTx(tx, putNow, collection, docID, positions)
	})
}

// indexPositionsInTx writes one document's term positions inside a caller's
// transaction — the shared body behind IndexPositionsWithLang and the bulk
// path (GO-027).
func (f *FTSIndex) indexPositionsInTx(tx *bolt.Tx, put putFunc, collection, docID string, positions map[string][]uint32) error {
	bPos := tx.Bucket(bucketFTSPos)
	if bPos == nil {
		return nil
	}

	revKey := ftspRevKey(collection, docID)
	if old := bPos.Get(revKey); old != nil {
		oldTerms := strings.Split(string(old), ",")
		for _, term := range oldTerms {
			if term != "" {
				_ = bPos.Delete(ftspKey(collection, term, docID))
			}
		}
	}

	termList := make([]string, 0, len(positions))
	for term, posSlice := range positions {
		k := ftspKey(collection, term, docID)
		if err := put(bPos, k, encodePositions(posSlice)); err != nil {
			return err
		}
		termList = append(termList, term)
	}

	// Sorted so identical content yields identical bytes — see the note in
	// indexTermsInTx.
	sort.Strings(termList)
	return bPos.Put(revKey, []byte(strings.Join(termList, ",")))
}

// IndexPositions stores term positions for a document (used for phrase/proximity search).
func (f *FTSIndex) IndexPositions(collection, docID, content string) error {
	positions := f.TokenizePositions(content)
	if len(positions) == 0 {
		return nil
	}

	return f.update(collection, func(tx *bolt.Tx) error {
		return f.indexPositionsInTx(tx, putNow, collection, docID, positions)
	})
}

// RemovePositions removes positional index entries for a document.
func (f *FTSIndex) RemovePositions(collection, docID string) error {
	return f.update(collection, func(tx *bolt.Tx) error {
		f.removePositionsInTx(tx, collection, docID)
		return nil
	})
}

// removePositionsInTx removes positional index entries within an existing transaction.
func (f *FTSIndex) removePositionsInTx(tx *bolt.Tx, collection, docID string) {
	bPos := tx.Bucket(bucketFTSPos)
	if bPos == nil {
		return
	}

	revKey := ftspRevKey(collection, docID)
	if old := bPos.Get(revKey); old != nil {
		oldTerms := strings.Split(string(old), ",")
		for _, term := range oldTerms {
			if term != "" {
				_ = bPos.Delete(ftspKey(collection, term, docID))
			}
		}
	}
	_ = bPos.Delete(revKey)
}

// SearchPhrase finds documents containing an exact phrase: its terms in the
// same order and at the same distances. A stop word in the phrase is not in
// the index, so it stands for any one word at its place.
func (f *FTSIndex) SearchPhrase(collection string, phrase string, limit int) ([]FTSResult, error) {
	prose := f.tokenizeOrdered(phrase)
	results, err := f.searchPhraseTerms(collection, prose)
	if err != nil {
		return nil, err
	}
	// Source stores whole identifiers as positions, so "mem_page_alloc" is
	// one term there, not three (#326). Both readings are searched; a
	// document found by both keeps the higher count.
	if code := tokenizeOrderedCode(phrase); len(code) > 0 && !slices.Equal(code, prose) {
		more, err := f.searchPhraseTerms(collection, code)
		if err != nil {
			return nil, err
		}
		results = mergePhraseResults(results, more)
	}
	sortByScore(results)
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func mergePhraseResults(a, b []FTSResult) []FTSResult {
	byID := make(map[string]int, len(a))
	for i, r := range a {
		byID[r.DocID] = i
	}
	for _, r := range b {
		if i, ok := byID[r.DocID]; ok {
			if r.Score > a[i].Score {
				a[i] = r
			}
			continue
		}
		byID[r.DocID] = len(a)
		a = append(a, r)
	}
	return a
}

// countPhraseStarts counts the positions in firstPositions from which every
// later term of the phrase follows at its distance. positionsOf reads one
// term's positions in the document; each term is read once, and only while
// a start is still possible.
func countPhraseStarts(firstPositions []uint32, phraseTerms []positionedTerm, positionsOf func(term string) []uint32) int {
	starts := firstPositions
	first := phraseTerms[0]
	for _, next := range phraseTerms[1:] {
		if len(starts) == 0 {
			return 0
		}
		termPositions := positionsOf(next.term)
		kept := make([]uint32, 0, len(starts))
		for _, startPos := range starts {
			if containsPos(termPositions, startPos+next.pos-first.pos) {
				kept = append(kept, startPos)
			}
		}
		starts = kept
	}
	return len(starts)
}

// searchPhraseTerms finds documents where phraseTerms occur as far apart as
// their positions say.
func (f *FTSIndex) searchPhraseTerms(collection string, phraseTerms []positionedTerm) ([]FTSResult, error) {
	if len(phraseTerms) == 0 {
		return nil, nil
	}

	type docScore struct {
		id    string
		count int // number of phrase occurrences
	}
	scores := make(map[string]*docScore)

	err := f.view(collection, func(tx *bolt.Tx) error {
		bPos := tx.Bucket(bucketFTSPos)
		if bPos == nil {
			return nil
		}

		// Get document IDs that contain the first term
		first := phraseTerms[0]
		firstPrefix := ftspKey(collection, first.term, "")
		c := bPos.Cursor()
		for k, v := c.Seek(firstPrefix); k != nil && bytes.HasPrefix(k, firstPrefix); k, v = c.Next() {
			docID := string(k[len(firstPrefix):])
			if docID == "" {
				continue
			}

			matchCount := countPhraseStarts(decodePositions(v), phraseTerms, func(term string) []uint32 {
				return decodePositions(bPos.Get(ftspKey(collection, term, docID)))
			})
			if matchCount > 0 {
				scores[docID] = &docScore{id: docID, count: matchCount}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	matched := termsOf(phraseTerms)
	results := make([]FTSResult, 0, len(scores))
	for _, ds := range scores {
		results = append(results, FTSResult{
			DocID:        ds.id,
			Score:        float64(ds.count),
			MatchedTerms: matched,
		})
	}
	return results, nil
}

// SearchProximity finds documents where phrase terms appear within N words of each other.
func (f *FTSIndex) SearchProximity(collection string, phrase string, distance int, limit int) ([]FTSResult, error) {
	phraseTerms := termsOf(f.tokenizeOrdered(phrase))
	if len(phraseTerms) < 2 {
		return nil, nil
	}

	type docScore struct {
		id       string
		minSpan  int // closest match span
		matchCnt int
	}
	scores := make(map[string]*docScore)

	err := f.view(collection, func(tx *bolt.Tx) error {
		bPos := tx.Bucket(bucketFTSPos)
		if bPos == nil {
			return nil
		}

		// Get all docs that contain ALL terms
		docTermPositions := make(map[string]map[int][]uint32) // docID -> termIdx -> positions

		for termIdx, term := range phraseTerms {
			prefix := ftspKey(collection, term, "")
			c := bPos.Cursor()
			for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
				docID := string(k[len(prefix):])
				if docID == "" {
					continue
				}
				positions := decodePositions(v)
				if len(positions) == 0 {
					continue
				}
				if docTermPositions[docID] == nil {
					docTermPositions[docID] = make(map[int][]uint32)
				}
				docTermPositions[docID][termIdx] = positions
			}
		}

		// Check each doc: all terms must be present and within distance
		for docID, termPosMap := range docTermPositions {
			if len(termPosMap) != len(phraseTerms) {
				continue // not all terms present
			}

			// Find minimum window span containing all terms
			minSpan := findMinSpan(phraseTerms, termPosMap, distance)
			if minSpan >= 0 {
				scores[docID] = &docScore{
					id:       docID,
					minSpan:  minSpan,
					matchCnt: 1,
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
		// Score inversely proportional to span: closer = higher score
		score := float64(distance+1-ds.minSpan) / float64(distance+1)
		if score < 0.1 {
			score = 0.1
		}
		results = append(results, FTSResult{
			DocID:        ds.id,
			Score:        score,
			MatchedTerms: phraseTerms,
		})
	}

	sortByScore(results)
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

// tokenizeOrdered returns a phrase's terms in order, with their positions.
func (f *FTSIndex) tokenizeOrdered(text string) []positionedTerm {
	var terms []positionedTerm
	eachPositionedTerm(text, f.stemmer, f.stopWords, func(t positionedTerm) { terms = append(terms, t) })
	return terms
}

func termsOf(terms []positionedTerm) []string {
	out := make([]string, len(terms))
	for i, t := range terms {
		out[i] = t.term
	}
	return out
}

// containsPos checks if a position slice contains a specific value.
func containsPos(positions []uint32, target uint32) bool {
	for _, p := range positions {
		if p == target {
			return true
		}
	}
	return false
}

// findMinSpan finds the minimum window containing positions from all terms, within maxDist.
func findMinSpan(terms []string, termPosMap map[int][]uint32, maxDist int) int {
	if len(terms) < 2 {
		return 0
	}

	// Simple approach: check all combinations of first and last term positions
	firstPositions := termPosMap[0]
	lastPositions := termPosMap[len(terms)-1]

	bestSpan := -1
	for _, fp := range firstPositions {
		for _, lp := range lastPositions {
			var span int
			if lp >= fp {
				span = int(lp - fp)
			} else {
				span = int(fp - lp)
			}
			if span <= maxDist {
				// Verify all middle terms have positions within this window
				minPos := fp
				maxPos := lp
				if minPos > maxPos {
					minPos, maxPos = maxPos, minPos
				}
				allFound := true
				for termIdx := 1; termIdx < len(terms)-1; termIdx++ {
					found := false
					for _, p := range termPosMap[termIdx] {
						if p >= minPos && p <= maxPos {
							found = true
							break
						}
					}
					if !found {
						allFound = false
						break
					}
				}
				if allFound && (bestSpan < 0 || span < bestSpan) {
					bestSpan = span
				}
			}
		}
	}
	return bestSpan
}
