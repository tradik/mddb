package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// s3Private are the identifying values the test studies hold.
var s3Private = []string{"PHANTOM", "SECRET-4711", "1970-01-02"}

// s3Identified is a server that keeps identifiers, with a study imported twice
// into "scans", an ordinary note beside it, and one alone in "more". Both notes
// use a key of the withheld ones for something else.
func s3Identified(t *testing.T) *e2eEnv {
	t.Helper()
	e := e2eStart(t)
	e.s.Dicom.KeepIdentifiers, e.s.Dicom.KeepDemographics = true, true
	for range 2 {
		e.imported("scans", e2eHistory[0].files(0, 2, dicomElement{0x0010, 0x0040, "CS", "F"}, dicomElement{0x0010, 0x1020, "DS", "1.71"}, dicomElement{0x0010, 0x1030, "DS", "64"})...)
	}
	for _, collection := range []string{"scans", "more"} {
		e.want(http.StatusOK, http.MethodPost, "/v1/add", fmt.Sprintf(`{"collection":%q,"key":"note","lang":"en_US",`+
			`"contentMd":"A note on kennels.","meta":{"kind":["note"],"patientName":["Rex the dog"]}}`, collection), nil)
	}
	return e
}

// s3Reads are calls of every class of tool that answers with documents or
// metadata, and what each must still say.
func s3Reads(e *e2eEnv, stamp any) []struct {
	tool string
	args map[string]any
	says string
} {
	study := e2eHistory[0].studyKey()
	return []struct {
		tool string
		args map[string]any
		says string
	}{
		{"search_documents", map[string]any{"filter_meta": map[string]any{"kind": []any{dicomKindStudy}}}, "studyInstanceUid"},
		{"search_documents", map[string]any{}, "Rex the dog"},
		{"get_document_meta", map[string]any{"key": study, "lang": "en_US"}, "subjectId"},
		{"get_meta_keys", map[string]any{}, "subjectId"},
		{"list_revisions", map[string]any{"key": study, "lang": "en_US"}, "revisions"},
		{"full_text_search", map[string]any{"query": "study chest", "include_content": true, "highlight": true}, study},
		{"aggregate", map[string]any{"facets": []any{map[string]any{"field": "kind"}}}, dicomKindStudy},
		{"code_search", map[string]any{"query": "study"}, ""},
		{"dicom_timeline", map[string]any{"subjectId": e.subject()}, study},
		{"update_document", map[string]any{"key": study, "lang": "en_US", "meta": map[string]any{"kind": []any{dicomKindStudy}, "reviewed": []any{"yes"}}}, "reviewed"},
		{"restore_revision", map[string]any{"key": study, "lang": "en_US", "timestamp": stamp}, "restored"},
	}
}

// subject is the subject of the imported study.
func (e *e2eEnv) subject() string {
	doc, err := e.s.loadDocByRef("scans", e2eHistory[0].studyKey(), "en_US")
	if err != nil {
		e.t.Fatal(err)
	}
	return first(doc.Meta[dicomMetaSubjectID])
}

func TestMCPWithholdsPatientIdentifiers(t *testing.T) {
	e := s3Identified(t)
	study := e2eHistory[0].studyKey()
	get := fmt.Sprintf(`{"collection":"scans","key":%q,"lang":"en_US"}`, study)
	allOf(t, "REST", string(e.want(http.StatusOK, http.MethodPost, "/v1/get", get, nil).body), append(s3Private, slices.DeleteFunc(slices.Clone(dicomIdentifierKeys), func(key string) bool {
		return key == dicomMetaClinicalRecord // no study has one; TestDicomClinicalRecordsStayInside
	})...)...)

	var history struct{ Revisions []struct{ Timestamp any } }
	if err := json.Unmarshal([]byte(e.tool("clinician", "list_revisions", map[string]any{"collection": "scans", "key": study, "lang": "en_US"}).Content[0].Text), &history); err != nil || len(history.Revisions) == 0 {
		t.Fatalf("revisions: %+v %v", history, err)
	}
	for _, open := range []bool{false, true} {
		e.s.Dicom.McpIdentifiers = open
		shown := 0
		for _, c := range s3Reads(e, history.Revisions[0].Timestamp) {
			c.args["collection"] = "scans"
			res := e.tool("clinician", c.tool, c.args)
			text := res.Content[0].Text
			if res.IsError || !strings.Contains(text, c.says) {
				t.Errorf("%s: %+v", c.tool, res)
			}
			if !open {
				noneOf(t, c.tool, text, s3Private...)
			} else if strings.Contains(text, "SECRET-4711") {
				shown++
			}
		}
		if open && shown < 6 {
			t.Errorf("with the setting on, %d tools show the identifiers", shown)
		}
	}
}

