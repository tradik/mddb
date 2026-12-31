package main

import (
	"context"
	"fmt"
	"image"
	"net/http"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/mesh"
	"mddb/internal/register"

	"gopkg.in/yaml.v3"
)

func TestDicomImageToolAppliesTheBurnedInPolicy(t *testing.T) {
	s := &Server{Dicom: defaultDicomConfig()}
	call := func(policy dicomBurnedInPolicy, state string) (map[string]any, error) {
		s.Dicom.BurnedIn = policy
		ctx, images := withMCPImages(context.Background())
		text, err := s.attachDicomImage(ctx, testDicomImage(state))
		if err != nil {
			if len(images.images) != 0 {
				t.Errorf("%s on %s: refused, and the image is attached", policy, state)
			}
			return nil, err
		}
		content := images.addTo(mcpToolResult("dicom_image", text))["content"].([]map[string]any)
		if len(content) != 2 || content[1]["mimeType"] != "image/png" {
			t.Errorf("%s on %s: content %v", policy, state, content)
		}
		var info map[string]any
		if err := json.Unmarshal([]byte(text), &info); err != nil {
			t.Fatal(err)
		}
		return info, nil
	}
	for _, refused := range [][2]string{{"flagged", "yes"}, {"strict", "yes"}, {"strict", "unknown"}} {
		_, err := call(dicomBurnedInPolicy(refused[0]), refused[1])
		if detail := dicomErrorDetail(err); detail["status"] != http.StatusForbidden || !strings.Contains(err.Error(), "MDDB_DICOM_BURNED_IN") {
			t.Errorf("%v: %v", refused, err)
		}
	}
	info, err := call(dicomBurnedInFlagged, "not stated")
	if err != nil || info["burnedIn"] != "unknown" || info["warning"] != dicomBurnedInUnknownWarning || info["index"] != 3.0 || info["windowWidth"] != 400.0 {
		t.Errorf("unknown under flagged: %v %v", info, err)
	}
	if info, err = call(dicomBurnedInAllow, "yes"); err != nil || info["burnedIn"] != "yes" || info["warning"] != nil {
		t.Errorf("yes under allow: %v %v", info, err)
	}
	empty := testDicomImage("no")
	empty.Image = image.NewGray(image.Rect(0, 0, 0, 0))
	if _, err := s.attachDicomImage(context.Background(), empty); err == nil {
		t.Error("an empty image was attached")
	}
	if _, err := s.attachDicomImage(context.Background(), testDicomImage("no")); err == nil {
		t.Error("attached to a call that takes no image")
	}
}

func TestDicomToolsCheckTheirArguments(t *testing.T) {
	s := dicomTestServer(t)
	ts := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRead}
	ctx := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "alice"})
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"dicom_timeline", map[string]any{"collection": "docs"}, "missing subjectId"},
		{"dicom_measure", map[string]any{"collection": "docs"}, "missing key"},
		{"dicom_measure", map[string]any{"collection": "docs", "key": 5}, "do not match the tool's input schema"},
		{"dicom_compare", map[string]any{"collection": "docs", "series": []any{"a"}}, "2 to 64 keys"},
		{"dicom_image", map[string]any{"collection": "docs", "key": "k", "maxSize": 1537}, "maxSize must be 16 to 1536"},
		{"dicom_image", map[string]any{"collection": "docs", "key": "k", "index": -1}, "index must be"},
	} {
		_, err := ts.mcpCallTool(ctx, c.tool, c.args)
		wantDicomRefusal(t, c.tool, err, c.want)
	}
	remote := &MCPToolServer{client: covBNewAllErr(), globalMode: ModeRW}
	if _, err := remote.mcpCallTool(ctx, "dicom_timeline", dicomToolArgs["dicom_timeline"]); err == nil || !strings.Contains(err.Error(), "in-process") {
		t.Errorf("another client: %v", err)
	}
	if text, err := dicomToolJSON(map[string]int{"a": 1}, nil); err != nil || text != `{"a":1}` {
		t.Errorf("%s %v", text, err)
	}
}

