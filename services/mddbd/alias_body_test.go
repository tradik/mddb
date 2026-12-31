package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An alias in a request body, as each client labels it: the handlers decode a
// body as JSON whatever its Content-Type says, so alias resolution and the
// access gate have to read it the same way.

const (
	jsonType = "application/json"
	formType = "application/x-www-form-urlencoded" // what curl -d sends without -H
)

// aliasGateServer is accessServer (alice may use "docs" only) with a document
// in "docs", the alias "mine" on it and the alias "theirs" on a collection
// alice has no grant on. It returns alice's view of the routes.
func aliasGateServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	s := accessServer(t)
	s.Aliases = NewAliasManager(s.DB)
	if err := s.Aliases.LoadAll(); err != nil {
		t.Fatal(err)
	}
	addTestDoc(t, s, "docs", "a", "en", "release notes", nil)
	addTestDoc(t, s, "secret", "a", "en", "private notes", nil)
	for alias, target := range map[string]string{"mine": "docs", "theirs": "secret"} {
		if err := s.SetAlias(alias, target); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	s.registerRoutes(mux, true)
	return s, asUser(alice, s.withAliases(mux))
}

// postBody sends one POST labelled contentType ("" sends no header).
func postBody(h http.Handler, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAliasInBodyBehindTheGate(t *testing.T) {
	_, h := aliasGateServer(t)
	for _, tc := range []struct {
		name, contentType, body string
		want                    int
	}{
		{"JSON", jsonType, `{"collection":"mine"}`, http.StatusOK},
		{"JSON labelled as a form", formType, `{"collection":"mine"}`, http.StatusOK},
		{"JSON without a label", "", ` {"collection":"mine"}`, http.StatusOK},
		{"JSON labelled as text", "text/plain", `{"collection":"mine"}`, http.StatusOK},
		{"a form", formType, `collection=mine&limit=1`, http.StatusBadRequest},
		{"a form naming the collection itself", formType, `collection=docs`, http.StatusBadRequest},
		{"broken JSON", jsonType, `{"collection":"docs",}`, http.StatusBadRequest},
		{"an array", jsonType, `["docs"]`, http.StatusBadRequest},
		{"another collection's alias, labelled as a form", formType, `{"collection":"theirs"}`, http.StatusForbidden},
		{"another collection, labelled as a form", formType, `{"collection":"secret"}`, http.StatusForbidden},
		{"no collection", jsonType, `{"limit":1}`, http.StatusForbidden},
		{"no body", "", ``, http.StatusForbidden},
		{"JSON labelled as multipart", "multipart/form-data; boundary=x", `{"collection":"mine"}`, http.StatusOK},
		{"an alias and trailing data", jsonType, `{"collection":"mine"} x`, http.StatusBadRequest},
	} {
		rec := postBody(h, "/v1/search", tc.contentType, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
		if strings.Contains(rec.Body.String(), "private notes") {
			t.Errorf("%s: answered another collection's document", tc.name)
		}
	}
}

// With auth off nothing refuses the request, so an alias left unresolved would
// create a collection under the alias's name.
func TestAliasInFormLabelledWrite(t *testing.T) {
	s, _ := aliasGateServer(t)
	s.AuthManager = nil
	mux := http.NewServeMux()
	s.registerRoutes(mux, false)
	rec := postBody(s.withAliases(mux), "/v1/add", formType, `{"collection":"mine","key":"b","lang":"en","contentMd":"new"}`)
	if rec.Code != http.StatusOK || s.collectionExists("mine") {
		t.Fatalf("add: %d %s, collection named like the alias: %v", rec.Code, rec.Body.String(), s.collectionExists("mine"))
	}
	if rec = postBody(s.withAliases(mux), "/v1/get", formType, `{"collection":"docs","key":"b","lang":"en"}`); rec.Code != http.StatusOK {
		t.Fatalf("get from the target: %d %s", rec.Code, rec.Body.String())
	}
}

// The gate answers 400 to everyone; a missing permission it can already tell
// (a collection in the query, a route with fixed collections) stays 403.
func TestUndecodableBodyAnswers(t *testing.T) {
	s, h := aliasGateServer(t)
	if rec := postBody(h, "/v1/memory/recall", formType, `query=x`); rec.Code != http.StatusForbidden {
		t.Errorf("a route with fixed collections: %d", rec.Code)
	}
	if rec := postBody(h, "/v1/search?collection=secret", formType, `limit=1`); rec.Code != http.StatusForbidden {
		t.Errorf("a refused collection in the query: %d", rec.Code)
	}
	rec := postBody(h, "/v1/search", formType, `collection=docs`)
	if rec.Header().Get("Content-Type") != jsonType || rec.Body.String() != `{"error":"the request body must be a single JSON object"}` {
		t.Errorf("the gate's 400: %s %s", rec.Header().Get("Content-Type"), rec.Body.String())
	}
	mux := http.NewServeMux()
	s.registerRoutes(mux, true)
	if rec := postBody(asUser(root, mux), "/v1/search", formType, `collection=docs`); rec.Code != http.StatusBadRequest {
		t.Errorf("an administrator: %d", rec.Code)
	}
	anonymous := httptest.NewRecorder()
	mux.ServeHTTP(anonymous, httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader("x=1")))
	if anonymous.Code != http.StatusUnauthorized {
		t.Errorf("no credentials: %d", anonymous.Code)
	}
}

// A body over the size cap stays a 413 after alias resolution read it.
func TestAliasBodyOverTheCap(t *testing.T) {
	_, h := aliasGateServer(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(`{"collection":"mine","pad":"`+strings.Repeat("x", 64)+`"}`))
	req.ContentLength = -1 // chunked: the size shows only while reading
	rec := httptest.NewRecorder()
	withMaxBody(16, nil, h).ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("%d %s, want 413", rec.Code, rec.Body.String())
	}
}

// What the handler behind withAliases reads: a file or a document of another
// API is never rewritten, and a body that is no object arrives whole.
func TestAliasLeavesOtherBodiesAlone(t *testing.T) {
	s, _ := aliasGateServer(t)
	echo := s.withAliases(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		_, _ = w.Write(b)
	}))
	const named = `{"collection":"mine"}`
	for _, tc := range []struct{ path, body, want string }{
		{"/v1/search", named, `{"collection":"docs"}`},
		{"/v1/search", strings.Repeat(" ", 5000) + named, `{"collection":"docs"}`},
		{"/v1/aliases/x", named, named},
		{"/v1/extract/process", named, named},
		{"/es/docs/_doc/1", named, named},
		{"/qdrant/collections/docs/points/query", named, named},
		{"/v1/import-wiki", "<x>" + strings.Repeat("y", 9000), "<x>" + strings.Repeat("y", 9000)},
	} {
		if got := postBody(echo, tc.path, jsonType, tc.body).Body.String(); got != tc.want {
			t.Errorf("%s: handler read %.60q, want %.60q", tc.path, got, tc.want)
		}
	}
}
