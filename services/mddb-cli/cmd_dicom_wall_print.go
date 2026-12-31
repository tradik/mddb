package main

import (
	"fmt"
	"slices"
	"strings"
)

// What "dicom wall" and "dicom bowel" print.

// dicomPlaces prints the places to review. words are the fields that say where one
// lies.
func dicomPlaces(list any, words ...string) {
	for _, item := range asList(list) {
		p := asMap(item)
		voxel := asMap(asMap(p["centre"])["voxel"])
		fmt.Printf("to review\t%s\t%s\tat %.0f,%.0f,%.0f\n", dicomWhere(p, words...), printable(asString(p["kind"])),
			asFloat(voxel["slice"]), asFloat(voxel["row"]), asFloat(voxel["column"]))
		values := asMap(p["measurements"])
		names := make([]string, 0, len(values))
		for name := range values {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			v := asMap(values[name])
			fmt.Printf("  %s\t%s\n", printable(name), dicomValue(v, asString(v["unit"])))
		}
		for _, reason := range asList(p["reasons"]) {
			fmt.Println("  " + printable(asString(reason)))
		}
		fmt.Printf("  clarity in the pictures %s of 1, no probability\n", dicomNumber(p["confidence"]))
	}
}

func dicomWhere(place map[string]any, words ...string) string {
	var parts []string
	for _, word := range words {
		if text := asString(place[word]); text != "" {
			parts = append(parts, text)
		}
	}
	return printable(strings.Join(parts, " "))
}

// dicomValue is a value with its error, or that there is none.
func dicomValue(v map[string]any, unit string) string {
	if v == nil {
		return "-"
	}
	return strings.TrimSpace(dicomNumber(v["value"]) + dicomError(v["uncertainty"]) + " " + printable(unit))
}

func dicomPercent(v any) string { return fmt.Sprintf("%.0f %%", 100*asFloat(v)) }

// dicomLimits says what the result cannot tell.
func dicomLimits(list any) {
	for _, text := range asList(list) {
		fmt.Println("limit:", printable(asString(text)))
	}
}

func printDicomWall(a map[string]any) {
	w := asMap(a["wall"])
	fmt.Printf("looked at\t%s of the front and side wall\n", dicomPercent(w["assessedShare"]))
	midline, groin, hiatus := asMap(w["midline"]), asMap(w["groin"]), asMap(w["hiatus"])
	line := func(name string, part map[string]any, v any) {
		if part["assessable"] != true {
			fmt.Printf("%s\tnot assessed: %s\n", name, printable(asString(part["reason"])))
			return
		}
		value := asMap(v)
		fmt.Printf("%s\t%s\n", name, dicomValue(value, asString(value["unit"])))
	}
	line("largest distance between the rectus muscles", midline, midline["widest"])
	dicomMidline(midline)
	for _, side := range []string{"left", "right"} {
		name, found := "thickest structure in the "+side+" groin", asMap(groin[side])
		if groin["assessable"] == true && found["calibreMm"] == nil {
			fmt.Printf("%s\tnot measured: %s\n", name, printable(asString(found["reason"])))
			continue
		}
		line(name, groin, found["calibreMm"])
	}
	line("height above the opening of the diaphragm", hiatus, hiatus["aboveMm"])
	dicomPlaces(w["placesToReview"], "side", "location", "level")
	if n := len(asList(w["unclearPlaces"])); n > 0 {
		fmt.Printf("places where the wall cannot be followed\t%d\n", n)
	}
	for _, item := range asList(w["notAssessed"]) {
		arc := asMap(item)
		fmt.Printf("not assessed\t%.1f to %.1f o'clock seen from the feet\t%.0f mm of height\t%s\n", asFloat(arc["fromClock"]), asFloat(arc["toClock"]),
			asFloat(arc["toZMm"])-asFloat(arc["fromZMm"]), printable(asString(arc["reason"])))
	}
	for _, item := range asList(a["masks"]) {
		m := asMap(item)
		dicomStoredMask(fmt.Sprintf("place %.0f", asFloat(m["place"])+1), m["key"])
	}
	dicomWarnings(w["warnings"])
	dicomLimits(w["limits"])
}

// dicomBowelLines are the contents in the order they are printed.
var dicomBowelLines = [][2]string{{"gasMl", "gas"}, {"fluidMl", "fluid below gas"}, {"denseMl", "stool and contrast agent"}}

