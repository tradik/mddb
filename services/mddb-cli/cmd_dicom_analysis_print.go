package main

import (
	"fmt"
	"slices"
	"strings"
)

// What "dicom spine", "dicom aorta" and "dicom body" print.

// dicomDate is a date of a study, or that it is not known.
func dicomDate(v any) string {
	if date := asString(v); date != "" {
		return printable(date)
	}
	return "unknown date"
}

func dicomWarnings(list any) {
	for _, w := range asList(list) {
		fmt.Println("warning:", printable(asString(w)))
	}
}

// dicomError is the error of a value, empty for a value without one. It reads
// both forms of the API: a distance to each side, and an interval.
func dicomError(v any) string {
	u := asMap(v)
	switch {
	case u["interval"] != nil:
		u = asMap(u["interval"])
	case u["plusMinus"] != nil:
		return " +/- " + dicomNumber(u["plusMinus"])
	}
	if u["low"] == nil {
		return ""
	}
	return fmt.Sprintf(" (%s to %s)", dicomNumber(u["low"]), dicomNumber(u["high"]))
}

// dicomStoredMask prints the key of a mask that was stored.
func dicomStoredMask(name string, key any) {
	if text := asString(key); text != "" {
		fmt.Printf("mask\t%s\t%s\n", printable(name), printable(text))
	}
}

func dicomStoredMasks(masks any) {
	m := asMap(masks)
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		dicomStoredMask(name, m[name])
	}
}

// dicomMarks prints the measurements marked for a person to look at.
func dicomMarks(list any) {
	for _, item := range asList(list) {
		r := asMap(item)
		place := asString(r["label"])
		if place == "" {
			place = strings.TrimSpace(asString(r["zone"]) + " " + asString(r["level"]))
		}
		voxel := asMap(asMap(r["centre"])["voxel"])
		against := ""
		if r["comparison"] != nil {
			against = " against " + dicomNumber(r["comparison"])
		}
		fmt.Printf("to review\t%s\t%s %s%s %s%s\tlimit %s\tat %.0f,%.0f,%.0f\t%s\n", printable(place), printable(asString(r["measurement"])), dicomNumber(r["value"]),
			dicomError(r["uncertainty"]), printable(asString(r["unit"])), against, dicomNumber(r["threshold"]),
			asFloat(voxel["slice"]), asFloat(voxel["row"]), asFloat(voxel["column"]), printable(asString(r["reason"])))
	}
}

// dicomHeights are the heights in front, in the middle and at the back.
func dicomHeights(v any) string {
	h := asMap(v)
	return fmt.Sprintf("%s / %s / %s mm", dicomNumber(h["anteriorMm"]), dicomNumber(h["middleMm"]), dicomNumber(h["posteriorMm"]))
}

// dicomMaybe is a measurement that may be missing.
func dicomMaybe(v any, unit string) string {
	if v == nil {
		return "-"
	}
	return strings.TrimSpace(dicomNumber(v) + " " + unit)
}

func printDicomSpine(a map[string]any) {
	s := asMap(a["spine"])
	if s["labelsCertain"] != true {
		fmt.Println("the names of the levels are not certain")
	}
	fmt.Println("vertebra\theight front / middle / back\tdensity inside\tcanal")
	for _, item := range asList(s["vertebrae"]) {
		v := asMap(item)
		fmt.Printf("%s\t%s\t%s\t%s\n", printable(asString(v["label"])), dicomHeights(v["heights"]), dicomMaybe(v["trabecularHu"], "HU"), dicomMaybe(v["canalMm"], "mm"))
	}
	fmt.Println("disc space\theight front / middle / back")
	for _, item := range asList(s["discs"]) {
		d := asMap(item)
		fmt.Printf("%s\t%s\n", printable(asString(d["label"])), dicomHeights(d["heights"]))
	}
	dicomMarks(s["levelsToReview"])
	for _, item := range asList(a["masks"]) {
		dicomStoredMask(asString(asMap(item)["label"]), asMap(item)["key"])
	}
	dicomWarnings(s["warnings"])
}

func printDicomAorta(a map[string]any) {
	v := asMap(a["aorta"])
	s, c := asMap(v["summary"]), asMap(v["calcium"])
	fmt.Printf("largest diameter\t%s%s mm\n", dicomNumber(s["maxMm"]), dicomError(s["maxUncertainty"]))
	for _, item := range asList(s["zones"]) {
		z := asMap(item)
		fmt.Printf("  %s\t%s%s mm\n", printable(asString(z["zone"])), dicomNumber(z["maxMm"]), dicomError(z["uncertainty"]))
	}
	for _, side := range [][2]string{{"leftIliac", "left common iliac artery"}, {"rightIliac", "right common iliac artery"}} {
		if i := asMap(asMap(v["bifurcation"])[side[0]]); i != nil {
			fmt.Printf("  %s\t%s%s mm\n", side[1], dicomNumber(i["maxMm"]), dicomError(i["diameterUncertainty"]))
		}
	}
	fmt.Printf("length\t%s%s mm\n", dicomNumber(s["lengthMm"]), dicomError(s["lengthUncertainty"]))
	fmt.Printf("calcium\t%s%s mm³\n", dicomNumber(c["volumeMm3"]), dicomError(c["volumeUncertainty"]))
	if c["score"] != nil {
		fmt.Printf("calcium score\t%s%s\n", dicomNumber(c["score"]), dicomError(c["scoreUncertainty"]))
	}
	if v["zonesCertain"] != true {
		fmt.Println("the parts of the aorta are not certain")
	}
	dicomMarks(v["placesToReview"])
	dicomStoredMasks(a["masks"])
	dicomWarnings(v["warnings"])
}