// The tools take the names the REST requests take.
func TestDicomToolSchemasMatchTheRequests(t *testing.T) {
	requests := map[string]any{
		"dicom_timeline": dicomTimelineRequest{}, "dicom_image": dicomImageRequest{},
		"dicom_measure": dicomMeasureRequest{}, "dicom_compare": dicomCompareRequest{},
		"dicom_organs":  dicomOrgansRequest{},
		"dicom_segment": dicomSegmentRequest{}, "dicom_segmenter": dicomSegmenterRequest{}, "dicom_segmenter_run": dicomSegmenterRunTool{},
		"dicom_segmenter_job": dicomSegmenterJobRequest{}, "dicom_segmenter_cancel": dicomSegmenterCancelRequest{}, "dicom_review": dicomReviewRequest{},
		"dicom_report": dicomReportRequest{},
		"dicom_spine":  dicomSpineToolRequest{}, "dicom_spine_compare": dicomSpineCompareToolRequest{},
		"dicom_aorta": dicomAortaToolRequest{}, "dicom_aorta_compare": dicomAortaCompareToolRequest{},
		"dicom_body": dicomBodyToolRequest{}, "dicom_body_compare": dicomBodyCompareToolRequest{},
		"dicom_wall": dicomWallToolRequest{}, "dicom_wall_compare": dicomWallCompareToolRequest{},
		"dicom_bowel": dicomBowelToolRequest{}, "dicom_bowel_compare": dicomBowelCompareToolRequest{},
		"dicom_vessels": dicomVesselsToolRequest{}, "dicom_vessels_compare": dicomVesselsCompareToolRequest{},
		"dicom_appendix": dicomAppendixToolRequest{}, "dicom_appendix_compare": dicomAppendixCompareToolRequest{},
		"dicom_entheses": dicomEnthesesToolRequest{}, "dicom_entheses_compare": dicomEnthesesCompareToolRequest{},
		"dicom_history": dicomHistoryRequest{}, "dicom_hypotheses": dicomHypothesesAsk{},
	}
	for _, tool := range append(append(mcpDicomTools(), mcpDicomReviewTool(), mcpDicomReportTool(), mcpDicomSegmentTool(), mcpDicomOrgansTool()), append(append(mcpDicomAnalysisTools(), mcpDicomSegmenterTools()...), mcpDicomHistoryTools()...)...) {
		var names []string
		for name := range tool.InputSchema["properties"].(map[string]any) {
			names = append(names, name)
		}
		fields := jsonFields(reflect.TypeOf(requests[tool.Name]))
		sort.Strings(names)
		sort.Strings(fields)
		if !reflect.DeepEqual(names, fields) {
			t.Errorf("%s: schema %v, request %v", tool.Name, names, fields)
		}
	}
}

// typeMismatches compares a schema with the JSON a Go type marshals to, in
// both directions, down to the leaves.
func typeMismatches(path string, schema map[string]any, t reflect.Type) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if text, _ := schema["description"].(string); schema["type"] == "object" && schema["properties"] == nil && text != "" && t.Kind() != reflect.Map {
		return nil // what a tool shortens, which the description lists
	}
	if t == reflect.TypeFor[dicomReferenceChoice]() && schema["type"] == nil {
		return nil // true, false or ids
	}
	kinds := map[reflect.Kind]string{reflect.String: "string", reflect.Bool: "boolean", reflect.Int: "integer", reflect.Int64: "integer",
		reflect.Float64: "number", reflect.Struct: "object", reflect.Slice: "array", reflect.Array: "array", reflect.Map: "object"}
	if t == reflect.TypeFor[[]byte]() {
		kinds[reflect.Slice] = "string" // base64
	}
	if or, ok := schema["type"].([]string); ok && or[1] == "null" {
		schema = outWith(schema, map[string]any{"type": or[0]})
	}
	if schema["type"] != kinds[t.Kind()] {
		return []string{fmt.Sprintf("%s: schema %v, Go %s", path, schema["type"], t)}
	}
	if t == reflect.TypeFor[[]byte]() {
		return nil
	}
	switch t.Kind() {
	case reflect.Map:
		// Errors by the names of the values, taken for the error of one value.
		if props, _ := schema["properties"].(map[string]any); props["plusMinus"] != nil {
			return []string{path + ": schema has one error, Go " + t.String()}
		}
	case reflect.Slice, reflect.Array:
		return typeMismatches(path+"[]", schema["items"].(map[string]any), t.Elem())
	case reflect.Struct:
		props, _ := schema["properties"].(map[string]any)
		fields := typesInJSON(t)
		var out []string
		for name, field := range fields {
			if props[name] == nil {
				out = append(out, path+"."+name+": not in the schema")
				continue
			}
			out = append(out, typeMismatches(path+"."+name, props[name].(map[string]any), field)...)
		}
		for name := range props {
			if fields[name] == nil {
				out = append(out, path+"."+name+": not in the Go type")
			}
		}
		return out
	}
	return nil
}

