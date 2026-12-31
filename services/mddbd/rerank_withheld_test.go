package main

import (
	"slices"
	"strings"
	"testing"
)

// S-11: a document that may not be embedded is not sent to the reranking
// model either. It keeps its place among the results, on every search.
func TestRerank_WithheldDocumentsAreNotSent(t *testing.T) {
	const secret = "case-secret"
	s, f := rerankServer(t)
	// Embedded while it was allowed, so vector search finds it too.
	s.Dicom.Embed = true
	doc := addTestDoc(t, s, "rr", "scan", "en",
		"# Pump\n\nPump seal golden golden golden "+secret+": the pump seal and the pump.", map[string][]string{metaKind: {dicomKindFinding}})
	waitForEmbedding(t, s, "rr", doc.ID)
	for _, c := range rerankCases(s) {
		s.Dicom.Embed = false
		request := func() map[string]any {
			req := c.req()
			for _, limit := range []string{"topK", "limit"} {
				if req[limit] != nil {
					req[limit] = 5
				}
			}
			return req
		}
		before := rrKeys(restSearch(t, c.h, request()))
		place := slices.Index(before, "scan")
		if place < 0 || slices.Index(before, "gamma") < 0 {
			t.Fatalf("%s: the fixture must find both: %v", c.name, before)
		}
		req := request()
		req["rerank"] = rrEnabled("explain", true)
		answer := restSearch(t, c.h, req)
		after := rrKeys(answer)
		if sent := f.received(); len(sent) != len(before)-1 || strings.Contains(strings.Join(sent, "\n"), secret) {
			t.Errorf("%s: the model received %q", c.name, sent)
		}
		rest := slices.DeleteFunc(slices.Clone(after), func(k string) bool { return k == "scan" })
		if len(after) != len(before) || after[place] != "scan" || rest[0] != "gamma" {
			t.Errorf("%s: %v became %v", c.name, before, after)
		}
		report := answer["rerank"].(map[string]any)
		best := report["moves"].([]any)[0].(map[string]any)
		if report["candidates"] != float64(len(before)-1) || best["after"] != float64(slices.Index(after, "gamma")+1) ||
			best["before"] != float64(slices.Index(before, "gamma")+1) {
			t.Errorf("%s: report %v for %v", c.name, report, after)
		}

		s.Dicom.Embed = true
		restSearch(t, c.h, req)
		if !strings.Contains(strings.Join(f.received(), "\n"), secret) {
			t.Errorf("%s: allowed by the operator, but not sent", c.name)
		}
	}
	// Nothing may be sent: no call, the search's own order.
	s.Dicom.Embed = false
	calls := f.calls.Load()
	m := restSearch(t, s.handleFTS, map[string]any{"collection": "rr", "query": secret, "limit": 3, "rerank": rrEnabled()})
	if keys := rrKeys(m); f.calls.Load() != calls || !slices.Equal(keys, []string{"scan"}) || m["rerank"] != nil {
		t.Errorf("only withheld hits: %d calls, %v", f.calls.Load()-calls, m)
	}
}
