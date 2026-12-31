package main

import (
	"context"
	"reflect"
)

// The tools dicom_history and dicom_hypotheses. Both only read: a clinician
// enters events and stores calculations over REST. An answer without
// identification has no notes and no names of users either, unless MCP clients
// may have identifiers.

func mcpDicomHistoryTools() []MCPTool {
	deidentify := mcpProp("boolean", "Leave out the subject, keys and dates, and count days instead (default true)")
	return []MCPTool{
		{
			Name: "dicom_history",
			Description: "One subject's history in order of time: imaging studies, organs and findings at each study, decisions of clinicians, clinical events they " +
				"entered, and stored calculations, with the days between them. Typed notes are not in it. It measures nothing: notAnalysed means that there is no measurement yet, and says " +
				"nothing about what the scan shows. Give the disclaimer with what you report. By default there is no subject, no key and no date in it.",
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": mcpProp("string", "Collection that holds the imported studies"),
				"subjectId":  mcpProp("string", "Subject ID of the studies"),
				"deidentify": deidentify,
			}, "collection", "subjectId"),
		},
		{
			Name: "dicom_hypotheses",
			Description: "Weigh the explanations for a dense focus that is seen again after a treatment, from the scans, the clinical events a clinician entered, published " +
				"rates and assumptions. Every input has a class: published, measured or assumed. Assumed inputs have no default. Never make one up: ask the clinician, and " +
				"leave out what is not known, then the answer names it under missing and gives ranges. Give the statement and the classes with every number you report. " +
				"The result is a calculation for a clinician to assess, no diagnosis. Nothing is stored.",
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": mcpProp("string", "Collection that holds the imported studies"),
				"subjectId":  mcpProp("string", "Subject ID of the studies"),
				"focus": mcpDescribed("The focus: the mask of its organ with a voxel near its centre, or the stored mask of the focus alone", mcpObjectSchema(map[string]interface{}{
					"mask": mcpProp("string", "Mask key from dicom_timeline"),
					"centre": mcpObjectSchema(map[string]interface{}{
						"slice": mcpProp("integer", "Slice, from 0"), "row": mcpProp("integer", "Row, from 0"), "column": mcpProp("integer", "Column, from 0"),
					}, "slice", "row", "column"),
					"organ":          mcpProp("string", "What the mask shows when its label does not say so"),
					"denseMinHu":     mcpProp("number", "From how many HU a voxel counts as dense (default 130)"),
					"denseMinVoxels": mcpProp("integer", "From how many voxels a group counts as a focus (default 2)"),
				}, "mask")),
				"scenario": mcpProp("string", "Scenario, the first one by default"),
				"settings": mcpDescribed("The inputs of the clinician", mcpObjectSchema(map[string]interface{}{
					"factors": map[string]interface{}{
						"type": "object", "description": "By factor ID: a value, a range, or both, as fractions of 1",
						"additionalProperties": mcpObjectSchema(map[string]interface{}{
							"value": mcpProp("number", "The value"), "low": mcpProp("number", "Lower end"), "high": mcpProp("number", "Upper end"),
						}),
					},
				})),
				"lang":       mcpProp("string", "Language of text (BCP 47); English is there"),
				"text":       mcpProp("boolean", "Add the result as plain text"),
				"deidentify": deidentify,
			}, "collection", "subjectId", "focus"),
		},
	}
}

// mcpDescribed adds a description to a schema.
func mcpDescribed(description string, schema map[string]interface{}) map[string]interface{} {
	schema["description"] = description
	return schema
}

// outDicomHypotheses is the schema of an answer with explanations. A value is null
// while an input is missing. No shipped study comes with an interval of its own.
func outDicomHypotheses(answer reflect.Type) map[string]interface{} {
	schema := mcpSchemaOf(answer)
	eachProps(schema, func(props map[string]interface{}) {
		delete(props, "lowPercent")
		delete(props, "highPercent")
		if moved, ok := props["displacementMm"].(map[string]interface{}); ok {
			delete(moved["properties"].(map[string]interface{}), "lowerBound") // a distance is never cut off
		}
		for _, name := range []string{"value", "product", "assumedShare", "displacementMm"} {
			if prop, ok := props[name].(map[string]interface{}); ok {
				props[name] = outNullable(prop)
			}
		}
	})
	return schema
}

// outDicomStated is a schema with stated heights and weights, which are numbers taken
// on a day: they have no answer in words and no year.
func outDicomStated(schema map[string]interface{}) map[string]interface{} {
	eachProps(schema, func(props map[string]interface{}) {
		if props["measuredDaysFromStudy"] != nil {
			delete(props, "year")
			delete(props, "answer")
			delete(props["statedInFiles"].(map[string]interface{})["properties"].(map[string]interface{}), "answer")
		}
	})
	return schema
}

// withoutTypedText is a schema without the texts that no tool gives on.
func withoutTypedText(schema map[string]interface{}) map[string]interface{} {
	eachProps(schema, func(props map[string]interface{}) {
		of := []string{}
		if props["examination"] != nil {
			of = []string{"note", "conclusion", "attachments"}
		} else if props["rangeText"] != nil {
			of = []string{"text", "rangeText"}
		}
		for _, name := range of {
			delete(props, name)
		}
	})
	return schema
}

// eachProps calls change with the properties of a schema and of all inside it.
func eachProps(schema map[string]interface{}, change func(props map[string]interface{})) {
	props, _ := schema["properties"].(map[string]interface{})
	for _, prop := range props {
		eachProps(prop.(map[string]interface{}), change)
	}
	for _, of := range []string{"items", "additionalProperties"} {
		if inner, ok := schema[of].(map[string]interface{}); ok {
			eachProps(inner, change)
		}
	}
	if props != nil {
		change(props)
	}
}

func (s *MCPToolServer) toolDicomHistory(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomPatientHistory](callDicomTool(ctx, s, args, &dicomHistoryRequest{Deidentify: new(true)},
		func(s *Server, ctx context.Context, q *dicomHistoryRequest) (*dicomPatientHistory, error) {
			history, err := s.dicomPatientHistory(ctx, q)
			if err != nil {
				return nil, err
			}
			history.withoutTypedText() // whatever the setting says
			if !s.Dicom.McpIdentifiers {
				history.withoutPeople()
				history.withoutPatient()
			}
			return history, nil
		}))
}

func (s *MCPToolServer) toolDicomHypotheses(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomHypothesesAnswer](callDicomTool(ctx, s, args, &dicomHypothesesAsk{Deidentify: new(true)},
		func(s *Server, ctx context.Context, q *dicomHypothesesAsk) (*dicomHypothesesAnswer, error) {
			answer, err := s.dicomHypotheses(ctx, &dicomHypothesesRequest{dicomHypothesesAsk: *q})
			if err != nil {
				return nil, err
			}
			return &answer.dicomHypothesesAnswer, nil
		}))
}
