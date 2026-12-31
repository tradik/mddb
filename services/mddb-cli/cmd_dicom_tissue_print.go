package main

import (
	"fmt"
	"slices"
)

// What "dicom appendix" and "dicom entheses" print.

// dicomStatement prints what the answer is worth: the status in words and why it is
// no better. It gives the warnings that were not among the reasons.
func dicomStatement(r map[string]any) (left []any) {
	fmt.Println(printable(asString(r["statement"])))
	var said []string
	for _, item := range asList(r["reasons"]) {
		text := asString(asMap(item)["text"])
		said = append(said, text)
		fmt.Printf("because\t%s\n", printable(text))
	}
	return slices.DeleteFunc(slices.Clone(asList(r["warnings"])), func(w any) bool { return slices.Contains(said, asString(w)) })
}

func dicomNotAssessed(list any) {
	for _, text := range asList(list) {
		fmt.Printf("not assessed\t%s\n", printable(asString(text)))
	}
}

func printDicomAppendix(a map[string]any) {
	x := asMap(a["appendix"])
	warnings := dicomStatement(x)
	if x["lengthMm"] != nil {
		dicomAppendixTube(x)
	}
	dicomPlaces(x["placesToReview"])
	dicomNotAssessed(x["notAssessed"])
	dicomWarnings(warnings)
	dicomLimits(x["limits"])
}

// dicomAppendixTube prints what was measured of the tube.
func dicomAppendixTube(x map[string]any) {
	passed := 0
	checks := asList(x["checks"])
	for _, item := range checks {
		if asMap(item)["passed"] == true {
			passed++
		}
	}
	fmt.Printf("confidence of the algorithm\t%d of %d checks passed, no probability\nother tubes like it\t%.0f\n", passed, len(checks), asFloat(x["otherCandidates"]))
	fmt.Printf("largest outer diameter\t%s\nlength that was followed\t%s\n", dicomValue(asMap(x["largestDiameterMm"]), "mm"), dicomValue(asMap(x["lengthMm"]), "mm"))
	wall, fat := asMap(x["wall"]), asMap(x["fat"])
	dicomOrReason("thickness of the wall", asMap(wall["thicknessMm"]), "mm", wall["reason"])
	dicomOrReason("fat around it against fat elsewhere", asMap(fat["differenceHu"]), "HU", fat["reason"])
	content := asMap(x["content"])
	fmt.Printf("content\tgas %s\tfluid %s\tdense %s\tsoft tissue or collapsed %s\n", dicomPercent(content["gasShare"]), dicomPercent(content["fluidShare"]),
		dicomPercent(content["denseShare"]), dicomPercent(content["softTissueOrCollapsedShare"]))
	for _, item := range asList(x["denseContent"]) {
		d := asMap(item)
		dicomDenseFocus("dense object", d, asString(d["kind"]))
	}
	fmt.Printf("fluid\t%s\n", printable(asString(asMap(x["freeFluid"])["statement"])))
	position := asMap(x["position"])
	if name := asString(position["name"]); name != "" {
		fmt.Printf("position\t%s\n", printable(name))
	} else {
		fmt.Printf("position\tnot known: %s\n", printable(asString(position["reason"])))
	}
}

// dicomOrReason prints a value, or why there is none.
func dicomOrReason(name string, v map[string]any, unit string, reason any) {
	if v == nil {
		fmt.Printf("%s\tnot measured: %s\n", name, printable(asString(reason)))
		return
	}
	fmt.Printf("%s\t%s\n", name, dicomValue(v, unit))
}

func dicomDenseFocus(name string, f map[string]any, kind string) {
	longest := map[string]any{}
	if all := asList(f["diametersMm"]); len(all) > 0 {
		longest = asMap(all[0])
	}
	fmt.Printf("%s\t%s\tlongest diameter %s\tvolume %s\tmean density %s\n", name, printable(kind), dicomValue(longest, "mm"),
		dicomValue(asMap(f["volumeMm3"]), "mm³"), dicomValue(asMap(f["meanHu"]), "HU"))
}

