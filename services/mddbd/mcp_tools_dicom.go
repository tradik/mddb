package main

import (
	"context"
	"errors"
	"net/http"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/volume"
)

// The imaging toolset (module dicom): the read endpoints under /v1/dicom as
// tools. Arguments have the names of the REST parameters and decode into the
// same requests, which run through the same functions.

// dicomMCPImageMaxSize is the largest side of an image in a tool result. The
// PNG of a noisy image is as large as its pixels, and base64 adds a third:
// this is the size that still fits in a message
// (TestDicomImageFitsAnMCPMessage).
const dicomMCPImageMaxSize = 1536

// dicomMaskMeaning keeps a client from taking a mask for more than it is.
const dicomMaskMeaning = "A mask is a region the server found, one grown from a caller's seed or an imported one: a candidate for review."

// mcpDicomTools are the tools of the toolset.
func mcpDicomTools() []MCPTool {
	collection := mcpProp("string", "Collection that holds the imported studies")
	series := mcpProp("string", "Series key from dicom_timeline")
	mask := mcpProp("string", "Key of a mask of this series, from dicom_timeline")
	rows := mcpDicomRange("Rows", volume.MaxDimension)
	columns := mcpDicomRange("Columns", volume.MaxDimension)
	slices := mcpDicomRange("Slices", volume.MaxSlices)
	box := map[string]interface{}{"type": "object", "description": "Part of every slice, in pixels of the source image; default all",
		"properties": map[string]interface{}{"rows": rows, "columns": columns}}
	intervals := map[string]interface{}{"type": "array", "maxItems": dicomMaxIntervals,
		"description": "Value ranges to count, each min <= value < max; default seven HU ranges",
		"items": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"min": map[string]interface{}{"type": "number"}, "max": map[string]interface{}{"type": "number"},
		}, "required": []string{"min", "max"}}}
	return []MCPTool{
		{
			Name: "dicom_timeline",
			Description: "List one subject's CT and X-ray studies by date, oldest first, with their series, technical data and " +
				"findings and masks. Start here: the other imaging tools take the series keys it returns.",
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": collection,
				"subjectId":  mcpProp("string", "The subject's ID"),
				"bodyPart":   mcpProp("string", "Only studies of this body part, as stored"),
				"modality":   mcpProp("string", "Only this modality, e.g. CT, DX or CR"),
			}, "collection", "subjectId"),
		},
		{
			Name: "dicom_image",
			Description: "Look at one slice of a series, or with plane at a coronal or sagittal image through all slices: a PNG image, " +
				"with a text saying what it shows. With mask, its outline is drawn on the image. " + dicomMaskMeaning + " Images that the source marks as containing " +
				"burned-in text or a recognizable person may be refused.",
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": collection,
				"key":        series,
				"plane": map[string]interface{}{"type": "string", "enum": []string{dicomAxial, dicomCoronal, dicomSagittal},
					"description": "Plane of the image (default axial, the stored slices); the others need regular axial slices"},
				"index": map[string]interface{}{"type": "integer", "minimum": 0, "maximum": volume.MaxDimension - 1,
					"description": "Image in that plane, counted from 0 (default 0): slice for axial, row for coronal and column for sagittal, the reverse for a patient lying on the side"},
				"center": mcpProp("number", "Window center, together with width; default the window of the series"),
				"width":  map[string]interface{}{"type": "number", "minimum": 1, "description": "Window width"},
				"maxSize": map[string]interface{}{"type": "integer", "minimum": dicomImageMinSize, "maximum": dicomMCPImageMaxSize,
					"description": "Longest side in pixels (default 1024); a smaller image is not enlarged"},
				"mask": mask,
			}, "collection", "key"),
		},
		{
			Name: "dicom_measure",
			Description: "Measure the values of a series or a part of it: minimum, maximum, mean, percentiles, histogram, and " +
				"voxel count and volume in mm³ per value range. With mask, only the voxels of that mask. " + dicomMaskMeaning,
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": collection, "key": series, "slices": slices, "box": box, "mask": mask, "intervals": intervals,
			}, "collection", "key"),
		},
		{
			Name: "dicom_compare",
			Description: "Compare one subject's series across dates: per date the values, the change against the previous date and " +
				"the baseline, what limits the comparison, and candidates for human review. Give subjectId, bodyPart and " +
				"modality, or series. With label, the masks of that label are compared: volume, mean value and shares of the value " +
				"ranges. " + dicomMaskMeaning,
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": collection,
				"subjectId":  mcpProp("string", "The subject's ID"),
				"bodyPart":   mcpProp("string", "Body part, as stored"),
				"modality":   mcpProp("string", "Modality, e.g. CT"),
				"series": map[string]interface{}{"type": "array", "minItems": 2, "maxItems": dicomMaxComparedSeries,
					"items": map[string]interface{}{"type": "string"}, "description": "Series keys, instead of the subject"},
				"label":     mcpProp("string", "Compare the masks with exactly this label, one per series, instead of whole series; not with regions"),
				"baseline":  mcpProp("string", "Series key or study date (YYYY-MM-DD) to compare against; default the first usable one"),
				"intervals": intervals,
				"regions": map[string]interface{}{"type": "array", "maxItems": dicomMaxComparedSeries,
					"description": "Measure only a part of single series; the studies are not aligned, so give each its own",
					"items":       mcpObjectSchema(map[string]interface{}{"key": series, "slices": slices, "box": box}, "key")},
				"minChangePercent": map[string]interface{}{"type": "number", "exclusiveMinimum": 0, "maximum": dicomMaxChangePercent,
					"description": "Change that makes a candidate while the history is short (default 20)"},
			}, "collection"),
		},
	}
}

