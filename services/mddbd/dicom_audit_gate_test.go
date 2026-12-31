package main

import (
	"cmp"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mddb/internal/audit"
	"mddb/internal/metrics"
)

// dicomEvents keeps the module's own events, oldest first.
func dicomEvents(events []audit.AuditEvent) []audit.AuditEvent {
	events = slices.DeleteFunc(events, func(e audit.AuditEvent) bool { return !strings.HasPrefix(e.Action, "dicom.") })
	slices.Reverse(events)
	return events
}

// chainServer is a server with its whole HTTP chain, and API keys for alice,
// who writes docs, and rhea, who only reads it.
func chainServer(t *testing.T) (s *Server, h http.Handler, keys map[string]string) {
	t.Helper()
	s = dicomTestServer(t)
	s.Metrics = metrics.NewMetrics(false, nil)
	s.AuthManager.SetServer(s)
	if _, err := s.AuthManager.CreateUser("rhea", "password-123"); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthManager.SetPermission(&Permission{Username: "rhea", Collection: "docs", Read: true}); err != nil {
		t.Fatal(err)
	}
	keys = map[string]string{"": ""}
	for _, user := range []string{"alice", "rhea"} {
		key, err := s.AuthManager.CreateAPIKey(user, "test", 0)
		if err != nil {
			t.Fatal(err)
		}
		keys[user] = key
	}
	mux := http.NewServeMux()
	s.registerRoutes(mux, true)
	h, _, _ = s.wrapHTTPHandler(mux, true, "internal")
	return s, h, keys
}

