package fts

import (
	"sort"
)

// sortByScore orders results by descending score. Equal scores are ordered by
// document id, so the same query always answers in the same order and a limit
// always keeps the same documents.
func sortByScore(results []FTSResult) {
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].DocID < results[j].DocID
	})
}

// rankResults sorts results by score and keeps the first limit of them; a
// limit of zero or less keeps all.
func rankResults(results []FTSResult, limit int) []FTSResult {
	sortByScore(results)
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	return results
}

// sortedKeys returns the keys of m in ascending order. Scoring walks query
// terms in this order: a document's score is a floating-point sum over terms,
// and summing in map order gave the same document scores that differed in the
// last digit from one call to the next.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
