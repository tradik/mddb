package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
	json "mddb/internal/jsonx"
	"mddb/internal/stats"
)

// outputTrunk stores the drawn trunks for the calls that check the output
// schemas, and opens the module without authentication for one call.
func outputTrunk(t *testing.T, s *Server) func() {
	t.Helper()
	features, config := s.Features, s.Dicom
	switchModules(t, s, FeatureDicom)
	s.Dicom.AllowNoAuth, s.Dicom.McpIdentifiers = true, true
	undo := func() { s.Features, s.Dicom = features, config }
	if _, err := s.loadDocByRef("docs", trunkPlain, dicomDocumentLang); err != nil {
		trunkScans(t, s)
		drawnTrunk{fat: 25, calcium: true, plain: true}.store(t, s, trunkPlain, "2025-06-10", "S7")
		trunkStudy(t, s, trunkPlain, "2025-06-10", "S7", "90")
		// A last date that nobody measured.
		drawnTrunk{fat: 25, plain: true}.store(t, s, "dicom/76/1", "2026-01-08", "S7")
		trunkStudy(t, s, "dicom/76/1", "2026-01-08", "S7", "90")
	}
	for _, key := range []string{trunkBefore, trunkAfter, trunkPlain} {
		if _, err := s.dicomSpine(t.Context(), &dicomSpineRequest{dicomAnalysisTarget: dicomAnalysisTarget{"docs", key}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.dicomAorta(t.Context(), &dicomAortaRequest{dicomAnalysisTarget: dicomAnalysisTarget{"docs", key}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.dicomBody(t.Context(), &dicomBodyRequest{dicomAnalysisTarget: dicomAnalysisTarget{"docs", key}}); err != nil {
			t.Fatal(err)
		}
	}
	return undo
}

func outputTrunkCases() map[string][]outputCase {
	one := func(name, key string) outputCase {
		return outputCase{name: name, args: map[string]any{"collection": "docs", "key": key, "full": true}, prepare: outputTrunk}
	}
	pair := func(name, after string) outputCase {
		return outputCase{name: name, args: map[string]any{"collection": "docs", "beforeKey": trunkBefore, "afterKey": after, "full": true}, prepare: outputTrunk}
	}
	cases := map[string][]outputCase{
		"dicom_report": {
			{name: "analyses", args: map[string]any{"collection": "docs", "study": "dicom/72", "deidentify": false}, prepare: outputTrunk},
			{name: "analyses over time", args: map[string]any{"collection": "docs", "study": "dicom/76", "deidentify": false}, prepare: outputTrunk},
		},
	}
	for _, tool := range []string{"dicom_spine", "dicom_aorta", "dicom_body"} {
		cases[tool] = []outputCase{one("contrast agent", trunkAfter), one("plain", trunkPlain)}
		cases[tool+"_compare"] = []outputCase{pair("contrast agent", trunkAfter), pair("plain", trunkPlain)}
	}
	return cases
}

func anaTool(t *testing.T, s *Server, tool string, args map[string]any) map[string]any {
	t.Helper()
	args["collection"] = "docs"
	res, _ := mcpCallAs(s, &JWTClaims{Username: "alice"}, tool, args)["result"].(map[string]any)
	got, _ := res["structuredContent"].(map[string]any)
	if res["isError"] == true || got == nil {
		t.Fatalf("%s: %v", tool, res)
	}
	return got
}

// A tool answers in short, and never says who the patient is.
func TestDicomAnalysisToolsAnswerInShort(t *testing.T) {
	s := trunkServer(t)
	size := func(v any) int {
		data, _ := json.Marshal(v)
		return len(data)
	}
	for _, kind := range []string{"spine", "aorta", "body"} {
		for _, key := range []string{trunkBefore, trunkAfter} {
			short := anaTool(t, s, "dicom_"+kind, map[string]any{"key": key})
			full := anaTool(t, s, "dicom_"+kind, map[string]any{"key": key, "full": true})
			if short["full"] != nil || full["full"] == nil || short["disclaimer"] != dicomAnalysisDisclaimer || size(short) > 12<<10 || size(full) < 2*size(short) {
				t.Errorf("%s: %d bytes in short, %d in full", kind, size(short), size(full))
			}
			if short["stated"] != nil || strings.Contains(string(mustJSON(full)), "weightKg") {
				t.Errorf("%s says how heavy the patient is", kind)
			}
		}
		got := anaTool(t, s, "dicom_"+kind+"_compare", map[string]any{"beforeKey": trunkBefore, "afterKey": trunkAfter})
		if changes, _ := got["comparison"].(map[string]any)["changesToReview"].([]any); len(changes) == 0 || size(got) > 12<<10 || got["beforeDate"] != "2024-01-10" {
			t.Errorf("%s: %d bytes, %d changes", kind, size(got), len(changes))
		}
		full := anaTool(t, s, "dicom_"+kind+"_compare", map[string]any{"beforeKey": trunkBefore, "afterKey": trunkAfter, "full": true})
		if full["full"] == nil || strings.Contains(strings.ToLower(string(mustJSON(full))), "weight") {
			t.Errorf("%s: the whole comparison: %v", kind, full["full"])
		}
	}
	s.Dicom.McpIdentifiers = true
	if stated, _ := anaTool(t, s, "dicom_body", map[string]any{"key": trunkBefore})["stated"].(map[string]any); stated["weightKg"] == nil {
		t.Errorf("identifiers are allowed: %v", stated)
	}
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

// A refusal of a tool carries the status and the reason, and no tool stores a mask.
func TestDicomAnalysisToolsRefuse(t *testing.T) {
	s := trunkServer(t)
	for _, tool := range mcpDicomAnalysisTools() {
		args := map[string]any{"collection": "docs", "key": "dicom/none/1", "beforeKey": "dicom/none/1", "afterKey": trunkAfter}
		res, _ := mcpCallAs(s, &JWTClaims{Username: "alice"}, tool.Name, args)["result"].(map[string]any)
		if got, _ := res["structuredContent"].(map[string]any); res["isError"] != true || got["status"] != http.StatusNotFound {
			t.Errorf("%s: %v", tool.Name, res)
		}
		if _, ok := tool.InputSchema["properties"].(map[string]any)["storeMasks"]; ok {
			t.Errorf("%s takes storeMasks and says that it only reads", tool.Name)
		}
	}
}

func TestIntervalError(t *testing.T) {
	even := intervalError(10, &measured.Interval{Low: 8, High: 12, Sources: []measured.Source{{Basis: "a", Minus: 1, Plus: 2}}})
	if !reflect.DeepEqual(even, &stats.Uncertainty{PlusMinus: 2, Basis: []stats.Term{{Source: "a", PlusMinus: 2}}}) {
		t.Errorf("%+v", even)
	}
	high := intervalError(10, &measured.Interval{Low: 9, High: 13})
	if high.PlusMinus != 3 || *high.Interval != (stats.Interval{Low: 9, High: 13}) || high.Bias != stats.BiasLow {
		t.Errorf("%+v", high)
	}
	if low := intervalError(10, &measured.Interval{Low: 6, High: 11}); low.PlusMinus != 4 || low.Interval == nil || low.Bias != "" {
		t.Errorf("%+v", low)
	}
}