// mcpProp is a property schema of one type.
func mcpProp(typeName, description string) map[string]interface{} {
	return map[string]interface{}{"type": typeName, "description": description}
}

// mcpObjectSchema is an object schema with required properties.
func mcpObjectSchema(props map[string]interface{}, required ...string) map[string]interface{} {
	return map[string]interface{}{"type": "object", "properties": props, "required": required}
}

func mcpDicomRange(what string, size int) map[string]interface{} {
	schema := mcpObjectSchema(map[string]interface{}{
		"start": map[string]interface{}{"type": "integer", "minimum": 0, "maximum": size - 1},
		"end":   map[string]interface{}{"type": "integer", "minimum": 1, "maximum": size},
	}, "start", "end")
	schema["description"] = what + " start <= i < end, counted from 0; default all"
	return schema
}

// callDicomTool decodes the arguments into req and runs the endpoint's
// function on the in-process server. The call is recorded in the audit log.
func callDicomTool[Req dicomRequest, Resp any](ctx context.Context, s *MCPToolServer, args map[string]interface{}, req Req,
	run func(*Server, context.Context, Req) (Resp, error)) (resp Resp, err error) {
	dc, isDirect := s.client.(*DirectClient)
	if !isDirect || dc.server == nil {
		return resp, errors.New("imaging tools require direct (in-process) MCP mode")
	}
	ctx, note := withDicomSubjectNote(ctx)
	defer func() { dc.server.auditDicomTool(ctx, req.action(), req.collectionName(), note.subject(), err) }()
	data, _ := json.Marshal(args)
	if err := json.Unmarshal(data, req); err != nil {
		return resp, dicomInvalid("the arguments do not match the tool's input schema")
	}
	return runDicom(ctx, dc.server, req, func(ctx context.Context, req Req) (Resp, error) { return run(dc.server, ctx, req) })
}

// dicomToolJSON is the answer of a tool that returns data.
func dicomToolJSON[Resp any](resp Resp, err error) (string, error) {
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(resp)
	return string(data), err
}

func (s *MCPToolServer) toolDicomTimeline(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomTimelineResponse](callDicomTool(ctx, s, args, &dicomTimelineRequest{}, (*Server).dicomTimeline))
}

func (s *MCPToolServer) toolDicomMeasure(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomMeasureResponse](callDicomTool(ctx, s, args, &dicomMeasureRequest{}, (*Server).dicomMeasure))
}

func (s *MCPToolServer) toolDicomCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*imgcompare.Result](callDicomTool(ctx, s, args, &dicomCompareRequest{}, (*Server).dicomCompare))
}

// dicomToolImageRequest is an image request under the tool's smaller limit.
type dicomToolImageRequest struct{ dicomImageRequest }

func (q *dicomToolImageRequest) validate() error {
	if q.MaxSize > dicomMCPImageMaxSize {
		return dicomInvalid("maxSize must be %d to %d", dicomImageMinSize, dicomMCPImageMaxSize)
	}
	return q.dicomImageRequest.validate()
}

func (s *MCPToolServer) toolDicomImage(ctx context.Context, args map[string]interface{}) (string, error) {
	return callDicomTool(ctx, s, args, &dicomToolImageRequest{}, (*Server).dicomToolImage)
}

// dicomToolImage draws the slice, applies the policy, attaches the
// PNG and returns the text that goes with it.
func (s *Server) dicomToolImage(ctx context.Context, req *dicomToolImageRequest) (string, error) {
	res, err := s.dicomImage(ctx, &req.dicomImageRequest)
	if err != nil {
		return "", err
	}
	return s.attachDicomImage(ctx, res)
}

func (s *Server) attachDicomImage(ctx context.Context, res *dicomImageResult) (string, error) {
	decision := s.Dicom.BurnedIn.decide(res.Info.BurnedIn)
	if err := s.Dicom.BurnedIn.checkRecognizable(res.RecognizableDeclared); err != nil {
		return "", err
	}
	if decision.Refused {
		return "", dicomErrorf(http.StatusForbidden, "%s The server does not give such images to MCP clients (%s).",
			decision.Warning, dicomBurnedInEnv)
	}
	data, err := encodeDicomPNG(res.Image)
	if err != nil {
		return "", err
	}
	if err := attachMCPImage(ctx, "image/png", data); err != nil {
		return "", err
	}
	res.Info.BurnedIn = decision.State
	return dicomToolJSON(struct {
		dicomImageInfo

		Warning string `json:"warning,omitempty"`
	}{res.Info, joinDicomWarnings(decision.Warning, recognizableWarning(res.Info.Recognizable))}, nil)
}
