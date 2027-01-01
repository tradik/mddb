package main

import (
	"context"
	"math"

	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/volume"
)

// The tool dicom_segment, the one imaging tool that writes. It takes the
// arguments of POST /v1/dicom/segment and gives the same answer.

// mcpAsInDicomReview describes an argument that dicom_review has too.
const mcpAsInDicomReview = "As in dicom_review"

func mcpDicomSegmentTool() MCPTool {
	index := func(size int) map[string]interface{} {
		return map[string]interface{}{"type": "integer", "minimum": 0, "maximum": size - 1}
	}
	hu := func(description string) map[string]interface{} {
		return map[string]interface{}{"type": "integer", "minimum": math.MinInt16, "maximum": math.MaxInt16, "description": description}
	}
	return MCPTool{
		Name: "dicom_segment",
		Description: "Extract one structure of a CT series as a mask, measure its volume and values, and store it with the series. " +
			"With organ the server finds an organ, a muscle or a bone of an adult in a scan of the abdomen or pelvis by itself, or " +
			"refuses and says why; dicom_organs does it for all of them. With focus it takes a dense focus that dicom_review listed. For anything else give a label, seeds and a range of values: the region grows from the seeds over " +
			"connected voxels in the range. Find the seeds with dicom_image first. The result is a candidate for a person to " +
			"review. A region that leaks into its surroundings is refused with its size: narrow the range or limit the region.",
		InputSchema: mcpObjectSchema(map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"key":        mcpProp("string", "Series key from dicom_timeline"),
			"organ": map[string]interface{}{"type": "string", "enum": locate.Organs(),
				"description": "Find this organ, with no seeds, values or limits"},
			"prefer": map[string]interface{}{"type": "string", "enum": []string{dicomSourceBuiltin, dicomSourceSegmenter},
				"description": "With organ: segmenter takes the outline a connected segmentation model has already made of this series, and finds the organ on the server when there is none; fallback then says why. Default builtin. It never starts a job"},
			"focus": map[string]interface{}{"type": "object", "description": "Store this dense focus from dicom_review as a mask of its own, with no seeds, values or limits",
				"properties": map[string]interface{}{
					"mask": mcpProp("string", "The mask that was reviewed"),
					"centre": mcpObjectSchema(map[string]interface{}{
						"slice": index(volume.MaxSlices), "row": index(volume.MaxDimension), "column": index(volume.MaxDimension),
					}, "slice", "row", "column"),
					"organ":          mcpProp("string", mcpAsInDicomReview),
					"denseMinHu":     mcpProp("number", mcpAsInDicomReview),
					"denseMinVoxels": mcpProp("integer", mcpAsInDicomReview),
				}, "required": []string{"mask", "centre"}},
			"label": map[string]interface{}{"type": "string", "minLength": 1,
				"description": "What the structure is, in your words, up to 64 bytes. Use the same label on every date. Default with organ: its name; with focus: that of the organ with a number, the same number at every date"},
			"name": map[string]interface{}{"type": "string", "maxLength": dicomMaxLabel,
				"description": "Makes the key of the mask; default the label. A mask with the same key is replaced"},
			"seeds": map[string]interface{}{"type": "array", "minItems": 1, "maxItems": dicomMaxSeeds,
				"description": "Required without organ or focus: voxels inside the structure, counted from 0 in the source image",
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
		}, "collection", "key"),
	}
}

func mcpDicomOrgansTool() MCPTool {
	return MCPTool{
		Name: "dicom_organs",
		Description: "Find every organ, muscle and bone the server can find in a CT series of the abdomen or pelvis of an adult, and store a mask of each. " +
			"Every entry has a status: found, notFound, or notAssessable with the reason. notLocated names structures the server does not look for. " +
			"An organ that is not found can still be there, and nothing here says that an organ is healthy: give the reader the statuses and the reasons. " +
			"confidence is that of the algorithm and no probability. Masks that are there already are kept. This takes up to a few minutes.",
		InputSchema: mcpObjectSchema(map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"key":        mcpProp("string", "Series key from dicom_timeline"),
			"organs": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string", "enum": locate.Organs()},
				"description": "Only these; default all"},
			"prefer": map[string]interface{}{"type": "string", "enum": []string{dicomSourceBuiltin, dicomSourceSegmenter},
				"description": "As in dicom_segment"},
			"replace": mcpProp("boolean", "Make the masks again that are there already. A mask a clinician decided about is replaced too. Default false"),
		}, "collection", "key"),
	}
}

func (s *MCPToolServer) toolDicomOrgans(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomOrgansAnswer](callDicomTool(ctx, s, args, &dicomOrgansRequest{}, (*Server).organsForMCP))
}

func (s *MCPToolServer) toolDicomSegment(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomMaskAnswer](callDicomTool(ctx, s, args, &dicomSegmentRequest{}, (*Server).segmentForMCP))
}