// Asking by an identifier tells what the answer hides, so it is refused, in a
// collection with imaging only.
func TestMCPRefusesQueriesByIdentifier(t *testing.T) {
	e := s3Identified(t)
	by := map[string]any{"patientId": []any{"SECRET-4711"}}
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"search_documents", map[string]any{"filter_meta": by}},
		{"search_documents", map[string]any{"filter_meta": `{"patientId":["SECRET-4711"]}`}},
		{"search_documents", map[string]any{"sort": "patientBirthDate"}},
		{"search_documents", map[string]any{"fields": []any{"meta.patientName"}}},
		{"full_text_search", map[string]any{"query": "phantom", "boost": map[string]any{"meta.patientName": 5}}},
		{"full_text_search", map[string]any{"query": "study", "facet_by": []any{"patientName"}}},
		{"aggregate", map[string]any{"facets": []any{map[string]any{"field": "patientBirthDate"}}}},
		{"autocomplete", map[string]any{"q": "ph", "field": "meta.patientName"}},
		{"delete_where", map[string]any{"filter_meta": by}},
	}
	for _, c := range calls {
		c.args["collection"] = "scans"
		res := e.tool("clinician", c.tool, c.args)
		if !res.IsError {
			t.Errorf("%s %v: answered", c.tool, c.args)
		}
		allOf(t, c.tool, res.Content[0].Text, dicomMcpIdentifiersEnv)
	}
	// Words to look for are no query by key, and find nothing in the text.
	res := e.tool("clinician", "full_text_search", map[string]any{"collection": "scans", "query": "patientName phantom"})
	if res.IsError {
		t.Errorf("free text: %+v", res)
	}
	noneOf(t, "free text", res.Content[0].Text, e2eHistory[0].studyKey())

	dogs := map[string]any{"collection": "more", "filter_meta": map[string]any{"patientName": []any{"Rex the dog"}}}
	if res := e.tool("clinician", "search_documents", dogs); res.IsError || !strings.Contains(res.Content[0].Text, "Rex the dog") {
		t.Errorf("a collection without imaging: %+v", res)
	}
	e.s.Dicom.McpIdentifiers = true
	res = e.tool("clinician", "search_documents", map[string]any{"collection": "scans", "filter_meta": by})
	if res.IsError {
		t.Errorf("with the setting on: %+v", res)
	}
	allOf(t, "with the setting on", res.Content[0].Text, s3Private...)
}

func TestMCPResourcesWithholdPatientIdentifiers(t *testing.T) {
	e := s3Identified(t)
	ts := &MCPToolServer{client: NewDirectClient(e.s), globalMode: ModeRW}
	root := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "root", Admin: true})
	text, err := ts.readResource(root, "mddb-search://scans?meta.kind="+dicomKindStudy)
	if err != nil {
		t.Fatal(err)
	}
	allOf(t, "the search", text, "subjectId")
	noneOf(t, "the search", text, s3Private...)
	for _, uri := range []string{"mddb-search://scans?meta.patientId=SECRET-4711", "mddb-search://scans?sort=patientName"} {
		if _, err := ts.readResource(root, uri); !errors.Is(err, errMCPIdentifierQuery) {
			t.Errorf("%s: %v", uri, err)
		}
	}
	if _, err := ts.readResource(root, "mddb-search://scans?q=patientName"); err != nil {
		t.Errorf("free text: %v", err)
	}
	e.s.Dicom.McpIdentifiers = true
	if text, err = ts.readResource(root, "mddb-search://scans?meta.patientId=SECRET-4711"); err != nil {
		t.Fatal(err)
	}
	allOf(t, "with the setting on", text, s3Private...)
}

