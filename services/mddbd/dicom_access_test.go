package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
)

// dicomRoutes are the module's routes with a request each one accepts. An empty
// contentType stands for JSON.
var dicomRoutes = []struct{ method, path, query, body, contentType string }{
	{http.MethodGet, "/v1/dicom/timeline", "?collection=docs&subjectId=S1", "", ""},
	{http.MethodGet, "/v1/dicom/image", "?collection=docs&key=dicom/1/2", "", ""},
	{http.MethodPost, "/v1/dicom/measure", "", `{"collection":"docs","key":"dicom/1/2"}`, ""},
	{http.MethodPost, "/v1/dicom/compare", "", `{"collection":"docs","subjectId":"S1","bodyPart":"PART-A","modality":"CT"}`, ""},
	{http.MethodGet, "/v1/dicom/surface", "?collection=docs&key=dicom/1/2&huMin=300&huMax=3071", "", ""},
	{http.MethodPost, "/v1/dicom/segment", "",
		`{"collection":"docs","key":"dicom/1/2","label":"box","seeds":[{"slice":0,"row":0,"column":0}],"tolerance":10}`, ""},
	{http.MethodPost, "/v1/dicom/mask", "", mskForm("docs", "dicom/1/2", `{"1":"box"}`, "x"), mskFormType},
	{http.MethodPost, "/v1/dicom/describe", "", `{"collection":"docs","key":"dicom/1/2"}`, ""},
}

// dicomToolArgs are arguments every imaging tool accepts.
var dicomToolArgs = map[string]map[string]any{
	"dicom_timeline": {"collection": "docs", "subjectId": "S1"},
	"dicom_image":    {"collection": "docs", "key": "dicom/1/2"},
	"dicom_measure":  {"collection": "docs", "key": "dicom/1/2"},
	"dicom_compare":  {"collection": "docs", "series": []any{"dicom/1/2", "dicom/3/4"}},
	"dicom_segment": {"collection": "docs", "key": "dicom/1/2", "label": "box",
		"seeds": []any{map[string]any{"slice": 0, "row": 0, "column": 0}}, "tolerance": 10},
}

// dicomTestServer is a server with authentication and the module on.
func dicomTestServer(t *testing.T) *Server {
	t.Helper()
	s := accessServer(t)
	s.Dicom = defaultDicomConfig()
	switchModules(t, s, FeatureDicom)
	return s
}

// Off, the module is not there: its routes answer as a switched-off module's
// do, no list of tools or endpoints names it, and only the list of modules
// does. On, it adds its own entries and changes no other.
func TestDicomModuleOffChangesNothing(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s)
	if d, ok := featureByName(FeatureDicom); !ok || d.Default {
		t.Fatalf("the module must exist and start off: %+v", d)
	}
	endpoints := func() string {
		rec := httptest.NewRecorder()
		s.handleEndpoints(rec, httptest.NewRequest(http.MethodGet, "/v1/endpoints", nil))
		return rec.Body.String()
	}
	tools := func() []MCPTool { return featureVisibleTools(NewDirectClient(s), nil, mcpAllTools(nil)) }
	for _, r := range dicomRoutes {
		rec := owuiCall(s, nil, r.method, r.path+r.query, strings.NewReader(r.body), nil)
		if rec.Code != http.StatusNotFound || rec.Body.String() != `{"error":"feature disabled","feature":"dicom"}` {
			t.Errorf("%s off: %d %s", r.path, rec.Code, rec.Body.String())
		}
	}
	offEndpoints, offTools := endpoints(), tools()
	if strings.Contains(offEndpoints, "dicom") {
		t.Error("/v1/endpoints names the module while it is off")
	}
	if err := s.Features.Set(FeatureDicom, true, "test"); err != nil {
		t.Fatal(err)
	}
	var off, on EndpointsResponse
	if err := errors.Join(json.Unmarshal([]byte(offEndpoints), &off), json.Unmarshal([]byte(endpoints()), &on)); err != nil {
		t.Fatal(err)
	}
	if len(on.HTTP) != len(off.HTTP)+len(dicomRoutes) || len(on.MCP) != len(off.MCP)+len(dicomToolArgs) {
		t.Errorf("on: %d routes and %d tools, off: %d and %d", len(on.HTTP), len(on.MCP), len(off.HTTP), len(off.MCP))
	}
	var rest []string
	for _, tool := range tools() {
		if _, ours := dicomToolArgs[tool.Name]; !ours {
			rest = append(rest, tool.Name)
		}
	}
	var before []string
	for _, tool := range offTools {
		before = append(before, tool.Name)
	}
	if strings.Join(rest, " ") != strings.Join(before, " ") || strings.Contains(strings.Join(before, " "), "dicom_") {
		t.Errorf("tools off: %v\nthe others on: %v", before, rest)
	}
}

// Without authentication every route and every tool answers 403, whatever the
// request looks like, until the operator allows it.
func TestDicomNeedsAuthentication(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureDicom)
	surfaces := newMCPSurfaces(s)
	for _, r := range dicomRoutes {
		for _, method := range []string{r.method, http.MethodDelete} {
			rec := owuiCall(s, nil, method, r.path, strings.NewReader("{"), nil)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `{"error":"the dicom module needs authentication`) {
				t.Errorf("%s %s: %d %s", method, r.path, rec.Code, rec.Body.String())
			}
		}
	}
	for tool, args := range dicomToolArgs {
		res := mcpCall(s, tool, args)
		detail, _ := res["structuredContent"].(map[string]any)
		if res["isError"] != true || detail["status"] != http.StatusForbidden {
			t.Errorf("%s: %v", tool, res)
		}
		if rec := postToolCall(t, surfaces.http, tool, args); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "needs authentication") {
			t.Errorf("POST /tools/call %s: %d %s", tool, rec.Code, rec.Body.String())
		}
	}
	s.Dicom.AllowNoAuth = true
	if err := s.dicomGuard(); err != nil {
		t.Errorf("allowed by the operator: %v", err)
	}
}

