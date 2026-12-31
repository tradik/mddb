package describe

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"mddb/internal/httpclient"
)

func testClient(t *testing.T, url string, timeout time.Duration) *Client {
	t.Helper()
	c, err := New(Config{APIURL: url, APIKey: "key", Model: "m", Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDescribe(t *testing.T) {
	answer, sent := `{"choices":[{"message":{"content":"Two bright areas."}}]}`, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + string(body)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	c := testClient(t, srv.URL+"/v1/", 0)
	if c.Model() != "m" || c.http.Timeout != DefaultTimeout {
		t.Errorf("%q %s", c.Model(), c.http.Timeout)
	}
	text, err := c.Describe(t.Context(), "rules", "question", []Image{{"one", []byte("AB")}, {"two", []byte("CD")}})
	if err != nil || text != "Two bright areas." {
		t.Fatalf("%q %v", text, err)
	}
	want := `POST /v1/chat/completions Bearer key {"model":"m","messages":[{"role":"system","content":"rules"},{"role":"user","content":[` +
		`{"type":"text","text":"question"},` +
		`{"type":"text","text":"one"},{"type":"image_url","image_url":{"url":"data:image/png;base64,QUI="}},` +
		`{"type":"text","text":"two"},{"type":"image_url","image_url":{"url":"data:image/png;base64,Q0Q="}}]}]}`
	if sent != want {
		t.Errorf("sent\n%s\nwant\n%s", sent, want)
	}
	for _, answer = range []string{"no JSON", "{}", `{"choices":[]}`, `{"choices":[{"message":{"content":null}}]}`, `{"choices":[{"message":{"content":" \n"}}]}`} {
		if _, err := c.Describe(t.Context(), "", "", nil); !errors.Is(err, ErrInvalidResponse) {
			t.Errorf("%s: %v", answer, err)
		}
	}
}

// Pictures go to the configured address and to no other one it names.
func TestDescribeFollowsNoRedirect(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	_, err := testClient(t, srv.URL, 0).Describe(t.Context(), "", "", []Image{{"", []byte("AB")}})
	var failed *httpclient.ServiceStatusError
	if !errors.As(err, &failed) || failed.Status != http.StatusTemporaryRedirect || elsewhere.Load() != 0 {
		t.Errorf("%v, %d requests elsewhere", err, elsewhere.Load())
	}
}

func TestDescribeTimesOut(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer srv.Close()
	defer close(done)
	if _, err := testClient(t, srv.URL, 20*time.Millisecond).Describe(t.Context(), "", "", nil); !TimedOut(err) {
		t.Errorf("%v", err)
	}
	if TimedOut(ErrInvalidResponse) || TimedOut(nil) {
		t.Error("no timeout was taken for one")
	}
}

func TestConfig(t *testing.T) {
	complete := map[string]string{"MDDB_DESCRIBE_API_URL": "http://127.0.0.1:9", "MDDB_DESCRIBE_API_KEY": "k", "MDDB_DESCRIBE_MODEL": "m"}
	set := func() {
		for name, value := range complete {
			t.Setenv(name, value)
		}
	}
	// The providers of other functions do not stand in.
	for _, name := range []string{"MDDB_RERANK_", "MDDB_EMBEDDING_"} {
		t.Setenv(name+"API_URL", "http://127.0.0.1:9")
		t.Setenv(name+"API_KEY", "other")
		t.Setenv(name+"MODEL", "other")
	}
	set()
	t.Setenv("MDDB_DESCRIBE_TIMEOUT_MS", "900000")
	c, err := New(ConfigFromEnv())
	if err != nil || c.config.Timeout != MaxTimeout {
		t.Fatalf("%+v %v", c, err)
	}
	for name := range complete {
		set()
		t.Setenv(name, "")
		if _, err := New(ConfigFromEnv()); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	if _, err := New(Config{APIURL: "ftp://x", APIKey: "k", Model: "m"}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("a URL that cannot be called: %v", err)
	}
}
