package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mddb/internal/automationlog"
	"mddb/internal/embedding"
	"mddb/internal/metrics"
)

// failingProvider is an embedding provider that is down.
type failingProvider struct{ colourProvider }

func (*failingProvider) Embed(context.Context, string, embedding.Role) ([]float32, error) {
	return nil, errors.New("the provider is down")
}

// A trigger's search, by type: what it finds about one written document and
// what a run over the collection finds.
func TestTriggerSearches(t *testing.T) {
	s, _ := embedServer(t, false)
	s.VectorSearchers = newVectorSearchers(s.VectorIndex, s.QuantizedVecIndex, 10)
	s.VectorIndex.SetReady()
	am := NewAutomationManager(s.DB)
	am.SetServer(s)
	doc := addTestDoc(t, s, "c", "apple", "en", "a red apple", nil)
	waitForEmbedding(t, s, "c", doc.ID)
	far := addTestDoc(t, s, "c", "sky", "en", "a blue sky", nil)
	waitForEmbedding(t, s, "c", far.ID)

	for name, tc := range map[string]struct {
		kind      string
		threshold float64
		params    map[string]any
		matches   bool
	}{
		"words":              {"fts", 0, nil, true},
		"words, too weak":    {"fts", 1e6, nil, false},
		"both":               {"hybrid", 1, map[string]any{"alpha": 0.4, "algorithm": "bm25", "vectorAlgorithm": "flat"}, true},
		"both, too weak":     {"hybrid", 1000, nil, false},
		"both, ranks merged": {"hybrid", 0, map[string]any{"strategy": "rrf"}, true},
	} {
		trigger := &AutomationRule{ID: "t", Collection: "c", Query: "red", SearchType: tc.kind, Threshold: tc.threshold, SearchParams: tc.params}
		eval := map[string]func() (float64, bool){
			"fts":    func() (float64, bool) { return am.evalFTS(trigger, &doc) },
			"hybrid": func() (float64, bool) { return am.evalHybrid(trigger, &doc) },
		}[tc.kind]
		if score, matched := eval(); matched != tc.matches || score <= 0 {
			t.Errorf("%s: %v %v", name, score, matched)
		}
		found, err := am.RunTrigger(trigger)
		if err != nil || (len(found) > 0) != tc.matches || tc.matches && (found[0].DocID != doc.ID || found[0].Score <= 0 || found[0].Collection != "c") {
			t.Errorf("%s, run: %+v %v", name, found, err)
		}
	}
	// By meaning, a run finds the passages.
	found, err := am.RunTrigger(&AutomationRule{Collection: "c", Query: "red", SearchType: "vector", Threshold: 90})
	if err != nil || len(found) != 1 || !strings.HasPrefix(found[0].DocID, doc.ID) || found[0].Score < 90 {
		t.Errorf("meaning: %+v %v", found, err)
	}
	// Another document than the ones found.
	unknown := far
	unknown.ID = "c|unknown|en"
	for _, eval := range []func(*AutomationRule) (float64, bool){
		func(r *AutomationRule) (float64, bool) { return am.evalFTS(r, &unknown) },
		func(r *AutomationRule) (float64, bool) { return am.evalVector(r, &unknown) },
		func(r *AutomationRule) (float64, bool) { return am.evalHybrid(r, &unknown) },
	} {
		if score, matched := eval(&AutomationRule{Collection: "c", Query: "red"}); matched || score != 0 {
			t.Errorf("a document that was not found: %v", score)
		}
	}
}

// A search that cannot run matches nothing, and a run says why.
func TestTriggerSearchesFail(t *testing.T) {
	s, _ := embedServer(t, false)
	s.VectorSearchers = newVectorSearchers(s.VectorIndex, s.QuantizedVecIndex, 10)
	s.VectorIndex.SetReady()
	am := NewAutomationManager(s.DB)
	doc := addTestDoc(t, s, "c", "apple", "en", "a red apple", nil)
	waitForEmbedding(t, s, "c", doc.ID)
	rule := func(kind string) *AutomationRule {
		return &AutomationRule{ID: "t", Collection: "c", Query: "red", SearchType: kind}
	}
	if found, err := am.RunTrigger(rule("fts")); found != nil || err != nil {
		t.Errorf("without a server: %v %v", found, err)
	}
	am.evaluateSingleTrigger(rule("fts"), &doc)
	am.SetServer(s)

	s.Embedding = &failingProvider{}
	if _, matched := am.evalVector(rule("vector"), &doc); matched {
		t.Error("matched without a query vector")
	}
	if _, err := am.RunTrigger(rule("vector")); err == nil {
		t.Error("a run without a query vector succeeded")
	}
	if score, matched := am.evalHybrid(rule("hybrid"), &doc); !matched || score <= 0 {
		t.Errorf("the words alone: %v %v", score, matched)
	}
	other := rule("vector")
	other.Collection = "none"
	delete(s.VectorSearchers, "flat")
	if _, matched := am.evalVector(other, &doc); matched {
		t.Error("matched without an index")
	}
	if found, err := am.RunTrigger(other); found != nil || err != nil {
		t.Errorf("without an index: %v %v", found, err)
	}
	s.Embedding = nil
	if _, matched := am.evalVector(other, &doc); matched {
		t.Error("matched without a provider")
	}
	if found, err := am.RunTrigger(other); found != nil || err != nil {
		t.Errorf("without a provider: %v %v", found, err)
	}

	closeStorage(t, s, "c")
	if _, matched := am.evalFTS(rule("fts"), &doc); matched {
		t.Error("matched in a closed store")
	}
	if _, err := am.RunTrigger(rule("fts")); err == nil {
		t.Error("a run in a closed store succeeded")
	}
	am.evalHybrid(rule("hybrid"), &doc)
	am.RunTriggerAndFire(rule("fts")) // no webhook: nothing to do
	s.FTSIndex = nil
	if _, matched := am.evalFTS(rule("fts"), &doc); matched {
		t.Error("matched without an index of words")
	}
	if found, err := am.RunTrigger(rule("fts")); found != nil || err != nil {
		t.Errorf("without an index of words: %v %v", found, err)
	}
}

