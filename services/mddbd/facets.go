package main

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	"mddb/internal/storage"
	"mddb/internal/ttl"

	bolt "go.etcd.io/bbolt"
)

// Facet scopes (#311). "returned" counts over the page a search hands back;
// "all" counts over every document that matched, before pagination.
const (
	facetScopeReturned = "returned"
	facetScopeAll      = "all"
)

// FacetResult holds per-key bucket lists keyed by metadata field name.
// Encoded as a JSON object so clients can index it like `facets.category[0]`.
// FacetBucket is reused from aggregation.go to keep a single wire shape across
// /v1/aggregate and the new inline /v1/fts + /v1/hybrid-search facets.
type FacetResult map[string][]FacetBucket

// computeFacets walks the resolved documents once and tallies counts for each
// requested metadata key. Unknown/missing keys produce an empty bucket list
// (not omitted) so UIs can render a stable set of facet groups across queries.
// maxPerKey clamps the per-key bucket list; 0 disables the cap.
func computeFacets(docs []storage.Doc, facetBy []string, maxPerKey int) FacetResult {
	if len(facetBy) == 0 || len(docs) == 0 {
		return nil
	}
	// key → value → count
	raw := make(map[string]map[string]int, len(facetBy))
	for _, k := range facetBy {
		if k == "" {
			continue
		}
		raw[k] = make(map[string]int)
	}
	for _, d := range docs {
		if d.Meta == nil {
			continue
		}
		for k, counts := range raw {
			vals, ok := d.Meta[k]
			if !ok {
				continue
			}
			for _, v := range vals {
				counts[v]++
			}
		}
	}

	return facetResultFrom(raw, maxPerKey)
}

// computeFacetsOverMatches counts facet values over a whole match set by
// walking the metadata index, not the documents: a match set can be the whole
// collection, and decoding every document to read its meta is the expensive
// way to learn what the index already holds.
func (s *Server) computeFacetsOverMatches(collection string, matches map[string]bool, facetBy []string, maxPerKey int) FacetResult {
	if len(facetBy) == 0 {
		return nil
	}
	raw := make(map[string]map[string]int, len(facetBy))
	_ = s.DBViewC(collection, func(tx *bolt.Tx) error {
		bIdx := tx.Bucket([]byte("idxmeta"))
		for _, k := range facetBy {
			if k != "" {
				raw[k] = countFacetValues(bIdx, collection, k, matches)
			}
		}
		return nil
	})
	return facetResultFrom(raw, maxPerKey)
}

// countFacetValues counts, per value of one metadata key, the documents of
// ids that have it, from the metadata index.
//
// Index keys are "meta|<coll>|<key>|<value>|<docID>", and both a value and a
// document ID may contain '|', so the boundary between them cannot be found
// by splitting. It is found by trying each '|' until the rest is one of ids.
func countFacetValues(bIdx *bolt.Bucket, collection, field string, ids map[string]bool) map[string]int {
	counts := make(map[string]int)
	if bIdx == nil || len(ids) == 0 {
		return counts
	}
	prefix := []byte("meta|" + collection + "|" + field + "|")
	c := bIdx.Cursor()
	for key, _ := c.Seek(prefix); key != nil && bytes.HasPrefix(key, prefix); key, _ = c.Next() {
		rest := string(key[len(prefix):])
		for i := range len(rest) {
			if rest[i] == '|' && ids[rest[i+1:]] {
				counts[rest[:i]]++
				break
			}
		}
	}
	return counts
}

// dropExpired removes from ids the documents whose time has passed and which
// the cleanup has not deleted yet, by the rule every read applies. Only the
// documents due in the expiry index are loaded; the document decides, because
// an entry can outlive the expiry it was written for.
func dropExpired(tx *bolt.Tx, collection string, ids map[string]bool, now int64) {
	bDocs := tx.Bucket([]byte("docs"))
	ttl.ForEachDue(tx, now, func(coll, docID string) {
		if coll != collection || !ids[docID] {
			return
		}
		doc, err := loadDoc(bDocs.Get(storage.DocKey(coll, docID)))
		if err == nil && doc.ExpiresAt > 0 && doc.ExpiresAt < now {
			delete(ids, docID)
		}
	})
}

// facetResultFrom turns key → value → count tallies into sorted, capped
// bucket lists.
func facetResultFrom(raw map[string]map[string]int, maxPerKey int) FacetResult {
	out := make(FacetResult, len(raw))
	for k, counts := range raw {
		out[k] = facetBucketsFrom(counts, "", maxPerKey)
	}
	return out
}

// facetBucketsFrom turns value → count tallies into a bucket list ordered by
// value when orderBy is "value", else by count, and cut to maxSize (0 = no
// cut).
func facetBucketsFrom(counts map[string]int, orderBy string, maxSize int) []FacetBucket {
	buckets := make([]FacetBucket, 0, len(counts))
	for v, c := range counts {
		buckets = append(buckets, FacetBucket{Value: v, Count: c})
	}
	if orderBy == "value" {
		slices.SortFunc(buckets, func(a, b FacetBucket) int { return strings.Compare(a.Value, b.Value) })
	} else {
		sortFacetBuckets(buckets)
	}
	if maxSize > 0 && len(buckets) > maxSize {
		buckets = buckets[:maxSize]
	}
	return buckets
}

// sortFacetBuckets orders buckets by count desc, then value asc. Values are
// distinct (map keys), so the order is total and the same on every call. It
// is O(n log n): a key can have as many values as there are documents
// (facetScope "all" over an id-like field).
func sortFacetBuckets(buckets []FacetBucket) {
	slices.SortFunc(buckets, func(a, b FacetBucket) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return strings.Compare(a.Value, b.Value)
	})
}

func facetLess(a, b FacetBucket) bool {
	if a.Count != b.Count {
		return a.Count > b.Count
	}
	return a.Value < b.Value
}
