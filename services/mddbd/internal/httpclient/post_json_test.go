package httpclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostServiceJSON(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/short" {
			w.Header().Set("Content-Length", "100")
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, r.Method+" "+r.Header.Get("Content-Type")+" "+r.Header.Get("Authorization")+" "+string(body)+strings.Repeat("x", 600)) // #nosec G705 -- a test server that echoes
	}))
	defer srv.Close()
	post := func(path, key string, body any, maxBytes int64) (string, error) {
		answer, err := PostServiceJSON(t.Context(), srv.Client(), srv.URL+path, key, body, maxBytes)
		return string(answer), err
	}
	if got, err := post("/", "k", map[string]int{"a": 1}, 1<<20); err != nil || !strings.HasPrefix(got, `POST application/json Bearer k {"a":1}xxx`) {
		t.Errorf("%q %v", got, err)
	}
	if got, err := post("/", "", 1, 24); err != nil || got != "POST application/json  1" {
		t.Errorf("without a key, cut: %q %v", got, err)
	}

	status = http.StatusTeapot
	_, err := post("/", "", "SENT", 1<<20)
	var failed *ServiceStatusError
	if !errors.As(err, &failed) || failed.Status != http.StatusTeapot || len(failed.Said) != maxErrorBytes || !strings.Contains(failed.Said, "SENT") {
		t.Fatalf("%v", err)
	}
	if text := err.Error(); !strings.Contains(text, "418") || strings.Contains(text, "SENT") {
		t.Errorf("the text of the error: %s", text)
	}

	for name, call := range map[string]func() (string, error){
		"a short body":                 func() (string, error) { return post("/short", "", 1, 10) },
		"a body that cannot be JSON":   func() (string, error) { return post("/", "", make(chan int), 10) },
		"an address with a line break": func() (string, error) { return post("\n", "", 1, 10) },
	} {
		if _, err := call(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	srv.Close()
	if _, err := post("/", "", 1, 10); err == nil {
		t.Error("nobody answers there: no error")
	}
}
