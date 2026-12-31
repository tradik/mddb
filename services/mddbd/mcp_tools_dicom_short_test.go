package main

import (
	"context"
	"strings"
	"testing"
)

func shortAsk(t *testing.T, s *Server, tool string, args map[string]any) string {
	t.Helper()
	ts := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRead}
	args["collection"] = "docs"
	text, err := ts.mcpCallTool(context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "alice"}), tool, args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return text
}

// The tools leave out lines, places and sources of error, and what needs facts about
// the patient says so whatever is known.
func TestDicomToolsAnswerInShort(t *testing.T) {
	s, _, _ := expServer(t)
	ask := map[string]any{"key": regLater, "mask": stnMask}
	text := shortAsk(t, s, "dicom_review", ask)
	for _, gone := range []string{`"rays"`, `"sources"`, `"endsMm"`, `"options"`, `"authors"`} {
		if strings.Contains(text, gone) {
			t.Errorf("%s is in the short form", gone)
		}
	}
	for _, want := range []string{`"skinDistance"`, `"planningFactors"`, "doi:10.", dicomFactsWithheld, `"statement"`, `"history"`} {
		if !strings.Contains(text, want) {
			t.Errorf("%s is missing", want)
		}
	}
	ask["stoneFacts"] = map[string]any{"full": true}
	if text = shortAsk(t, s, "dicom_review", ask); !strings.Contains(text, `"rays"`) || !strings.Contains(text, `"sources"`) {
		t.Error("the whole measurements were asked for")
	}
	ask["references"] = false
	if text = shortAsk(t, s, "dicom_review", ask); strings.Contains(text, dicomFactsWithheld) {
		t.Error("published values nobody asked for")
	}
	if text = shortAsk(t, s, "dicom_report", map[string]any{"study": expStudy}); !strings.Contains(text, dicomFactsWithheld) || !strings.Contains(text, `"stoneFacts"`) || strings.Contains(text, `"authors"`) {
		t.Error("the report")
	}
	s.Dicom.McpIdentifiers = true
	if text = shortAsk(t, s, "dicom_report", map[string]any{"study": expStudy}); strings.Contains(text, dicomFactsWithheld) {
		t.Error("facts this client may have are withheld")
	}
	ts := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRead}
	ctx := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "alice"})
	if _, err := ts.mcpCallTool(ctx, "dicom_review", map[string]any{"collection": "docs", "key": regLater, "mask": regLater + "/masks/none"}); err == nil {
		t.Error("a mask that is not there was reviewed")
	}
}

// What is known about a measurement stays, once.
func TestShortReferences(t *testing.T) {
	study := map[string]any{"id": "one", "citation": map[string]any{"authors": "Smith A", "doi": "10.1/x"}, "population": map[string]any{"n": 5.0, "country": "Poland"}}
	answer := map[string]any{"parts": []any{map[string]any{"references": []any{map[string]any{
		"measurement": map[string]any{"name": "muscleCm2", "value": map[string]any{"value": 9.0, "lowerBound": true, "uncertainty": map[string]any{"low": 8.0, "high": 10.0}}},
		"agreement":   map[string]any{"studies": 2.0}, "statement": "S", "results": []any{map[string]any{"entryId": "e", "applicable": true, "unit": "cm²", "study": study}},
	}}}, map[string]any{"references": []any{}}}}
	shortenDicom(answer, false)
	short := answer["parts"].([]any)[0].(map[string]any)["references"].(map[string]any)
	m := short["measurements"].([]any)[0].(map[string]any)
	if m["low"] != 8.0 || m["lowerBound"] != true || m["agreement"] == nil || short["statement"] != "S" || m["results"].([]any)[0].(map[string]any)["study"] != "one" ||
		!strings.Contains(short["studies"].(map[string]any)["one"].(map[string]any)["citation"].(string), "Smith A") {
		t.Errorf("%+v", short)
	}
}