func postToolCall(t *testing.T, m *MCPHTTPServer, tool string, args map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"name": tool, "arguments": args})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	m.handleToolCall(rec, httptest.NewRequest(http.MethodPost, "/tools/call", strings.NewReader(string(body))))
	return rec
}

// A caller reads only the collections it may read, on both surfaces.
func TestDicomReadsOnlyPermittedCollections(t *testing.T) {
	s := dicomTestServer(t)
	s.Dicom.Describe = true
	alice := &JWTClaims{Username: "alice"} // reads docs only
	for _, r := range dicomRoutes {
		headers := map[string]string{"Content-Type": cmp.Or(r.contentType, "application/json")}
		target, body := r.path+strings.ReplaceAll(r.query, "docs", "secret"), strings.ReplaceAll(r.body, "docs", "secret")
		rec := owuiCall(s, alice, r.method, target, strings.NewReader(body), headers)
		if rec.Code != http.StatusForbidden || rec.Body.String() != `{"error":"forbidden"}` {
			t.Errorf("%s on another collection: %d %s", r.path, rec.Code, rec.Body.String())
		}
		if rec := owuiCall(s, alice, r.method, r.path+r.query, strings.NewReader(r.body), headers); rec.Code == http.StatusForbidden {
			t.Errorf("%s on alice's own collection: %s", r.path, rec.Body.String())
		}
	}
	for tool := range dicomToolArgs {
		if res := mcpCallAs(s, alice, tool, map[string]any{"collection": "secret"}); !mcpDenied(res) {
			t.Errorf("%s on another collection: %v", tool, res)
		}
	}
}

// fakeDicomRequest is a request whose check answers err.
type fakeDicomRequest struct{ err error }

func (f fakeDicomRequest) validate() error { return f.err }

func (f fakeDicomRequest) collectionName() string { return "docs" }

func (f fakeDicomRequest) action() string { return "fake" }

// fakeDicomEndpoint runs a function in place of a module's.
func fakeDicomEndpoint(req fakeDicomRequest, run func(context.Context, fakeDicomRequest) (string, error)) dicomEndpoint[fakeDicomRequest, string] {
	return dicomEndpoint[fakeDicomRequest, string]{
		method: http.MethodGet, run: run, write: writeDicomJSON[string],
		decode: func(*http.Request) (fakeDicomRequest, error) { return req, nil },
	}
}

func TestServeDicomAnswers(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	s.Dicom.AllowNoAuth = true
	s.SearchLimiter = limiterWith(t, 1, "1")
	call := func(checkErr, runErr error) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		serveDicom(s, rec, httptest.NewRequest(http.MethodGet, "/v1/dicom/x", nil),
			fakeDicomEndpoint(fakeDicomRequest{checkErr}, func(context.Context, fakeDicomRequest) (string, error) { return "done", runErr }))
		return rec
	}
	for _, c := range []struct {
		name             string
		checkErr, runErr error
		status           int
		body             string
	}{
		{"served", nil, nil, http.StatusOK, `"done"`},
		{"refused by the check", dicomInvalid("missing key"), nil, http.StatusBadRequest, `{"error":"missing key"}`},
		{"refused by the function", nil, dicomErrorf(http.StatusNotFound, "no such series"), http.StatusNotFound, `{"error":"no such series"}`},
		{"cancelled", nil, context.Canceled, http.StatusRequestTimeout, `{"error":"request cancelled"}`},
		{"failed", nil, errors.New("disk on fire"), http.StatusInternalServerError, `{"error":"internal error"}`},
	} {
		if rec := call(c.checkErr, c.runErr); rec.Code != c.status || rec.Body.String() != c.body || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s %v", c.name, rec.Code, rec.Body.String(), rec.Header())
		}
	}
	// One slot, taken: the module queues behind the search limit.
	release, err := s.SearchLimiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rec := call(nil, nil); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "SEARCH_BUSY") {
		t.Errorf("no free slot: %d %s", rec.Code, rec.Body.String())
	}
	release()
	if rec := call(nil, nil); rec.Code != http.StatusOK {
		t.Errorf("slot free again: %d", rec.Code)
	}
	rec := httptest.NewRecorder()
	serveDicom(s, rec, httptest.NewRequest(http.MethodPost, "/v1/dicom/x", nil), fakeDicomEndpoint(fakeDicomRequest{}, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("another method: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.handleDicomImage(rec, httptest.NewRequest(http.MethodGet, "/v1/dicom/image?collection=docs&key=k&index=first", nil))
	if rec.Code != http.StatusBadRequest || rec.Body.String() != `{"error":"index must be an integer"}` {
		t.Errorf("a query that does not decode: %d %s", rec.Code, rec.Body.String())
	}
	if dicomErrorDetail(errors.New("other")) != nil {
		t.Error("an error of another kind has no detail")
	}
}

func TestRunDicomGuardsItself(t *testing.T) {
	run := func(context.Context, fakeDicomRequest) (string, error) { return "leak", nil }
	if got, err := runDicom(context.Background(), &Server{}, fakeDicomRequest{}, run); got != "" || !errors.Is(err, errDicomNeedsAuth) {
		t.Errorf("%q, %v", got, err)
	}
}
