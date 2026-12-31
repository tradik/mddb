package main

import (
	"context"
	"fmt"
	"image"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/mesh"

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
		"dicom_segment": dicomSegmentRequest{},
	}
	for _, tool := range append(mcpDicomTools(), mcpDicomSegmentTool()) {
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
	kinds := map[reflect.Kind]string{reflect.String: "string", reflect.Bool: "boolean", reflect.Int: "integer", reflect.Int64: "integer",
		reflect.Float64: "number", reflect.Struct: "object", reflect.Slice: "array"}
	if schema["type"] != kinds[t.Kind()] {
		return []string{fmt.Sprintf("%s: schema %v, Go %s", path, schema["type"], t)}
	}
	switch t.Kind() {
	case reflect.Slice:
		return typeMismatches(path+"[]", schema["items"].(map[string]any), t.Elem())
	case reflect.Struct:
		props, _ := schema["properties"].(map[string]any)
		fields := map[string]reflect.Type{}
		for _, f := range reflect.VisibleFields(t) {
			if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" {
				fields[name] = f.Type
			}
		}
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

func TestDicomSchemasMatchTheAnswerTypes(t *testing.T) {
	for tool, answer := range map[string]any{
		"dicom_timeline": dicomTimelineResponse{}, "dicom_measure": dicomMeasureResponse{}, "dicom_compare": imgcompare.Result{},
		"dicom_segment": dicomMaskAnswer{},
	} {
		if bad := typeMismatches(tool, mcpToolOutputSchemas[tool], reflect.TypeOf(answer)); len(bad) > 0 {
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
		"DicomSegmentRequest": dicomSegmentRequest{}, "DicomMask": dicomMaskAnswer{}, "DicomMaskImport": dicomMaskImportResponse{},
		"DicomDescribeRequest": dicomDescribeRequest{},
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
