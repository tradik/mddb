package fts

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	bolterrors "go.etcd.io/bbolt/errors"
)

// covPMINeighbours are twelve terms, each one edit from "zq" and each
// co-occurring with "hub" in two documents: enough for a positive PMI, more
// than the expansions kept per term, and all tied in weight.
func covPMINeighbours() []string {
	out := make([]string, 0, 12)
	for _, suffix := range "abcdefghijkl" {
		out = append(out, "zq"+string(suffix))
	}
	return out
}

func covPMIIndex(t *testing.T) *FTSIndex {
	t.Helper()
	idx := covLIndex(t)
	idx.SetPMIData(NewPMIData())
	for _, n := range covPMINeighbours() {
		for copyNo := 0; copyNo < 2; copyNo++ {
			if err := idx.Index("c", fmt.Sprintf("%s-%d", n, copyNo), "hub "+n); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A term list that repeats a term (it co-occurs with itself) and an
	// empty one: neither is a neighbour.
	covLPut(t, idx, bucketFTSRev, ftsRevKey("c", "twice"), []byte("hub,hub"))
	covLPut(t, idx, bucketFTSRev, ftsRevKey("c", "void"), nil)
	if err := idx.TrainPMI("c"); err != nil {
		t.Fatal(err)
	}
	return idx
}

func covPMITerms(exps []pmiExpansion) []string {
	out := make([]string, len(exps))
	for i, e := range exps {
		out[i] = e.Term
	}
	return out
}

func TestCovPMIKeepsTheSameNeighboursOnEveryTraining(t *testing.T) {
	idx := covPMIIndex(t)
	want := covPMINeighbours()[:pmiTopK]
	for run := 0; run < 10; run++ {
		if err := idx.TrainPMI("c"); err != nil {
			t.Fatal(err)
		}
		if got := covPMITerms(idx.pmiExpand("c", "hub", 100)); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d kept %v, want %v", run, got, want)
		}
	}
	if got := covPMITerms(idx.pmiExpand("c", "hub", pmiExpansionK)); !reflect.DeepEqual(got, want[:pmiExpansionK]) {
		t.Fatalf("top %d = %v, want %v", pmiExpansionK, got, want[:pmiExpansionK])
	}
}

func TestCovPMIExpansionSkipsTermsTheQueryAlreadyHas(t *testing.T) {
	idx := covPMIIndex(t)
	query := "hub " + strings.Join(covPMINeighbours(), " ")
	for name, search := range map[string]func() ([]FTSResult, error){
		"plain": func() ([]FTSResult, error) { return idx.SearchPMISparse("c", query, 0) },
		"fuzzy": func() ([]FTSResult, error) { return idx.SearchPMISparseFuzzy("c", query, 0, 1) },
	} {
		results, err := search()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(results) != 24 {
			t.Fatalf("%s: found %d documents, want 24", name, len(results))
		}
		for _, r := range results {
			for _, term := range r.MatchedTerms {
				if strings.HasPrefix(term, fuzzyLabelSeparator) {
					t.Fatalf("%s: %s matched %q, an expansion of a term the query names", name, r.DocID, term)
				}
			}
		}
	}
}

func TestCovPMIFuzzyExpansion(t *testing.T) {
	idx := covPMIIndex(t)
	// "hub" alone: every neighbour is an expansion.
	results, err := idx.SearchPMISparseFuzzy("c", "hub", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !reflect.DeepEqual(results[0].MatchedTerms, []string{"hub", "~zqa"}) {
		t.Fatalf("results %+v, want one document matched by hub and ~zqa", results)
	}
	// "zq" is one edit from every neighbour: they are fuzzy matches, and
	// are not counted again as expansions of "hub".
	results, err = idx.SearchPMISparseFuzzy("c", "hub zq", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if want := []string{"hub", "zq~" + strings.SplitN(r.DocID, "-", 2)[0]}; !reflect.DeepEqual(r.MatchedTerms, want) {
			t.Fatalf("%s matched %v, want %v", r.DocID, r.MatchedTerms, want)
		}
	}
}

func TestCovPMISearchesIgnoreBareTermKeys(t *testing.T) {
	idx := covPMIIndex(t)
	before, err := idx.SearchPMISparse("c", "hub", 0)
	if err != nil {
		t.Fatal(err)
	}
	beforeFuzzy, err := idx.SearchPMISparseFuzzy("c", "hub", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	covLPut(t, idx, bucketFTS, ftsKey("c", "hub", ""), covLU32(4))
	after, err := idx.SearchPMISparse("c", "hub", 0)
	if err != nil {
		t.Fatal(err)
	}
	afterFuzzy, err := idx.SearchPMISparseFuzzy("c", "hub", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) || len(afterFuzzy) != len(beforeFuzzy) {
		t.Fatalf("a key without a document id added a result: %d/%d, before %d/%d",
			len(after), len(afterFuzzy), len(before), len(beforeFuzzy))
	}
}

func TestCovPMIMissingBuckets(t *testing.T) {
	for name, idx := range map[string]*FTSIndex{
		"no buckets":    covLBareIndex(t),
		"no rev bucket": covLBareIndex(t, bucketFTS),
	} {
		idx.SetPMIData(NewPMIData())
		if res, err := idx.SearchPMISparse("c", "hub", 10); err != nil || len(res) != 0 {
			t.Errorf("%s: SearchPMISparse want nothing, got %v, %v", name, res, err)
		}
		if res, err := idx.SearchPMISparseFuzzy("c", "hub", 10, 1); err != nil || len(res) != 0 {
			t.Errorf("%s: SearchPMISparseFuzzy want nothing, got %v, %v", name, res, err)
		}
	}
}

// Without collection statistics the average length falls back to one, and a
// query no indexed term is near finds nothing.
func TestCovPMIFuzzyWithoutStatisticsOrMatches(t *testing.T) {
	idx := covLBareIndex(t, bucketFTS, bucketFTSRev)
	covLPut(t, idx, bucketFTS, ftsKey("c", "hub", "d1"), covLU32(1))
	results, err := idx.SearchPMISparseFuzzy("c", "hub", 10, 1)
	if err != nil || len(results) != 1 {
		t.Fatalf("want d1, got %v, %v", results, err)
	}
	if res, err := idx.SearchPMISparseFuzzy("c", "unrelated", 10, 1); err != nil || len(res) != 0 {
		t.Fatalf("want nothing, got %v, %v", res, err)
	}
}

func TestCovPMIReportsReadErrors(t *testing.T) {
	untrained := covLClosedIndex(t)
	untrained.SetPMIData(NewPMIData())
	if err := untrained.TrainPMI("c"); !errors.Is(err, bolterrors.ErrDatabaseNotOpen) {
		t.Errorf("TrainPMI: want ErrDatabaseNotOpen, got %v", err)
	}
	trained := covPMIIndex(t)
	if err := trained.db.Close(); err != nil {
		t.Fatal(err)
	}
	for name, idx := range map[string]*FTSIndex{"untrained": untrained, "trained": trained} {
		if _, err := idx.SearchPMISparse("c", "hub", 10); !errors.Is(err, bolterrors.ErrDatabaseNotOpen) {
			t.Errorf("%s SearchPMISparse: want ErrDatabaseNotOpen, got %v", name, err)
		}
		if _, err := idx.SearchPMISparseFuzzy("c", "hub", 10, 1); !errors.Is(err, bolterrors.ErrDatabaseNotOpen) {
			t.Errorf("%s SearchPMISparseFuzzy: want ErrDatabaseNotOpen, got %v", name, err)
		}
	}
}

func TestCovExpressionParserEdges(t *testing.T) {
	// A dash followed by a space is not a NOT.
	if _, err := ParseQueryExpression("alpha - beta"); err != nil {
		t.Errorf("a lone dash: %v", err)
	}
	if _, err := ParseQueryExpression("alpha OR ("); err == nil {
		t.Error("an unclosed group after OR must be an error")
	}
	if _, err := ParseQueryExpression("alpha AND"); err == nil {
		t.Error("a trailing AND must be an error")
	}
}

// The left side of these reads nothing (it has no term), so the closed
// database is first met on the right side.
func TestCovExpressionReportsErrorsFromTheRightSide(t *testing.T) {
	idx := covLClosedIndex(t)
	empty, term := &TermExpr{Term: ""}, &TermExpr{Term: "kitten"}
	for name, expr := range map[string]QueryExpr{
		"and": &AndExpr{Left: empty, Right: term},
		"or":  &OrExpr{Left: empty, Right: term},
		"not": &NotExpr{Inner: term},
	} {
		if _, err := idx.EvaluateExpression("c", expr, 0); !errors.Is(err, bolterrors.ErrDatabaseNotOpen) {
			t.Errorf("%s: want ErrDatabaseNotOpen, got %v", name, err)
		}
	}
}