// What decides whether a written document fires a trigger: its search, its
// sentiment, or how the two are joined; a run fires once for each match.
func TestTriggerConditions(t *testing.T) {
	s, _ := embedServer(t, false)
	s.VectorSearchers = newVectorSearchers(s.VectorIndex, s.QuantizedVecIndex, 10)
	s.VectorIndex.SetReady()
	am := NewAutomationManager(s.DB)
	am.SetServer(s)
	doc := addTestDoc(t, s, "c", "apple", "en", "a red apple, a wonderful and happy one", nil)
	waitForEmbedding(t, s, "c", doc.ID)
	hook := newCaptureWebhook(t)
	s.Metrics = metrics.NewMetrics(true, nil)
	am.logStore = automationlog.NewStore(s.DB, time.Hour)
	if err := am.logStore.EnsureBucket(); err != nil {
		t.Fatal(err)
	}
	am.rules = append(am.rules, AutomationRule{ID: "h", Type: "webhook", Enabled: true, URL: hook.server.URL})
	want := 0
	for name, tc := range map[string]struct {
		rule  AutomationRule
		fires bool
	}{
		"meaning, no hit":  {AutomationRule{Query: "blue", SearchType: "vector", Threshold: 90}, false},
		"the sentiment":    {AutomationRule{SentimentEnabled: true, SentimentMin: -1, SentimentMax: 1}, true},
		"both searches":    {AutomationRule{Query: "red", SearchType: "hybrid"}, true},
		"and, both hold":   {AutomationRule{Query: "red", SearchType: "fts", SentimentEnabled: true, SentimentMin: -1, SentimentMax: 1}, true},
		"and, one holds":   {AutomationRule{Query: "nothing", SearchType: "fts", SentimentEnabled: true, SentimentMin: -1, SentimentMax: 1}, false},
		"or, one holds":    {AutomationRule{Query: "nothing", SearchType: "fts", SentimentEnabled: true, SentimentMin: -1, SentimentMax: 1, ConditionLogic: "or"}, true},
		"or, neither does": {AutomationRule{Query: "nothing", SearchType: "fts", SentimentEnabled: true, SentimentMin: 5, SentimentMax: 6, ConditionLogic: "or"}, false},
	} {
		tc.rule.ID, tc.rule.Collection, tc.rule.WebhookID = "t", "c", "h"
		am.evaluateSingleTrigger(&tc.rule, &doc)
		if tc.fires {
			want++
		}
		if got := len(hook.waitForRequests(t, want)); got != want {
			t.Errorf("%s: %d requests, want %d", name, got, want)
			want = got
		}
	}
	am.RunTriggerAndFire(&AutomationRule{ID: "t", Collection: "c", Query: "red", SearchType: "fts", WebhookID: "h"})
	if got := len(hook.waitForRequests(t, want+1)); got != want+1 {
		t.Errorf("a run: %d requests, want %d", got, want+1)
	}
	am.RunTriggerAndFire(&AutomationRule{ID: "t", Collection: "c", SearchType: "telepathy", WebhookID: "h"})
	am.evaluateSingleTrigger(&AutomationRule{ID: "lost", Collection: "c", WebhookID: "gone"}, &doc)
	waitFor(t, "the log", func() bool {
		entries, err := am.logStore.Count("", "")
		return err == nil && entries == want+2
	})
}

// A trigger's request that breaks or is refused is sent again; one that cannot
// be made is not.
func TestTriggerWebhookRetries(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		case 2:
			panic(http.ErrAbortHandler) // the connection breaks
		}
	}))
	t.Cleanup(server.Close)
	trigger := &AutomationRule{ID: "t"}
	fireAutomationWebhook(&AutomationRule{URL: server.URL}, trigger, nil, "c", 1, 0, nil)
	if n := calls.Load(); n != 3 {
		t.Errorf("%d attempts", n)
	}
	for name, hook := range map[string]*AutomationRule{"method": {URL: server.URL, Method: "NOT A METHOD"}, "address": {URL: "ftp://example.invalid"}} {
		fireAutomationWebhook(hook, trigger, nil, "c", 1, 0, nil)
		fireCronWebhook(hook, "c", "cron", nil)
		if n := calls.Load(); n != 3 {
			t.Errorf("%s: %d attempts", name, n)
		}
	}
	fireAutomationWebhook(&AutomationRule{URL: server.URL}, trigger, nil, "c", math.NaN(), 0, nil)
	if n := calls.Load(); n != 3 {
		t.Errorf("a score that is no number: %d attempts", n)
	}
}
