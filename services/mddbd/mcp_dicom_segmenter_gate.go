package main

import (
	"context"
	"maps"
	"net/http"
)

// A run sends pixels off the server, which must not hang on what the description
// of a tool asks of a language model. So the operator has to allow it to MCP
// clients (MDDB_DICOM_MCP_SEGMENTER). Until then they get neither the tool nor the
// argument prefer. Describing the model, following a job and ending one stay.

var errDicomMcpSegmenter = dicomReasonError(http.StatusForbidden, "mcpOff",
	"MCP clients may not use the segmentation model on this server: %s=true allows it", dicomMcpSegmenterEnv)

const dicomSegmenterRunToolName = "dicom_segmenter_run"

// mayUseSegmenter refuses an MCP call that wants the model while that is off.
func (s *Server) mayUseSegmenter(wanted bool) error {
	if wanted && !s.Dicom.McpSegmenter {
		return errDicomMcpSegmenter
	}
	return nil
}

// withoutSegmenter is a tool as clients see it; shown is false for one they may not
// call. name is the built-in tool behind it.
func (s *Server) withoutSegmenter(name string, tool MCPTool) (seen MCPTool, shown bool) {
	if s.Dicom.McpSegmenter {
		return tool, true
	}
	switch name {
	case dicomSegmenterRunToolName:
		return tool, false
	case "dicom_segment", "dicom_organs":
		if properties, ok := tool.InputSchema["properties"].(map[string]interface{}); ok {
			properties = maps.Clone(properties)
			delete(properties, "prefer")
			tool.InputSchema = maps.Clone(tool.InputSchema)
			tool.InputSchema["properties"] = properties
		}
	}
	return tool, true
}

// segmentForMCP and organsForMCP are the two functions that take prefer.
func (s *Server) segmentForMCP(ctx context.Context, q *dicomSegmentRequest) (*dicomMaskAnswer, error) {
	if err := s.mayUseSegmenter(q.Prefer == dicomSourceSegmenter); err != nil {
		return nil, err
	}
	return s.dicomSegment(ctx, q)
}

func (s *Server) organsForMCP(ctx context.Context, q *dicomOrgansRequest) (*dicomOrgansAnswer, error) {
	if err := s.mayUseSegmenter(q.Prefer == dicomSourceSegmenter); err != nil {
		return nil, err
	}
	return s.dicomOrgans(ctx, q)
}