func printDicomBowel(a map[string]any) {
	b := asMap(a["bowel"])
	coverage := asMap(b["coverage"])
	fmt.Printf("followed\t%s of what may be bowel\n%s\n", dicomPercent(asMap(coverage["tracedShare"])["value"]), printable(asString(coverage["statement"])))
	for _, line := range dicomBowelLines {
		fmt.Printf("%s\t%s\n", line[1], dicomValue(asMap(asMap(b["contents"])[line[0]]), "ml"))
	}
	fmt.Printf("gas outside bowel\t%s\n", dicomValue(asMap(b["gasOutsideBowelMl"]), "ml"))
	fmt.Printf("gas-fluid levels\t%d\n", len(asList(b["levels"])))
	for _, item := range asList(b["widest"]) {
		w := asMap(item)
		fmt.Printf("widest calibre\t%s\t%s\n", dicomWhere(w, "class", "quadrant"), dicomValue(asMap(w["calibreMm"]), "mm"))
	}
	for _, item := range asList(b["outpouchingsByQuadrant"]) {
		p := asMap(item)
		fmt.Printf("outpouchings\t%s\t%s\n", dicomWhere(p, "quadrant"), dicomValue(asMap(p["count"]), ""))
	}
	dicomPlaces(b["placesToReview"], "quadrant", "location", "class")
	if n := len(asList(b["gasUnclear"])); n > 0 {
		fmt.Printf("pockets of gas that may be a loop\t%d\n", n)
	}
	masks := asMap(a["masks"])
	for _, item := range asList(masks["segments"]) {
		m := asMap(item)
		dicomStoredMask(fmt.Sprintf("segment %.0f %s", asFloat(m["segment"]), asString(m["class"])), m["key"])
	}
	dicomStoredMasks(masks)
	dicomWarnings(b["warnings"])
	dicomLimits(b["limits"])
}

// dicomTwoDates says at which of the two dates something was found.
func dicomTwoDates(status any) string {
	switch status {
	case "onlyBefore":
		return "at the earlier date only"
	case "onlyAfter":
		return "at the later date only"
	}
	return "at both dates"
}

func printDicomWallChanges(a map[string]any) {
	c := asMap(a["comparison"])
	line := func(v map[string]any) {
		fmt.Printf("%s\t%s to %s %s\tchange %s%s, %s\n", printable(asString(v["measurement"])), dicomNumber(v["before"]), dicomNumber(v["after"]),
			printable(asString(v["unit"])), dicomNumber(v["change"]), dicomError(v["uncertainty"]), dicomBeyond(v["beyondMeasurementError"]))
	}
	if midline := asMap(c["midline"]); midline != nil {
		line(midline)
	}
	for _, item := range asList(c["places"]) {
		p := asMap(item)
		fmt.Printf("%s\t%s\t%s\n", dicomWhere(p, "side", "location", "level"), printable(asString(p["kind"])), dicomTwoDates(p["status"]))
		for _, change := range asList(p["changes"]) {
			fmt.Print("  ")
			line(asMap(change))
		}
	}
	dicomWarnings(c["warnings"])
}

// dicomMeasuredChange prints a value at two dates. judged is added to what is said
// about its error.
func dicomMeasuredChange(name string, v map[string]any, unit, judged string) {
	beyond := dicomBeyond(v["beyondMeasurementError"])
	if why := asString(v["notJudged"]); why != "" {
		beyond = "not judged: " + printable(why)
	} else if judged != "" {
		beyond += ", " + judged
	}
	fmt.Printf("%s\t%s to %s %s\tchange %s%s\t%s\n", printable(name), dicomNumber(asMap(v["before"])["value"]), dicomNumber(asMap(v["after"])["value"]),
		unit, dicomNumber(v["change"]), dicomError(v["uncertainty"]), beyond)
}

func printDicomBowelChanges(a map[string]any) {
	c := asMap(a["comparison"])
	// Contents and calibres change with every meal, so a change beyond the error is no
	// change of the bowel.
	const passing = "differs from hour to hour"
	for _, l := range dicomBowelLines {
		dicomMeasuredChange(l[1], asMap(asMap(c["contents"])[l[0]]), "ml", passing)
	}
	dicomMeasuredChange("gas outside bowel", asMap(c["gasOutsideBowelMl"]), "ml", passing)
	dicomMeasuredChange("gas-fluid levels", asMap(c["levels"]), "", passing)
	for _, item := range asList(c["widest"]) {
		if w := asMap(item); asMap(w["calibreMm"]) != nil {
			dicomMeasuredChange("widest calibre "+asString(w["class"]), asMap(w["calibreMm"]), "mm", passing)
		}
	}
	for _, item := range asList(c["outpouchings"]) {
		p := asMap(item)
		count := asMap(p["count"])
		dicomMeasuredChange("outpouchings "+asString(p["quadrant"]), count, "", "")
	}
	for _, item := range asList(c["calibreChanges"]) {
		p := asMap(item)
		fmt.Printf("abrupt change of the calibre\t%s\n", dicomTwoDates(p["status"]))
		if ratio := asMap(p["calibreRatio"]); ratio != nil {
			dicomMeasuredChange("  wide over narrow side", ratio, "", "")
		}
	}
	dicomWarnings(c["warnings"])
	dicomLimits(c["limits"])
}
