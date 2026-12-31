package main

import "fmt"

// Reference values and measurements of possible stones in the answers of the MCP
// tools. The routes give every line, place and source of error, which costs a model
// much and tells it little. The tools keep the values with their ranges, what they
// are held against, the citations and the statements.

// dicomToolShort is the answer of a tool in the short form. whole keeps the
// measurements of the stones as they are.
func dicomToolShort[Resp any](resp Resp, whole bool) map[string]any {
	answer := wholeResult(resp)
	shortenDicom(answer, whole)
	return answer
}

// shortenDicom looks for these parts anywhere in an answer.
func shortenDicom(node any, whole bool) {
	switch v := node.(type) {
	case []any:
		for i := range v {
			shortenDicom(v[i], whole)
		}
	case map[string]any:
		for name, part := range v {
			switch {
			case name == "references":
				if len(objectsIn(part)) > 0 {
					v[name] = shortReferences(part)
				}
			case name == "stoneFacts" && !whole:
				shortenStones(part)
			case name == "history" && !whole:
				withoutSources(part)
			default:
				shortenDicom(part, whole)
			}
		}
	}
}

// shortReferences names each study and gives the statement once. An entry that does
// not apply has its reasons only.
func shortReferences(list any) map[string]any {
	withoutSources(list)
	studies, measurements := map[string]any{}, []any{}
	var statement any
	for _, assessment := range objectsIn(list) {
		statement = assessment["statement"]
		short := map[string]any{}
		measurements = append(measurements, short)
		measured, _ := assessment["measurement"].(map[string]any)
		value, _ := measured["value"].(map[string]any)
		around, _ := value["uncertainty"].(map[string]any)
		short["name"], short["place"], short["value"], short["low"], short["high"] = measured["name"], measured["place"], value["value"], around["low"], around["high"]
		if value["lowerBound"] == true {
			short["lowerBound"] = true
		}
		if agreement := assessment["agreement"]; agreement != nil {
			short["agreement"] = agreement
		}
		if warning := assessment["warning"]; warning != nil {
			short["outsideWindow"], short["warning"] = true, warning
		}
		results := []any{}
		for _, result := range objectsIn(assessment["results"]) {
			study, _ := result["study"].(map[string]any)
			population, _ := study["population"].(map[string]any)
			id := fmt.Sprint(study["id"])
			studies[id] = map[string]any{
				"citation": citationIn(study["citation"]), "checkedAgainst": study["checkedAgainst"],
				"population": fmt.Sprintf("%v, n = %v: %v", population["country"], population["n"], population["description"]),
			}
			result["study"] = id
			if result["applicable"] != true {
				result = map[string]any{"entryId": result["entryId"], "study": id, "applicable": false, "reasons": result["reasons"]}
			}
			results = append(results, result)
		}
		short["results"] = results
	}
	return map[string]any{"studies": studies, "measurements": measurements, "statement": statement}
}

// dicomStoneLong are the parts of the measurements a tool leaves out: lines, places
// and what says how it was measured.
var dicomStoneLong = []string{
	"centre", "endsMm", "principal", "patientAxes", "voxelMm", "voxels", "thresholdHu", "thresholdStepHu", "rays", "longAxis", "fromKidneyCentreMm",
	"collectingSystem", "options", "saturatedVoxels", "sdHu", "medianHu", "coreRimDifferenceHu", "backgroundHu", "minReliableDiameterMm",
}

func shortenStones(part any) {
	withoutSources(part)
	list := objectsIn(part) // of a report
	if one, is := part.(map[string]any); is {
		list = []map[string]any{one} // of a focus
	}
	for _, facts := range list {
		for _, of := range []any{facts, facts["size"], facts["density"], facts["skinDistance"], facts["position"]} {
			if of, is := of.(map[string]any); is {
				for _, name := range dicomStoneLong {
					delete(of, name)
				}
			}
		}
		for _, estimate := range objectsIn(facts["outcomeEstimates"]) {
			estimate["citation"] = citationIn(estimate["citation"])
		}
	}
}

// withoutSources leaves out what the error of a value is made of.
func withoutSources(node any) {
	switch v := node.(type) {
	case []any:
		for i := range v {
			withoutSources(v[i])
		}
	case map[string]any:
		if v["low"] != nil && v["high"] != nil {
			delete(v, "sources")
		}
		for _, part := range v {
			withoutSources(part)
		}
	}
}

func objectsIn(list any) (out []map[string]any) {
	items, _ := list.([]any)
	for _, item := range items {
		if object, is := item.(map[string]any); is {
			out = append(out, object)
		}
	}
	return out
}

// citationIn writes a citation in one line.
func citationIn(citation any) string {
	c, _ := citation.(map[string]any)
	return fmt.Sprintf("%v. %v. %v %v;%v:%v. doi:%v", c["authors"], c["title"], c["journal"], c["year"], c["volume"], c["pages"], c["doi"])
}

// outShort declares a part in the short form.
func outShort(description string) map[string]interface{} {
	return map[string]interface{}{"type": "object", "description": description}
}

func outReferences() map[string]interface{} {
	return outShort("Measurements beside published values: measurements, each with name, place, value, the range low to high of its error an outsideWindow with a warning when the weight or height it uses was taken too long from the scan, and a result for every entry with applicable, reasons, " +
		"percentile, range, cutOffs and the id of the study; studies with citation and population; and the statement to give with them")
}

// outAnalysis is the schema of the answer of a tool about one series.
func outAnalysis(whole map[string]interface{}) map[string]interface{} {
	props, _ := whole["properties"].(map[string]interface{})
	props["references"] = outReferences()
	return whole
}

// mcpReferences is the argument references of the tools.
func mcpReferences() map[string]interface{} {
	return map[string]interface{}{
		"type": []string{"boolean", "array"}, "items": map[string]interface{}{"type": "string"},
		"description": "Published reference values beside the measurements (default true): false for none, or a list of ids of entries or studies",
	}
}

// withReferences adds it to the arguments of a tool.
func withReferences(schema map[string]interface{}) map[string]interface{} {
	schema["properties"].(map[string]interface{})["references"] = mcpReferences()
	return schema
}

// personFor hides facts about the patient from the comparison unless MCP clients may
// have them.
func (c *dicomReferenceChoice) personFor(s *Server) {
	c.personHidden = !s.Dicom.McpIdentifiers
}