// dicomNeverSent are parts of shared types that the tools leave empty.
var dicomNeverSent = []string{
	"dicom_review.novelty.grid.scores: not in the schema",
	"dicom_review.focusHistory[].dates[].focus.maskKey: not in the schema",
	"dicom_review.focusHistory[].dates[].focus.stoneFacts: not in the schema",
	"dicom_review.focusHistory[].dates[].focus.stoneFactsReason: not in the schema",
	"dicom_review.focusHistory[].dates[].place.tissue.blocks: not in the schema",
	"dicom_review.focusHistory[].dates[].place.tissue.meanCi95: not in the schema",
	"dicom_review.focusHistory[].dates[].place.deviationFromOrgan.surroundMeanHu: not in the schema",
	"dicom_review.focusHistory[].dates[].place.deviationFromOrgan.cnr: not in the schema",
	"dicom_report.wall.references: not in the schema",
	"dicom_report.bowel.references: not in the schema",
	"dicom_report.vessels.references: not in the schema",
	"dicom_report.appendix.references: not in the schema",
	"dicom_report.entheses.references: not in the schema",
	"dicom_history.entries[].event.note: not in the schema",
	"dicom_history.entries[].event.conclusion: not in the schema",
	"dicom_history.entries[].event.attachments: not in the schema",
	"dicom_body.stated.facts[].answer: not in the schema",
	"dicom_body.stated.facts[].year: not in the schema",
	"dicom_body.stated.facts[].statedInFiles.answer: not in the schema",
	"dicom_history.entries[].event.items[].text: not in the schema",
	"dicom_history.entries[].event.items[].rangeText: not in the schema",
	"dicom_report.entered[].note: not in the schema",
	"dicom_report.entered[].conclusion: not in the schema",
	"dicom_report.entered[].items[].text: not in the schema",
	"dicom_report.entered[].items[].rangeText: not in the schema",
	"dicom_report.hypotheses[].result.factors[].studies[].rates[].lowPercent: not in the schema",
	"dicom_report.hypotheses[].result.factors[].studies[].rates[].highPercent: not in the schema",
	"dicom_hypotheses.evidence.displacementMm.lowerBound: not in the schema",
	"dicom_hypotheses.result.factors[].studies[].rates[].lowPercent: not in the schema",
	"dicom_hypotheses.result.factors[].studies[].rates[].highPercent: not in the schema",
	"dicom_review.focusHistory[].dates[].focus.referenceMm: not in the schema",
}

