package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Without the setting an MCP client can neither start a job nor ask for the
// outline of the model, under the name of the tool or of a custom one.
func TestMCPNeedsPermissionForTheSegmenter(t *testing.T) {
	s, m := smtServer(t)
	client := NewDirectClient(s)
	custom := []MCPCustomToolConfig{{Name: "outline_all", Action: dicomSegmenterRunToolName}, {Name: "outline_one", Action: "dicom_segment"}}
	ts := &MCPToolServer{client: client, globalMode: ModeRW}
	ctx := context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
	prefers := func(tool MCPTool) bool {
		properties, _ := tool.InputSchema["properties"].(map[string]any)
		return properties["prefer"] != nil
	}
	for _, allowed := range []bool{false, true} {
		s.Dicom.McpSegmenter = allowed
		all := mcpAllTools(custom)
		listed := map[string]MCPTool{}
		for _, tool := range featureVisibleTools(client, custom, all) {
			listed[tool.Name] = tool
		}
		for _, name := range []string{dicomSegmenterRunToolName, "outline_all"} {
			if _, shown := listed[name]; shown != allowed {
				t.Errorf("%s with %v: %v", name, allowed, shown)
			}
		}
		for _, name := range []string{"dicom_segment", "dicom_organs"} {
			if prefers(listed[name]) != allowed {
				t.Errorf("%s with %v offers the wrong arguments", name, allowed)
			}
		}
		for _, name := range []string{"dicom_segmenter", "dicom_segmenter_job", "dicom_segmenter_cancel", "outline_one"} {
			if listed[name].Name == "" {
				t.Errorf("%s with %v is gone", name, allowed)
			}
		}
		rec := httptest.NewRecorder()
		s.handleEndpoints(rec, httptest.NewRequest(http.MethodGet, "/v1/endpoints", nil))
		if strings.Contains(rec.Body.String(), `"`+dicomSegmenterRunToolName+`"`) != allowed {
			t.Errorf("/v1/endpoints with %v", allowed)
		}
	}
	s.Dicom.McpSegmenter = false
	for name, args := range map[string]map[string]any{
		dicomSegmenterRunToolName: {"key": serKey},
		"dicom_segment":           {"key": serKey, "organ": "liver", "prefer": "segmenter"},
		"dicom_organs":            {"key": serKey, "prefer": "segmenter"},
	} {
		args["collection"] = "docs"
		if _, err := ts.mcpCallTool(ctx, name, args); err == nil || !strings.Contains(err.Error(), dicomMcpSegmenterEnv) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ts.mcpCallTool(ctx, "dicom_segmenter", map[string]any{"collection": "docs"}); err != nil {
		t.Error(err)
	}
	if len(m.Received()) != 0 {
		t.Error("pixels left the server")
	}
	// REST does not follow the setting.
	smtStart(t, s, smtSeries)
}
