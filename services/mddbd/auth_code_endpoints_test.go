package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/metrics"
)

// #468: the answers docs/AUTHENTICATION.md gives a least-privilege client of
// the code endpoints, pinned through the server's real middleware chain — the
// auth middleware, the access gate and the handler — with a real API key.
//
// The fixture: "reader" holds read on "repo" and nothing else, and has an
// instance API key; "writer" holds write on "repo" but not read.

// codeEndpointResult is one answer: status, Content-Type and body.
type codeEndpointResult struct {
	code        int
	contentType string
	body        string
}

// codeEndpointServer is accessServer plus the two users above; it returns the
// whole HTTP stack and reader's and writer's API keys.
func codeEndpointServer(t *testing.T) (http.Handler, string, string) {
	t.Helper()
	s := accessServer(t)
	am := s.AuthManager
	keys := map[string]string{}
	for _, u := range []struct {
		name        string
		read, write bool
	}{{"reader", true, false}, {"writer", false, true}} {
		if _, err := am.CreateUser(u.name, "password-123"); err != nil {
			t.Fatal(err)
		}
		if err := am.SetPermission(&Permission{Username: u.name, Collection: "repo", Read: u.read, Write: u.write}); err != nil {
			t.Fatal(err)
		}
		key, err := am.CreateAPIKey(u.name, "code client", 0)
		if err != nil {
			t.Fatal(err)
		}
		keys[u.name] = key
	}
	s.Metrics = metrics.NewMetrics(false, &serverMetricsStats{s: s})
	s.Ready = true
	mux := http.NewServeMux()
	s.registerRoutes(mux, true)
	h, _, _ := s.wrapHTTPHandler(mux, true, "external")
	return h, keys["reader"], keys["writer"]
}

// codeEndpointCall sends one request with the given header set to value
// (none when header is "").
func codeEndpointCall(h http.Handler, method, target, body, header, value string) codeEndpointResult {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if header != "" {
		req.Header.Set(header, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return codeEndpointResult{rec.Code, rec.Header().Get("Content-Type"), strings.TrimSpace(rec.Body.String())}
}

// The code endpoints a read-only client calls, each on "repo" (granted) and
// on "other" (not granted), as GET and POST where the route takes both.
var codeEndpointCases = []struct {
	name, method, target, body string
}{
	{"symbol POST", http.MethodPost, "/v1/symbol", `{"collection":"%s","name":"Run"}`},
	{"symbol GET", http.MethodGet, "/v1/symbol?collection=%s&name=Run", ``},
	{"fts", http.MethodPost, "/v1/fts", `{"collection":"%s","query":"run"}`},
	{"code-graph GET", http.MethodGet, "/v1/code-graph?collection=%s&key=main.go", ``},
	{"code-graph POST", http.MethodPost, "/v1/code-graph", `{"collection":"%s","key":"main.go"}`},
	{"hybrid-search", http.MethodPost, "/v1/hybrid-search", `{"collection":"%s","query":"run"}`},
	{"search", http.MethodPost, "/v1/search", `{"collection":"%s"}`},
	{"get", http.MethodPost, "/v1/get", `{"collection":"%s","key":"main.go","lang":"en"}`},
}

func fillCollection(s, coll string) string { return strings.ReplaceAll(s, "%s", coll) }

// A read grant on the collection is enough, sent as X-API-Key or as Bearer.
func TestCodeEndpointsReadOnlyKeyAllowed(t *testing.T) {
	h, reader, _ := codeEndpointServer(t)
	for _, tc := range codeEndpointCases {
		for _, hdr := range [][2]string{{"X-API-Key", reader}, {"Authorization", "Bearer " + reader}} {
			got := codeEndpointCall(h, tc.method, fillCollection(tc.target, "repo"), fillCollection(tc.body, "repo"), hdr[0], hdr[1])
			if got.code == http.StatusUnauthorized || got.code == http.StatusForbidden {
				t.Errorf("%s with %s: %d %s, want the endpoint's own answer", tc.name, hdr[0], got.code, got.body)
			}
		}
	}
}

// The same key on a collection it holds no grant on: 403, JSON body.
func TestCodeEndpointsOtherCollectionForbidden(t *testing.T) {
	h, reader, _ := codeEndpointServer(t)
	for _, tc := range codeEndpointCases {
		got := codeEndpointCall(h, tc.method, fillCollection(tc.target, "other"), fillCollection(tc.body, "other"), "X-API-Key", reader)
		want := codeEndpointResult{http.StatusForbidden, "application/json", `{"error":"forbidden"}`}
		if got != want {
			t.Errorf("%s on another collection: %+v, want %+v", tc.name, got, want)
		}
	}
}

// The refusals the document's table lists, on POST /v1/symbol and
// POST /v1/fts. Every refusal is JSON and says so.
func TestCodeEndpointsRefusals(t *testing.T) {
	h, reader, writer := codeEndpointServer(t)
	cases := []struct {
		name, body, header, value string
		want                      codeEndpointResult
	}{
		{"no credentials", `{"collection":"repo"}`, "", "",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"missing authentication"}`}},
		{"unknown API key", `{"collection":"repo"}`, "X-API-Key", "mddb_live_0000",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"invalid api key"}`}},
		{"unknown API key as Bearer", `{"collection":"repo"}`, "Authorization", "Bearer mddb_live_0000",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"invalid api key"}`}},
		{"invalid JWT", `{"collection":"repo"}`, "Authorization", "Bearer not.a.jwt",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"invalid token"}`}},
		{"MCP API key on the HTTP API", `{"collection":"repo"}`, "X-API-Key", "mcp_0000",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"invalid api key"}`}},
		{"MCP API key as Bearer on the HTTP API", `{"collection":"repo"}`, "Authorization", "Bearer mcp_0000",
			codeEndpointResult{http.StatusUnauthorized, jsonType, `{"error":"invalid token"}`}},
		{"no collection named", `{"name":"Run","query":"run"}`, "X-API-Key", reader,
			codeEndpointResult{http.StatusForbidden, "application/json", `{"error":"forbidden"}`}},
		{"write without read", `{"collection":"repo","name":"Run","query":"run"}`, "X-API-Key", writer,
			codeEndpointResult{http.StatusForbidden, "application/json", `{"error":"forbidden"}`}},
		{"a form body", `collection=repo&name=Run&query=run`, "X-API-Key", reader,
			codeEndpointResult{http.StatusBadRequest, jsonType, `{"error":"the request body must be a single JSON object"}`}},
	}
	for _, path := range []string{"/v1/symbol", "/v1/fts"} {
		for _, tc := range cases {
			got := codeEndpointCall(h, http.MethodPost, path, tc.body, tc.header, tc.value)
			if got != tc.want {
				t.Errorf("%s %s: %+v, want %+v", path, tc.name, got, tc.want)
			}
		}
	}
}