func TestDicomSchemasMatchTheAnswerTypes(t *testing.T) {
	for tool, answer := range map[string]any{
		"dicom_timeline": dicomTimelineResponse{}, "dicom_measure": dicomMeasureResponse{}, "dicom_compare": imgcompare.Result{},
		"dicom_organs":  dicomOrgansAnswer{},
		"dicom_segment": dicomMaskAnswer{}, "dicom_segmenter": dicomSegmenterStatus{}, "dicom_segmenter_run": dicomSegmenterJobState{},
		"dicom_segmenter_job": dicomSegmenterJobState{}, "dicom_segmenter_cancel": dicomSegmenterJobState{}, "dicom_review": dicomReviewAnswer{},
		"dicom_report": dicomReport{}, "dicom_spine": dicomSpineToolAnswer{}, "dicom_aorta": dicomAortaToolAnswer{},
		"dicom_body": dicomBodyToolAnswer{}, "dicom_spine_compare": dicomSpineToolComparison{},
		"dicom_aorta_compare": dicomAortaToolComparison{}, "dicom_body_compare": dicomBodyToolComparison{},
		"dicom_wall": dicomWallToolAnswer{}, "dicom_wall_compare": dicomWallToolComparison{},
		"dicom_bowel": dicomBowelToolAnswer{}, "dicom_bowel_compare": dicomBowelToolComparison{},
		"dicom_vessels": dicomVesselsToolAnswer{}, "dicom_vessels_compare": dicomVesselsToolComparison{},
		"dicom_appendix": dicomAppendixToolAnswer{}, "dicom_appendix_compare": dicomAppendixToolComparison{},
		"dicom_entheses": dicomEnthesesToolAnswer{}, "dicom_entheses_compare": dicomEnthesesToolComparison{},
		"dicom_history": dicomPatientHistory{}, "dicom_hypotheses": dicomHypothesesAnswer{},
	} {
		bad := typeMismatches(tool, mcpToolOutputSchemas[tool], reflect.TypeOf(answer))
		bad = slices.DeleteFunc(bad, func(s string) bool { return slices.Contains(dicomNeverSent, s) })
		if len(bad) > 0 {
			t.Errorf("%s:\n  %s", tool, strings.Join(bad, "\n  "))
		}
	}
	bad := typeMismatches("$", outObject(outProps{"min": outType("string"), "extra": outType("string")}), reflect.TypeOf(imgcompare.Interval{}))
	if len(bad) != 3 {
		t.Errorf("the comparison misses a difference: %v", bad)
	}
}