func printDicomAppendixChanges(a map[string]any) {
	c := asMap(a["comparison"])
	fmt.Printf("earlier date\t%s\nlater date\t%s\n", printable(asString(c["statusBefore"])), printable(asString(c["statusAfter"])))
	for _, line := range [][3]string{
		{"largestDiameterMm", "largest outer diameter", "mm"}, {"lengthMm", "length that was followed", "mm"},
		{"wallMm", "thickness of the wall", "mm"}, {"fatDifferenceHu", "fat around it against fat elsewhere", "HU"},
	} {
		if change := asMap(c[line[0]]); change != nil {
			dicomMeasuredChange(line[1], change, line[2], "")
		}
	}
	count := asMap(c["possibleAppendicoliths"])
	fmt.Printf("possible appendicoliths\t%.0f to %.0f\n", asFloat(count["before"]), asFloat(count["after"]))
	dicomWarnings(c["warnings"])
	dicomLimits(c["limits"])
}

func printDicomEntheses(a map[string]any) {
	e := asMap(a["entheses"])
	warnings := dicomStatement(e)
	for _, item := range asList(e["foci"]) {
		f := asMap(item)
		dicomDenseFocus(dicomWhere(f, "side", "site"), f, asString(f["kind"]))
	}
	if muscles := asMap(e["iliopsoas"]); e["status"] != "notAssessable" {
		fmt.Printf("iliopsoas muscles\t%s\n", printable(asString(muscles["level"])))
		for _, side := range []string{"right", "left"} {
			m := asMap(muscles[side])
			dicomOrReason("  "+side+" area", asMap(m["areaCm2"]), "cm²", m["reason"])
			dicomOrReason("  "+side+" mean density", asMap(m["meanHu"]), "HU", m["reason"])
		}
		for _, line := range [][3]string{{"areaDifferenceCm2", "area", "cm²"}, {"densityDifferenceHu", "density", "HU"}} {
			if d := asMap(muscles[line[0]]); d != nil {
				fmt.Printf("  left less right, %s\t%s\t%s\n", line[1], dicomValue(d, line[2]), dicomBeyond(d["beyondMeasurementError"]))
			}
		}
	}
	dicomPlaces(e["placesToReview"], "side", "site")
	for _, item := range asList(e["sites"]) {
		if s := asMap(item); s["assessed"] != true {
			fmt.Printf("not assessed\t%s\t%s\n", dicomWhere(s, "side", "name"), printable(asString(s["reason"])))
		}
	}
	dicomNotAssessed(e["notAssessed"])
	dicomWarnings(warnings)
	dicomLimits(e["limits"])
}

func printDicomEnthesesChanges(a map[string]any) {
	c := asMap(a["comparison"])
	for _, item := range asList(c["foci"]) {
		f := asMap(item)
		where := dicomTwoDates(f["status"])
		if f["status"] == "notComparable" {
			where = "not compared, as the site was not assessed at the other date"
		}
		fmt.Printf("dense focus\t%s\t%s\n", dicomWhere(f, "side", "site"), where)
		if change := asMap(f["longestMm"]); change != nil {
			dicomMeasuredChange("  longest diameter", change, "mm", "")
		}
		if change := asMap(f["volumeMm3"]); change != nil {
			dicomMeasuredChange("  volume", change, "mm³", "")
		}
	}
	muscles := asMap(c["iliopsoas"])
	for _, line := range [][3]string{
		{"rightAreaCm2", "right iliopsoas, area", "cm²"}, {"leftAreaCm2", "left iliopsoas, area", "cm²"},
		{"rightMeanHu", "right iliopsoas, mean density", "HU"}, {"leftMeanHu", "left iliopsoas, mean density", "HU"},
	} {
		if change := asMap(muscles[line[0]]); change != nil {
			dicomMeasuredChange(line[1], change, line[2], "")
		}
	}
	dicomWarnings(c["warnings"])
	dicomLimits(c["limits"])
}
