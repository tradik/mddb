package main

import (
	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/spine"
	"slices"
)

// The descriptions of the tools that measure the spine, the aorta and the body.

const (
	dicomToolAnalysisEnd = " Everything marked is for a clinician to assess and no diagnosis, and an empty list does not mean that nothing is there. " +
		"Give the disclaimer and the warnings with what you report. A series that does not allow the measurement is refused with a reason."
	dicomToolCompareEnd = " Both series are measured with the same options, and have to be of one subject, the earlier one first." + dicomToolAnalysisEnd
)

func mcpDicomAnalysisTools() []MCPTool {
	spineOptions := mcpOptions("Limits of the marks; default those of the server", spine.Options{})
	aortaOptions := mcpOptions("What to look for and the limits of the marks; default those of the server", aorta.Options{})
	bodyOptions := mcpOptions("What counts as fat, muscle and bone, and where to measure; default those of the server", bodycomp.Options{})
	one := func(options map[string]interface{}) map[string]interface{} {
		return mcpObjectSchema(map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"key":        mcpProp("string", "Series key from dicom_timeline"),
			"options":    options,
			"full":       mcpProp("boolean", "Add the whole result with all outlines, lines and profiles, which is long (default false)"),
		}, "collection", "key")
	}
	pair := func(options map[string]interface{}, compare any) map[string]interface{} {
		props := map[string]interface{}{
			"collection": mcpProp("string", "Collection that holds the imported studies"),
			"beforeKey":  mcpProp("string", "Series key of the earlier date"),
			"afterKey":   mcpProp("string", "Series key of the later date"),
			"options":    options,
			"full":       mcpProp("boolean", "Add the whole comparison, level by level (default false)"),
		}
		if compare != nil {
			options := mcpOptions("From which change on a measurement is listed; default the limits of the server", compare)
			delete(options["properties"].(map[string]interface{}), "intervalDays") // from the dates of the studies
			props["compareOptions"] = options
		}
		return mcpObjectSchema(props, "collection", "beforeKey", "afterKey")
	}
	return append([]MCPTool{
		{
			Name: "dicom_spine", InputSchema: withReferences(one(spineOptions)),
			Description: "Measure the vertebral column in a CT series: every vertebral body and disc space with heights, wedge angles, offsets, density and the depth of the canal, " +
				"and the levels that differ from the adjacent ones. labelsCertain says whether the names of the levels can be relied on." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_spine_compare", InputSchema: pair(spineOptions, spine.CompareOptions{}),
			Description: "Compare the vertebral column of one subject at two dates, level by level, and list the changes that reach a limit." + dicomToolCompareEnd,
		},
		{
			Name: "dicom_aorta", InputSchema: withReferences(one(aortaOptions)),
			Description: "Measure the aorta and the common iliac arteries in a CT series: diameters by zone with their errors, length, tortuosity and calcium in the wall, " +
				"and the places that are wider or narrower than their surroundings." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_aorta_compare", InputSchema: pair(aortaOptions, aorta.CompareOptions{}),
			Description: "Compare the aorta of one subject at two dates: the largest diameters and the calcium, with the change in a year, and the places whose change reaches a limit." + dicomToolCompareEnd,
		},
		{
			Name: "dicom_body", InputSchema: withReferences(one(bodyOptions)),
			Description: "Measure the trunk in a CT series at the level of a vertebra: circumference, fat under the skin and inside the abdomen, area and density of the muscles, " +
				"and volumes over the scanned part of the abdomen, each with its error." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_body_compare", InputSchema: pair(bodyOptions, nil),
			Description: "Compare size, fat and muscles of the trunk of one subject at two dates. changesToReview has the changes larger than their error." + dicomToolCompareEnd,
		},
	}, slices.Concat(mcpDicomWallTools(one, pair), mcpDicomVesselsTools(one, pair), mcpDicomTissueTools(one, pair))...)
}
