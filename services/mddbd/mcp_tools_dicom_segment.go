package main

import (
	"context"
	"math"

	"mddb/internal/segment"
	"mddb/internal/volume"
)

// The tool dicom_segment, the one imaging tool that writes. It takes the
// arguments of POST /v1/dicom/segment and gives the same answer.

func mcpDicomSegmentTool() MCPTool {
	index := func(size int) map[string]interface{} {
		return map[string]interface{}{"type": "integer", "minimum": 0, "maximum": size - 1}
	}
	hu := func(description string) map[string]interface{} {
		return map[string]interface{}{"type": "integer", "minimum": math.MinInt16, "maximum": math.MaxInt16, "description": description}
	}
	return MCPTool{
		Name: "dicom_segment",
		Description: "Extract one structure of a CT series, for example a kidney, as a mask: grow a region from voxels you give over " +
			"connected voxels whose value lies in a range, measure its volume and values, and store it with the series. Find the " +
			"seeds with dicom_image first. The server does not recognise organs, and the result is a candidate for a person to " +
			"review. A region that leaks into its surroundings is refused with its size: narrow the range or limit the region.",
		InputSchema: mcpObjectSchema(map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"key":        mcpProp("string", "Series key from dicom_timeline"),
			"label": map[string]interface{}{"type": "string", "minLength": 1,
				"description": "What the structure is, in your words, up to 64 bytes. Use the same label on every date"},
			"name": map[string]interface{}{"type": "string", "maxLength": dicomMaxLabel,
				"description": "Makes the key of the mask; default the label. A mask with the same key is replaced"},
			"seeds": map[string]interface{}{"type": "array", "minItems": 1, "maxItems": dicomMaxSeeds,
				"description": "Voxels inside the structure, counted from 0 in the source image",
				"items": mcpObjectSchema(map[string]interface{}{
					"slice": index(volume.MaxSlices), "row": index(volume.MaxDimension), "column": index(volume.MaxDimension),
				}, "slice", "row", "column")},
			"huMin": hu("Lowest value of the structure in HU, together with huMax"),
			"huMax": hu("Highest value of the structure in HU, included"),
			"tolerance": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": math.MaxInt16,
				"description": "Instead of huMin and huMax: the mean around the seeds, plus and minus this many HU"},
			"slices": mcpDicomRange("Slices", volume.MaxSlices),
			"box": map[string]interface{}{"type": "object", "description": "Limits the region in every slice, in pixels of the source image; default all",
				"properties": map[string]interface{}{"rows": mcpDicomRange("Rows", volume.MaxDimension), "columns": mcpDicomRange("Columns", volume.MaxDimension)}},
			"openingRadius": map[string]interface{}{"type": "integer", "minimum": 0, "maximum": segment.MaxOpeningRadius,
				"description": "Cuts bridges to neighbouring tissue thinner than about twice this many voxels (default 0)"},
			"maxVoxels": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": segment.DefaultMaxVoxels,
				"description": "Refuse a region that reaches this size; default the maximum"},
		}, "collection", "key", "label", "seeds"),
	}
}

func (s *MCPToolServer) toolDicomSegment(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomMaskAnswer](callDicomTool(ctx, s, args, &dicomSegmentRequest{}, (*Server).dicomSegment))
}