// Whoever is turned away in front of the module leaves the event a served
// request leaves, once, and so does a request that comes through.
func TestDicomRefusalsAreAudited(t *testing.T) {
	s, h, keys := chainServer(t)
	s.Dicom.Describe = true // which has 403 for off
	send := func(user, method, target, body, contentType string) int {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", cmp.Or(contentType, "application/json"))
		if user != "" {
			r.Header.Set("X-API-Key", keys[user])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	call := func(user, method, target, body string) (code int, events []audit.AuditEvent) {
		events = auditedDuring(t, s, func() { code = send(user, method, target, body, "") })
		return code, dicomEvents(events)
	}
	for _, r := range dicomRoutes {
		action := strings.ReplaceAll(strings.TrimPrefix(r.path, "/v1/dicom/"), "/", ".")
		writes := httpAccessRules[r.path].op == PermWrite || httpAccessRules[r.path].class == accessHandler
		// The form of a mask names its collection where only the handler looks.
		inForm := r.contentType != ""
		cases := []struct {
			name, user, collection string
			status                 int // 0: served
		}{
			{"no credentials", "", "docs", 401},
			{"another collection", "alice", "secret", 403},
			{"a read-only key", "rhea", "docs", 403},
			{"served", "alice", "docs", 0},
		}
		codes := make([]int, len(cases))
		events := dicomEvents(auditedDuring(t, s, func() {
			for i, c := range cases {
				codes[i] = send(c.user, r.method, r.path+strings.ReplaceAll(r.query, "docs", c.collection),
					strings.ReplaceAll(r.body, "docs", c.collection), r.contentType)
			}
		}))
		if len(events) != len(cases) {
			t.Fatalf("%s: %d events for %d requests: %+v", r.path, len(events), len(cases), events)
		}
		for i, c := range cases {
			code := codes[i]
			if c.user == "rhea" && !writes {
				c.status = 0
			}
			name := r.path + ", " + c.name
			if c.status == 0 && (code == 401 || code == 403) || c.status != 0 && code != c.status {
				t.Errorf("%s: %d", name, code)
			}
			want := audit.AuditEvent{Actor: c.user, Action: "dicom." + action, Resource: r.path, Collection: c.collection, Result: "fail", IP: "192.0.2.1"}
			if code < 400 {
				want.Result = "ok"
			}
			if c.user == "" && r.query == "" || inForm {
				want.Collection = "" // in a body the gate did not read, or a form refused while it arrived
			}
			detail := dicomAuditDetail{Status: code}
			if c.user != "" {
				detail.APIKeyID = HashAPIKey(keys[c.user])[:16]
			}
			wantDicomEvent(t, name, events[i:i+1], want, detail)
		}
	}

	// A key nobody has, and a name as long as the caller likes.
	keys["mallory"] = APIKeyPrefix + "unknown"
	code, events := call("mallory", http.MethodGet, "/v1/dicom/image?collection="+strings.Repeat("x", 5000), "")
	if code != 401 || len(events) != 1 || len(events[0].Collection) != dicomMaxAuditedNames || events[0].Actor != "" {
		t.Errorf("an unknown key: %d %+v", code, events)
	}
	// Both collections of a request that names two.
	code, events = call("alice", http.MethodPost, "/v1/dicom/measure?collection=secret", `{"collection":"docs","key":"dicom/1/2"}`)
	if code != 403 || len(events) != 1 || events[0].Collection != "docs,secret" {
		t.Errorf("two collections: %d %+v", code, events)
	}
	// An upload nobody read may hold DICOM. Other routes are not the module's.
	code, events = call("", http.MethodPost, "/v1/upload?collection=docs", "")
	if code != 401 || len(events) != 1 || events[0].Action != "dicom.import" || events[0].Collection != "docs" {
		t.Errorf("an upload without credentials: %d %+v", code, events)
	}
	for _, r := range [][2]string{{http.MethodGet, "/v1/upload"}, {http.MethodPost, "/v1/search"}, {http.MethodGet, "/v1/dicom/other"}} {
		if code, events = call("", r[0], r[1], ""); code != 401 || len(events) != 0 {
			t.Errorf("%v: %d %+v", r, code, events)
		}
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	if code, events = call("", http.MethodGet, "/v1/dicom/image?collection=docs", ""); code != 401 || len(events) != 0 {
		t.Errorf("module off: %d %+v", code, events)
	}
	(*Server)(nil).auditDicomRefusal(httptest.NewRequest(http.MethodGet, "/v1/dicom/image", nil), nil, 401)
}

// The tool gate leaves the tool's event for a caller it turns away.
func TestDicomToolRefusalsAreAudited(t *testing.T) {
	s := dicomTestServer(t)
	addTestDoc(t, s, "docs", "a", "en", "text", nil)
	addTestDoc(t, s, "secret", "a", "en", "text", nil)
	tools := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRW}
	aliceCtx := context.WithValue(t.Context(), authContextKey, alice)
	scopedCtx := withKeyScope(t.Context(), mcpKeyScope{collections: []string{"docs"}, readOnly: true})
	for tool, args := range dicomToolArgs {
		action := dicomToolAction(tool)
		secret := map[string]any{"subjectId": "KOWALSKI", "key": "dicom/2.25.9/2.25.9"}
		for k, v := range args {
			if k != "subjectId" && k != "key" {
				secret[k] = v
			}
		}
		secret["collection"] = "secret"
		cases := []struct {
			name       string
			ctx        context.Context
			args       map[string]any
			actor, col string
			refused    bool
		}{
			{"a user, another collection", aliceCtx, secret, "alice", "secret", true},
			{"an MCP key, another collection", scopedCtx, secret, "", "secret", true},
			{"an MCP key that only reads", scopedCtx, args, "", "docs", mcpToolAccessRules[tool].op == PermWrite},
			{"served", aliceCtx, args, "alice", "docs", false},
		}
		errs := make([]error, len(cases))
		events := dicomEvents(auditedDuring(t, s, func() {
			for i, c := range cases {
				_, errs[i] = tools.mcpCallTool(c.ctx, tool, c.args)
			}
		}))
		if len(events) != len(cases) {
			t.Fatalf("%s: %d events for %d calls: %+v", tool, len(events), len(cases), events)
		}
		for i, c := range cases {
			err := errs[i]
			want := audit.AuditEvent{Actor: c.actor, Action: "dicom." + action, Resource: tool, Collection: c.col, Result: "ok"}
			detail := dicomAuditDetail{Status: dicomErrorStatus(err)}
			if c.refused {
				detail.Status = http.StatusForbidden
			}
			if err != nil {
				want.Result = "fail"
			}
			wantDicomEvent(t, tool+", "+c.name, events[i:i+1], want, detail)
			if got := events[i].Detail; strings.Contains(got, "KOWALSKI") {
				t.Errorf("%s, %s: %s", tool, c.name, got)
			}
		}
	}
	if events := auditedDuring(t, s, func() {
		_, _ = tools.mcpCallTool(aliceCtx, "add_document", map[string]any{"collection": "secret", "key": "a", "lang": "en"})
	}); len(events) != 0 {
		t.Errorf("a tool of another module: %+v", events)
	}
}