// expandSpecSchema follows the references of a schema down to its leaves.
func expandSpecSchema(all, schema map[string]any) map[string]any {
	if ref, ok := schema["$ref"].(string); ok {
		schema = all[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	// A reference with a description or that may be null.
	if parts, ok := schema["allOf"].([]any); ok && len(parts) == 1 {
		return expandSpecSchema(all, parts[0].(map[string]any))
	}
	out := map[string]any{"type": schema["type"]}
	if items, ok := schema["items"].(map[string]any); ok {
		out["items"] = expandSpecSchema(all, items)
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		expanded := map[string]any{}
		for name, prop := range props {
			expanded[name] = expandSpecSchema(all, prop.(map[string]any))
		}
		out["properties"] = expanded
	}
	return out
}

// Clients of the REST routes work from docs/openapi.yaml.
func TestDicomOpenAPIMatchesTheGoTypes(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	all := spec.Components.Schemas
	for name, v := range map[string]any{
		"DicomTimeline": dicomTimelineResponse{}, "DicomMeasurement": dicomMeasureResponse{}, "DicomComparison": imgcompare.Result{},
		"DicomMeasureRequest": dicomMeasureRequest{}, "DicomCompareRequest": dicomCompareRequest{}, "DicomSurfaceExtras": mesh.Extras{},
		"DicomSegmenterStatus": dicomSegmenterStatus{}, "DicomSegmenterRunRequest": dicomSegmenterRunRequest{}, "DicomSegmenterJob": dicomSegmenterJobState{},
		"DicomSegmenterCancelRequest": dicomSegmenterCancelRequest{}, "DicomMaskCurrentRequest": dicomMaskCurrentRequest{}, "DicomMaskCurrent": dicomMaskCurrentAnswer{},
		"DicomSegmentRequest": dicomSegmentRequest{}, "DicomMask": dicomMaskAnswer{}, "DicomMaskImport": dicomMaskImportResponse{},
		"DicomDescribeRequest": dicomDescribeRequest{}, "DicomReviewRequest": dicomReviewRequest{}, "DicomReview": dicomReviewAnswer{},
		"DicomRegistration": register.Report{}, "DicomReport": dicomReport{}, "DicomExplainRequest": dicomExplainRequest{},
		"DicomApproveRequest": dicomApproveRequest{}, "DicomExplanation": dicomExplanation{},
		"DicomSpineRequest": dicomSpineRequest{}, "DicomSpineAnswer": dicomSpineAnswer{}, "DicomSpineCompareRequest": dicomSpineCompareRequest{},
		"DicomSpineComparisonAnswer": dicomSpineComparison{}, "DicomAortaRequest": dicomAortaRequest{}, "DicomAortaAnswer": dicomAortaAnswer{},
		"DicomAortaCompareRequest": dicomAortaCompareRequest{}, "DicomAortaComparisonAnswer": dicomAortaComparison{},
		"DicomBodyRequest": dicomBodyRequest{}, "DicomBodyAnswer": dicomBodyAnswer{}, "DicomBodyCompareRequest": dicomBodyCompareRequest{},
		"DicomWallRequest": dicomWallRequest{}, "DicomWallAnswer": dicomWallAnswer{}, "DicomWallCompareRequest": dicomWallCompareRequest{},
		"DicomWallComparisonAnswer": dicomWallComparison{}, "DicomBowelRequest": dicomBowelRequest{}, "DicomBowelAnswer": dicomBowelAnswer{},
		"DicomBowelCompareRequest": dicomBowelCompareRequest{}, "DicomBowelComparisonAnswer": dicomBowelComparison{},
		"DicomVesselsRequest": dicomVesselsRequest{}, "DicomVesselsAnswer": dicomVesselsAnswer{}, "DicomVesselsCompareRequest": dicomVesselsCompareRequest{},
		"DicomVesselsComparisonAnswer": dicomVesselsComparison{},
		"DicomAppendixRequest":         dicomAppendixRequest{}, "DicomAppendixAnswer": dicomAppendixAnswer{}, "DicomAppendixCompareRequest": dicomAppendixCompareRequest{}, "DicomAppendixComparisonAnswer": dicomAppendixComparison{},
		"DicomEnthesesRequest": dicomEnthesesRequest{}, "DicomEnthesesAnswer": dicomEnthesesAnswer{}, "DicomEnthesesCompareRequest": dicomEnthesesCompareRequest{}, "DicomEnthesesComparisonAnswer": dicomEnthesesComparison{},
		"DicomBodyComparisonAnswer": dicomBodyComparison{}, "DicomEventList": dicomEventList{}, "DicomFactList": dicomFactList{}, "DicomFactsNeeded": dicomFactsNeeded{}, "DicomFactsSetRequest": dicomFactsSetRequest{}, "DicomEventAddRequest": dicomEventAddRequest{},
		"DicomEventUpdateRequest": dicomEventUpdateRequest{}, "DicomHistory": dicomPatientHistory{}, "DicomCard": dicomPatientCard{}, "DicomHypothesesRequest": dicomHypothesesRequest{},
		"DicomHypotheses": dicomHypothesesResponse{}, "DicomStoredHypotheses": dicomStoredHypotheses{}, "DicomScenarios": dicomScenarios{},
		"DicomReferenceList": dicomReferenceList{},
	} {
		schema := expandSpecSchema(all, map[string]any{"$ref": name})
		if bad := typeMismatches(name, schema, reflect.TypeOf(v)); len(bad) > 0 {
			t.Errorf("%s:\n  %s", name, strings.Join(bad, "\n  "))
		}
	}
	studies := all["DicomTimeline"].(map[string]any)["properties"].(map[string]any)["studies"].(map[string]any)
	if studies["maxItems"] != dicomTimelineMaxStudies {
		t.Errorf("maxItems %v, the server answers at most %d", studies["maxItems"], dicomTimelineMaxStudies)
	}
}
