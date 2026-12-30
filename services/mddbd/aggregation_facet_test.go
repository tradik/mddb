package main

import (
	"reflect"
	"testing"

	"mddb/internal/storage"
)

// longPast is an expiry every clock has passed (2001-09-09).
const longPast = int64(1_000_000_000)

// expireUnswept gives a stored document an expiry in the past, in the
// document and in the expiry index, as it is between its deadline and the
// cleanup that removes it.
func expireUnswept(t *testing.T, s *Server, collection string, doc storage.Doc) {
	t.Helper()
	doc.ExpiresAt = longPast
	covGPutDoc(t, s, collection, &doc)
	if err := s.TTLManager.Set(collection, doc.ID, longPast); err != nil {
		t.Fatal(err)
	}
}

func aggregateFor(t *testing.T, s *Server, req AggregateRequest) *AggregateResponse {
	t.Helper()
	resp, err := s.aggregate(&req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func wantBuckets(t *testing.T, got, want []FacetBucket) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("buckets = %+v, want %+v", got, want)
	}
}

// A metadata value may contain '|', the index-key separator; it is reported
// whole, filtered or not, and also in a collection whose name has capitals
// (a document ID holds the name in lower case) or appears in the value.
func TestAggregateFacetKeepsASeparatorInTheValue(t *testing.T) {
	s := covGServer(t)
	for _, coll := range []string{"ports", "Ports"} {
		value := "net|" + coll + "|www"
		addTestDoc(t, s, coll, "a", "en", "x", map[string][]string{"origin": {"net|www", value}, "arch": {"amd64"}})
		addTestDoc(t, s, coll, "b", "en", "x", map[string][]string{"origin": {"net|www", "net"}})

		facets := []FacetRequest{{Field: "origin"}}
		wantBuckets(t, aggregateFor(t, s, AggregateRequest{Collection: coll, Facets: facets}).Facets["origin"],
			[]FacetBucket{{"net|www", 2}, {"net", 1}, {value, 1}})
		wantBuckets(t, aggregateFor(t, s, AggregateRequest{Collection: coll, Facets: facets,
			FilterMeta: map[string][]string{"arch": {"amd64"}}}).Facets["origin"],
			[]FacetBucket{{value, 1}, {"net|www", 1}})
	}
}

// An expired document the cleanup has not removed yet is not counted
// anywhere: not in the total, a facet or a histogram, with or without a
// filter.
func TestAggregateLeavesOutExpiredDocuments(t *testing.T) {
	s := covGServer(t)
	meta := map[string][]string{"tag": {"go"}}
	addTestDoc(t, s, "blog", "live", "en", "x", meta)
	expireUnswept(t, s, "blog", addTestDoc(t, s, "blog", "gone", "en", "x", meta))
	// Another collection's expired document, and an expiry entry whose
	// document has none any more, take nothing away.
	expireUnswept(t, s, "wiki", addTestDoc(t, s, "wiki", "live", "en", "x", meta))
	kept := addTestDoc(t, s, "blog", "kept", "en", "x", meta)
	if err := s.TTLManager.Set("blog", kept.ID, longPast); err != nil {
		t.Fatal(err)
	}

	for name, filter := range map[string]map[string][]string{"all": nil, "filtered": meta} {
		resp := aggregateFor(t, s, AggregateRequest{Collection: "blog", FilterMeta: filter,
			Facets: []FacetRequest{{Field: "tag"}}, Histograms: []HistogramRequest{{Field: "addedAt", Interval: "year"}}})
		if resp.TotalDocs != 2 {
			t.Errorf("%s: totalDocs = %d, want 2", name, resp.TotalDocs)
		}
		wantBuckets(t, resp.Facets["tag"], []FacetBucket{{"go", 2}})
		inHistogram := 0
		for _, b := range resp.Histograms["addedAt"] {
			inHistogram += b.Count
		}
		if inHistogram != 2 {
			t.Errorf("%s: histogram counts %d documents, want 2", name, inHistogram)
		}
	}
}

// Buckets with equal counts come in value order, so the cut to maxFacetSize
// keeps the same ones on every call.
func TestAggregateFacetTiesAreOrderedByValue(t *testing.T) {
	s := covGServer(t)
	for _, v := range []string{"f", "b", "e", "a", "d", "c"} {
		addTestDoc(t, s, "blog", v, "en", "x", map[string][]string{"tag": {v, "z"}})
	}
	for range 20 { // map order differs from call to call
		wantBuckets(t, aggregateFor(t, s, AggregateRequest{Collection: "blog", MaxFacetSize: 3,
			Facets: []FacetRequest{{Field: "tag"}}}).Facets["tag"], []FacetBucket{{"z", 6}, {"a", 1}, {"b", 1}})
	}
	wantBuckets(t, aggregateFor(t, s, AggregateRequest{Collection: "blog", MaxFacetSize: 2,
		Facets: []FacetRequest{{Field: "tag", OrderBy: "value"}}}).Facets["tag"], []FacetBucket{{"a", 1}, {"b", 1}})
}

// facetScope "all" counts matches before their documents are read, so it has
// to leave out the expired ones itself, as the results do.
func TestFTSFacetScopeAllLeavesOutExpiredDocuments(t *testing.T) {
	s := covGServer(t)
	meta := map[string][]string{"tag": {"go"}}
	addTestDoc(t, s, "blog", "live", "en", "zebra", meta)
	expireUnswept(t, s, "blog", addTestDoc(t, s, "blog", "gone", "en", "zebra", meta))

	var resp FTSSearchResponse
	covGDecode(t, doRequest(t, s.handleFTS, map[string]any{"collection": "blog", "query": "zebra",
		"facetBy": []string{"tag"}, "facetScope": "all"}), &resp)
	if len(resp.Results) != 1 || resp.Matched != 1 {
		t.Errorf("results = %d, matched = %d, want 1 and 1", len(resp.Results), resp.Matched)
	}
	wantBuckets(t, resp.Facets["tag"], []FacetBucket{{"go", 1}})
}