// dicomBodyLines are the measurements of a trunk in the order they are printed.
var dicomBodyLines = [][3]string{
	{"circumferenceMm", "circumference", "mm"}, {"bodyAreaCm2", "area of the trunk", "cm²"}, {"subcutaneousFatCm2", "subcutaneous fat", "cm²"},
	{"visceralFatCm2", "visceral fat", "cm²"}, {"intermuscularFatCm2", "fat between the muscles", "cm²"}, {"muscleCm2", "muscles", "cm²"},
	{"muscleHu", "density of the muscles", "HU"},
}

func printDicomBody(a map[string]any) {
	b := asMap(a["body"])
	r := asMap(b["reference"])
	certain := ""
	if r["levelCertain"] != true {
		certain = ", not certain"
	}
	fmt.Printf("level\t%s%s\tslice %s\n", printable(asString(r["level"])), certain, dicomNumber(r["slice"]))
	for _, line := range dicomBodyLines {
		v := asMap(asMap(r["slab"])[line[0]])
		if v == nil {
			continue
		}
		least := ""
		if v["lowerBound"] == true {
			least = "at least "
		}
		fmt.Printf("%s\t%s%s%s %s\n", line[1], least, dicomNumber(v["value"]), dicomError(v["uncertainty"]), line[2])
	}
	if stated := asMap(a["stated"]); stated != nil {
		fmt.Printf("stated with the scan\tweight %s\theight %s\n", dicomMaybe(stated["weightKg"], "kg"), dicomMaybe(stated["heightM"], "m"))
	}
	dicomStoredMasks(a["masks"])
	dicomWarnings(b["warnings"])
}

// dicomBeyond says whether a change is larger than its error.
func dicomBeyond(v any) string {
	switch v {
	case true:
		return "larger than its error"
	case false:
		return "within its error"
	}
	return "not judged"
}

func printDicomSpineChanges(a map[string]any) {
	c := asMap(a["comparison"])
	for _, item := range asList(c["changesToReview"]) {
		v := asMap(item)
		fmt.Printf("%s\t%s\t%s to %s %s\tlimit %s\n", printable(asString(v["label"])), printable(asString(v["measurement"])),
			dicomNumber(v["before"]), dicomNumber(v["after"]), printable(asString(v["unit"])), dicomNumber(v["threshold"]))
	}
	dicomWarnings(c["warnings"])
}

func printDicomAortaChanges(a map[string]any) {
	c := asMap(a["comparison"])
	line := func(place string, v map[string]any) {
		year := ""
		if y := asMap(v["perYear"]); y != nil {
			year = fmt.Sprintf("\t%s%s in a year", dicomNumber(y["value"]), dicomError(y))
		}
		fmt.Printf("%s\t%s\t%s to %s %s\tchange %s%s, %s%s\n", printable(place), printable(asString(v["measurement"])), dicomNumber(v["before"]), dicomNumber(v["after"]),
			printable(asString(v["unit"])), dicomNumber(v["change"]), dicomError(v["uncertainty"]), dicomBeyond(v["beyondMeasurementError"]), year)
	}
	for _, item := range asList(c["maximum"]) {
		line("whole aorta", asMap(item))
	}
	if calcium := asMap(c["calcium"]); calcium != nil {
		line("whole aorta", calcium)
	}
	segments := asList(c["segments"])
	for _, item := range asList(c["changesToReview"]) {
		v, place := asMap(item), "to review"
		if at := int(asFloat(v["segment"])); at >= 0 && at < len(segments) {
			s := asMap(segments[at])
			place = strings.TrimSpace(place + " " + asString(s["zone"]) + " " + asString(s["level"]))
		}
		line(place, v)
	}
	dicomWarnings(c["warnings"])
}

func printDicomBodyChanges(a map[string]any) {
	side := asMap(a["sideBySide"])
	for _, item := range asList(side["rows"]) {
		r := asMap(item)
		fmt.Printf("%s\t%s to %s\tchange %s\t%s, %s\n", printable(asString(r["name"])), dicomMaybe(r["before"], ""), dicomMaybe(r["after"], printable(asString(r["unit"]))),
			dicomMaybe(r["change"], ""), printable(asString(r["source"])), dicomBeyond(r["beyondMeasurementError"]))
	}
	for _, note := range asList(side["notes"]) {
		fmt.Println("note:", printable(asString(note)))
	}
}
