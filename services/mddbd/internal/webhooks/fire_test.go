package webhooks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mddb/internal/storage"
)

// ---------------------------------------------------------------------------
// Test: fireWebhook retry behavior
// ---------------------------------------------------------------------------

func TestFireWebhook_RetryOnFailure(t *testing.T) {
	// The real schedule is 0/1s/5s/15s, so this test slept for six seconds to
	// observe three attempts. What it is asserting is that failures are
	// retried, not how long the gaps are — and six seconds of that, on every
	// run, is most of this package's test time.
	restore := retryBackoffs
	retryBackoffs = []time.Duration{0, time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond}
	defer func() { retryBackoffs = restore }()

	attempts := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	hook := Webhook{
		ID:     "retry-test",
		URL:    ts.URL,
		Events: []string{"doc.added"},
	}
	payload := WebhookPayload{
		Event:      "doc.added",
		Collection: "blog",
		Key:        "test",
		Lang:       "en",
	}

	// fireWebhook is synchronous - call it directly
	fireWebhook(hook, payload)

	if attempts < 3 {
		t.Errorf("expected at least 3 attempts (retries), got %d", attempts)
	}
}

// ---------------------------------------------------------------------------
// Test: hookMatches edge cases
// ---------------------------------------------------------------------------

func TestHookMatches_MultipleEvents(t *testing.T) {
	hook := Webhook{
		Events:     []string{"doc.added", "doc.updated", "doc.deleted"},
		Collection: "",
	}

	for _, event := range []string{"doc.added", "doc.updated", "doc.deleted"} {
		if !hookMatches(hook, event, "any") {
			t.Errorf("expected match for event %s", event)
		}
	}
}

func TestHookMatches_CollectionAndEventMismatch(t *testing.T) {
	hook := Webhook{
		Events:     []string{"doc.added"},
		Collection: "blog",
	}

	// Wrong event, right collection
	if hookMatches(hook, "doc.deleted", "blog") {
		t.Error("expected no match for wrong event")
	}

	// Right event, wrong collection
	if hookMatches(hook, "doc.added", "pages") {
		t.Error("expected no match for wrong collection")
	}
}

// ---------------------------------------------------------------------------
// Test: webhooks registered over MCP get their own version of a document
// ---------------------------------------------------------------------------

func TestFireDocumentByOrigin(t *testing.T) {
	wm, cleanup := newTestWebhookManager(t)
	defer cleanup()
	got := make(chan string, 2)
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- r.URL.Path + " " + string(body)
	}))
	defer ts.Close()
	client, err := wm.RegisterFrom(OriginMCP, ts.URL+"/client", []string{"doc.added"}, "")
	if err != nil || client.Origin != OriginMCP {
		t.Fatalf("%+v %v", client, err)
	}
	operator, err := wm.Register(ts.URL+"/operator", []string{"doc.added"}, "")
	if err != nil || operator.Origin != "" {
		t.Fatalf("%+v %v", operator, err)
	}

	doc := storage.Doc{Key: "k", Lang: "en", ContentMD: "all"}
	shown := storage.Doc{Key: "k", Lang: "en", ContentMD: "some"}
	wm.FireDocument("doc.added", "blog", &doc, &shown)
	for range 2 {
		select {
		case sent := <-got:
			want := `"contentMd":"all"`
			if strings.HasPrefix(sent, "/client ") {
				want = `"contentMd":"some"`
			}
			if !strings.Contains(sent, want) || !strings.Contains(sent, `"key":"k"`) {
				t.Errorf("%s, want %s", sent, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a webhook was not called")
		}
	}
	// The origin survives a restart.
	if err := wm.LoadAll(); err != nil {
		t.Fatal(err)
	}
	for _, hook := range wm.List() {
		if want := map[bool]string{true: OriginMCP}[strings.HasSuffix(hook.URL, "/client")]; hook.Origin != want {
			t.Errorf("%s: origin %q", hook.URL, hook.Origin)
		}
	}
}