// A custom tool is guarded where it calls its built-in tool.
func TestMCPCustomToolsWithholdPatientIdentifiers(t *testing.T) {
	e := s3Identified(t)
	ts := &MCPToolServer{client: NewDirectClient(e.s), globalMode: ModeRW, customTools: []MCPCustomToolConfig{
		{Name: "scan_keys", Action: "search_documents", Parameters: []MCPCustomToolParam{{Name: "filter_meta"}}, Defaults: MCPCustomToolDefs{Collection: "scans"}},
		{Name: "dogs", Action: "search_documents", Defaults: MCPCustomToolDefs{Collection: "more"}},
		{Name: "search_documents", Action: "search_documents"},
	}}
	root := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "root", Admin: true})
	text, err := ts.mcpCallTool(root, "scan_keys", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	allOf(t, "scans", text, "Rex the dog", "subjectId")
	noneOf(t, "scans", text, s3Private...)
	if text, err = ts.mcpCallTool(root, "dogs", map[string]any{}); err != nil || !strings.Contains(text, "Rex the dog") {
		t.Errorf("more: %s %v", text, err)
	}
	if text, err = ts.mcpCallTool(root, "search_documents", map[string]any{"collection": "scans"}); err != nil {
		t.Fatal(err)
	}
	noneOf(t, "a name of a built-in tool", text, s3Private...)
	byName := map[string]any{"filter_meta": map[string]any{"patientName": []any{"x"}}}
	if _, err = ts.mcpCallTool(root, "scan_keys", byName); !errors.Is(err, errMCPIdentifierQuery) {
		t.Errorf("a query: %v", err)
	}
}

func TestIdentifierGuardOnAnswers(t *testing.T) {
	e := s3Identified(t)
	scans := &identifierGuard{server: e.s, collections: []string{"scans"}}
	more := &identifierGuard{server: e.s, collections: []string{"more"}}
	anywhere := &identifierGuard{server: e.s}
	for name, c := range map[string]struct {
		guard      *identifierGuard
		text, want string
		err        error
	}{
		"numbers as written": {scans, `{"n":12345678901234567890,"meta":{"patientId":["7"]}}`, `{"meta":{},"n":12345678901234567890}`, nil},
		"a sentence before":  {scans, "Done:\n{\n  \"patientId\": \"7\",\n  \"a\": 1\n}", "Done:\n{\n  \"a\": 1\n}", nil},
		"a list":             {anywhere, `[{"kind":"dicomSeries","patientName":"x"},{"kind":"note","patientName":"y"}]`, `[{"kind":"dicomSeries"},{"kind":"note","patientName":"y"}]`, nil},
		"a value, not a key": {scans, `{ "field": "patientName" }`, `{ "field": "patientName" }`, nil},
		"no kind, anywhere":  {anywhere, `{"patientName":"x"}`, `{}`, nil},
		"no imaging":         {more, `{ "patientName": "x" }`, `{ "patientName": "x" }`, nil},
		"no JSON":            {scans, `a.go:1: "patientName"`, "", errMCPIdentifierAnswer},
		"two values":         {scans, `{"patientName":"x"} {}`, "", errMCPIdentifierAnswer},
		"code elsewhere":     {more, `a.go:1: "patientName"`, `a.go:1: "patientName"`, nil},
		"nil guard":          {nil, `{"patientName":"x"}`, `{"patientName":"x"}`, nil},
	} {
		if got, err := c.guard.answer(c.text, nil); got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	refused := errors.New("/patientName: PHANTOM does not match")
	if _, err := scans.answer("", refused); !errors.Is(err, errMCPIdentifierAnswer) {
		t.Errorf("an error with a value: %v", err)
	}
	if _, err := more.answer("", refused); !errors.Is(err, refused) {
		t.Errorf("an error elsewhere: %v", err)
	}
	if namesIdentifier("patientIdentity") || !namesIdentifier("-meta.PatientID") || valueNamesIdentifier(7) || !valueNamesIdentifier([]string{"patientId"}) {
		t.Error("the keys are not matched as words")
	}
	remote := &MCPToolServer{client: covBNewAllErr()}
	if remote.identifierGuard("search_documents", nil) != nil {
		t.Error("a client without a server has a guard")
	}
}

// What cannot be looked up counts as imaging.
func TestIdentifierGuardFailsClosed(t *testing.T) {
	s := dicomTestServer(t)
	if s.hasDicomDocs("nothing") {
		t.Error("an empty store has imaging")
	}
	names := s.BucketNames
	s.BucketNames.IdxMeta = []byte("absent")
	if s.hasDicomDocs("docs") {
		t.Error("a store without the index has imaging")
	}
	s.BucketNames = names
	closeStorage(t, s, "docs")
	if !s.hasDicomDocs("docs") || !(&identifierGuard{server: s}).holdsDicom() {
		t.Error("a closed store lets the call through")
	}
}
