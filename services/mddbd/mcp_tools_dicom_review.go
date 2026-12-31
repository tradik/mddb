package main

import (
	"context"

	"mddb/internal/locate"
)

// The tool dicom_review. It takes the arguments of POST /v1/dicom/review and
// gives the same answer, without the grid of scores.

func mcpDicomReviewTool() MCPTool {
	number := func(description string, low, high float64) map[string]interface{} {
		return map[string]interface{}{"type": "number", "minimum": low, "maximum": high, "description": description}
	}
	return MCPTool{
		Name: "dicom_review",
		Description: "Measure what a clinician may want to look at inside a mask of a CT series: parts whose density differs from the rest, " +
			"dense foci in a kidney, the gallbladder, the urinary bladder or the pancreas with a suggestion of what each may be, those of a kidney also with stoneFacts: size, density, distance to the skin and published rates of success of treatment, the density of the liver or the pancreas next to that of the spleen, and the changes of the same structure " +
			"between the dates of the subject. Everything listed is a candidate for a person to confirm, and the answer is no diagnosis. " +
			"Give the disclaimer and the caveats with what you report. dicom_segment with focus stores a dense focus as a mask.",
		InputSchema: mcpObjectSchema(map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"key":        mcpProp("string", "Series key from dicom_timeline"),
			"mask":       mcpProp("string", "Key of a mask of the series, from dicom_timeline or dicom_segment"),
			"reference":  mcpProp("string", "Mask of the same structure at another date: places are given in the frame of its scan too"),
			"organ": map[string]interface{}{"type": "string", "enum": append([]locate.Organ{dicomReviewOther}, locate.Organs()...),
				"description": "What the mask shows, if the server did not find it itself and its label is not the name of an organ"},
			"minZ":                   number("List parts that differ by this many robust standard deviations (default 3)", 1, 20),
			"minVolumeMl":            number("List parts of at least this volume (default 0.2)", 0.01, 1000),
			"minVolumeChangePercent": number("Flag a change of the volume between two dates from here on (default 10)", 0.1, 1000),
			"minMeanChangeHu":        number("Flag a change of the mean value from here on (default 10)", 0.1, 1000),
			"denseMinHu":             number("Lowest value of a dense focus in HU (default 130)", 50, 3000),
			"denseMinVoxels": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": dicomReviewMaxVoxels,
				"description": "Least number of voxels of a dense focus (default 2)"},
			"raisedMinZ":               number("Call the density at the place of a focus raised from this many robust standard deviations on (default 3)", 1, 20),
			"raisedMinDifferenceHu":    number("And from this difference to the tissue around it on (default 20)", 1, 1000),
			"liverMinMeanHu":           number("Suggest a low density of a liver whose mean is below this (default 40)", -100, 200),
			"liverMaxBelowSpleenHu":    number("Suggest it for a liver that is more than this below the spleen (default 10)", 0, 200),
			"liverMinPartDifferenceHu": number("Suggest it for a part of the liver this far below the others (default 10)", 1, 200),
			"references":               mcpReferences(),
			"stoneFacts":               mcpStoneFacts(),
			"novelty": map[string]interface{}{"type": "object",
				"description": "Also compare cubes of 16 mm by vectors and list the regions that are unlike the rest of the structure, unlike earlier dates, " +
					"unlike the other kidney or unlike other subjects. An empty object compares with all of them that there are",
				"properties": map[string]interface{}{
					"sets":                map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string", "enum": dicomNoveltySets}},
					"minZ":                number("List regions from this score on (default 5)", 2, 50),
					"referenceCollection": mcpProp("string", "Collection with studies of other subjects, for the set reference"),
					"matchDemographics":   mcpProp("boolean", "Leave masks of patients of the other sex or a distant age band out of the set reference, where the studies state both (default true)"),
					"space": map[string]interface{}{"type": "string", "enum": []string{dicomSourceBuiltin, dicomSourceSegmenter},
						"description": "Whose vectors to compare: those the server makes (default), or those a segmentation model gave with the mask. Masks of another model or version are left out"},
					"similarTo": mcpObjectSchema(map[string]interface{}{
						"slice": mcpProp("integer", "Slice"), "row": mcpProp("integer", "Row"), "column": mcpProp("integer", "Column"),
					}, "slice", "row", "column"),
				}},
		}, "collection", "key", "mask"),
	}
}

func mcpStoneFacts() map[string]interface{} {
	schema := mcpOptions("How dense foci of a kidney are set beside marks and published models; the marks are for comparison and do not recommend a treatment", dicomStoneRequest{})
	props, _ := schema["properties"].(map[string]interface{})
	for name, description := range map[string]string{
		"sizeMarksMm": "Diameters to compare with, rising (default 10 and 20)", "densityMarkHu": "Density to compare with (default 1000)",
		"skinDistanceMarkMm": "Distance to the skin to compare with (default 100)", "positionMark": "Third of the kidney to point out: upper, middle or lower, the default",
		"models": "Ids of published models; default all, an empty list for none", "full": "Add every line, place and source of error (default false)",
	} {
		if prop, is := props[name].(map[string]interface{}); is {
			prop["description"] = description
		}
	}
	return schema
}

func (s *MCPToolServer) toolDicomReview(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[map[string]any](callDicomTool(ctx, s, args, &dicomReviewRequest{},
		func(s *Server, ctx context.Context, q *dicomReviewRequest) (map[string]any, error) {
			q.References.personFor(s)
			answer, err := s.dicomReview(ctx, q)
			if err != nil {
				return nil, err
			}
			if answer.Novelty != nil {
				answer.Novelty.Grid.Scores = nil // for a picture, and long
			}
			return dicomToolShort(answer, q.StoneFacts != nil && q.StoneFacts.Full), nil
		}))
}
