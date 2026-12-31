package main

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	json "mddb/internal/jsonx"
)

// The server and the client of the end-to-end test of the dicom module. The
// synthetic studies are in dicom_e2e_studies_test.go.

// e2eEnv is a listening server and the API keys of its users: "clinician"
// reads and writes the collections scans and more, "stranger" may do nothing,
// "root" administers.
type e2eEnv struct {
	t           *testing.T
	s           *Server
	rest, mcp   *httptest.Server
	keys        map[string]string
	log, answer *e2eTranscript
}

// e2eStart runs a server with authentication, the module and a pseudonym key,
// behind the middleware chains production uses for REST and MCP.
func e2eStart(t *testing.T) *e2eEnv {
	t.Helper()
	t.Setenv("MDDB_AUTH_ENABLED", "true")
	s := newHandlerTestServerAt(t, filepath.Join(t.TempDir(), "e2e.db"))
	am := NewAuthManager(s.DB, AuthConfig{JWTSecret: accessSecret, JWTExpiry: time.Hour})
	if err := am.EnsureBuckets(); err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for _, name := range []string{"clinician", "stranger", "root"} {
		if _, err := am.CreateTenantUser(name, "password-123", ""); err != nil {
			t.Fatal(err)
		}
		key, err := am.CreateAPIKey(name, "e2e", 0)
		if err != nil {
			t.Fatal(err)
		}
		keys[name] = key
	}
	for _, p := range []*Permission{
		{Username: "clinician", Collection: "scans", Read: true, Write: true},
		{Username: "clinician", Collection: "more", Read: true, Write: true},
		{Username: "root", Collection: "*", Read: true, Write: true, Admin: true},
	} {
		if err := am.SetPermission(p); err != nil {
			t.Fatal(err)
		}
	}
	s.AuthManager = am
	s.Dicom = defaultDicomConfig()
	s.Dicom.PseudonymKey = []byte("0123456789abcdef0123456789abcdef")
	switchModules(t, s, FeatureDicom)
	e := e2eListen(t, s, true)
	e.keys = keys
	return e
}

// e2eListen serves s over HTTP and captures its log, access log included.
func e2eListen(t *testing.T, s *Server, auth bool) *e2eEnv {
	t.Helper()
	t.Setenv("MDDB_ACCESS_LOG", "true")
	e := &e2eEnv{t: t, s: s, log: &e2eTranscript{}, answer: &e2eTranscript{}}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(e.log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	mux := http.NewServeMux()
	s.registerRoutes(mux, auth)
	handler, _, _ := s.wrapHTTPHandler(mux, auth, "internal")
	e.rest = httptest.NewServer(handler)
	t.Cleanup(e.rest.Close)

	mcpMux := http.NewServeMux()
	newHandler := func() *MCPHandler {
		return NewMCPHandlerWithConfig(NewDirectClient(s), nil, MCPServerInfo{Name: "mddbd"}, "", ModeRW, "")
	}
	s.registerMCPRoutes(mcpMux, NewMCPSSETransport(newHandler()), NewMCPStreamableTransport(newHandler()))
	e.mcp = httptest.NewServer(s.applyMCPAuth(withJSON(mcpMux), "127.0.0.1:0"))
	t.Cleanup(e.mcp.Close)
	return e
}

// e2eReply is an answer that has been read.
type e2eReply struct {
	status int
	header http.Header
	body   []byte
}

// send makes a request as a user ("" sends no credentials) and records the
// answer for the privacy check.
func (e *e2eEnv) send(user, method, url, contentType string, body io.Reader) e2eReply {
	e.t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	if user != "" {
		req.Header.Set("X-API-Key", e.keys[user])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = fmt.Fprintf(e.answer, "%v\n%s\n", resp.Header, data)
	return e2eReply{resp.StatusCode, resp.Header, data}
}

// call sends JSON (none for "") to a REST path as a user.
func (e *e2eEnv) call(user, method, path, body string) e2eReply {
	e.t.Helper()
	return e.send(user, method, e.rest.URL+path, "application/json", strings.NewReader(body))
}

// want is call as clinician with an expected status; a non-nil out receives
// the decoded answer.
func (e *e2eEnv) want(status int, method, path, body string, out any) e2eReply {
	e.t.Helper()
	reply := e.call("clinician", method, path, body)
	if reply.status != status {
		e.t.Fatalf("%s %s %s: %d, want %d: %.400s", method, path, body, reply.status, status, reply.body)
	}
	if out != nil {
		if err := json.Unmarshal(reply.body, out); err != nil {
			e.t.Fatalf("%s: %v: %.400s", path, err, reply.body)
		}
	}
	return reply
}

// upload posts files as clinician, all under a name that must not show up.
func (e *e2eEnv) upload(collection string, files ...[]byte) e2eReply {
	e.t.Helper()
	parts := make([]covJFile, len(files))
	for i, f := range files {
		parts[i] = covJFile{fmt.Sprintf("LEAKNAME-%d.dcm", i), f}
	}
	body, contentType := covJMultipart(e.t, map[string]string{"collection": collection}, parts)
	return e.send("clinician", http.MethodPost, e.rest.URL+"/v1/upload", contentType, body)
}

// imported is an upload that must store everything it holds.
func (e *e2eEnv) imported(collection string, files ...[]byte) impAnswer {
	e.t.Helper()
	reply := e.upload(collection, files...)
	var a impAnswer
	if err := json.Unmarshal(reply.body, &a); err != nil || reply.status != http.StatusOK {
		e.t.Fatalf("upload: %d %v %.400s", reply.status, err, reply.body)
	}
	if a.Failed != 0 || len(a.Problems) != 0 || len(a.Studies) != 1 || len(a.Studies[0].Series) != 1 || a.Added+a.Updated != 1 {
		e.t.Fatalf("upload: %.400s", reply.body)
	}
	return a
}
