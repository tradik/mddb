package main

import (
	"fmt"
	"strings"
)

// What "dicom vessels" prints.

func printDicomVessels(a map[string]any) {
	v := asMap(a["vessels"])
	fmt.Println(printable(asString(asMap(v["contrast"])["statement"])))
	if v["treeAvailable"] != true {
		fmt.Printf("no branches were followed\t%s\n", printable(asString(v["treeStatement"])))
	}
	fmt.Printf("smallest diameter the scan supports\t%s mm\n", dicomNumber(v["smallestCalibreMm"]))
	for _, item := range asList(v["systems"]) {
		if s := asMap(item); s["available"] == true {
			dicomVesselSystem(s)
		}
	}
	if cava := asMap(v["venaCava"]); cava != nil {
		outline := "outline shows"
		if cava["approximate"] == true {
			outline = "outline is an approximation"
		}
		fmt.Printf("vena cava\t%d cross-sections\t%s\n", len(asList(cava["stations"])), outline)
	}
	fmt.Printf("calcium in the walls of vessels other than the aorta\t%s\n", dicomValue(asMap(asMap(v["calcium"])["volumeMm3"]), "mm³"))
	for _, item := range asList(v["placesToReview"]) {
		dicomVesselPlace(asMap(item))
	}
	masks := asMap(a["masks"])
	for _, item := range asList(masks["places"]) {
		m := asMap(item)
		dicomStoredMask(fmt.Sprintf("place %.0f", asFloat(m["place"])+1), m["key"])
	}
	dicomStoredMasks(masks)
	dicomWarnings(v["warnings"])
	dicomLimits(v["limits"])
}

// dicomVesselSystem prints the vessels with a name, the number of the others, and
// how far they were followed.
func dicomVesselSystem(s map[string]any) {
	fmt.Printf("%s\tdiameter behind the origin\tusual diameter\tlength\tcalcium\n", printable(asString(s["system"])))
	unnamed := 0
	for _, item := range asList(s["vessels"]) {
		x := asMap(item)
		if x["name"] == "unnamed" {
			unnamed++
			continue
		}
		fmt.Printf("  %s\t%s\t%s\t%s\t%s\n", printable(asString(x["name"])), dicomValue(asMap(x["originMm"]), "mm"), dicomValue(asMap(x["typicalMm"]), "mm"),
			dicomValue(asMap(x["lengthMm"]), "mm"), dicomValue(asMap(x["calciumMm3"]), "mm³"))
	}
	if unnamed > 0 {
		fmt.Printf("  without a name\t%d\n", unnamed)
	}
	coverage := asMap(s["coverage"])
	fmt.Println("  " + printable(asString(coverage["statement"])))
	for _, item := range asList(coverage["unresolved"]) {
		u := asMap(item)
		fmt.Printf("  not measured\t%s\t%s\n", printable(asString(u["name"])), printable(asString(u["statement"])))
	}
}

func dicomVesselPlace(p map[string]any) {
	voxel := asMap(asMap(p["centre"])["voxel"])
	against := ""
	if c := asMap(p["comparison"]); c != nil {
		against = " against " + dicomValue(c, "mm")
	}
	fmt.Printf("to review\t%s\t%s\t%s mm from its beginning\tat %.0f,%.0f,%.0f\n", printable(asString(p["name"])), printable(asString(p["kind"])), dicomNumber(p["distanceMm"]),
		asFloat(voxel["slice"]), asFloat(voxel["row"]), asFloat(voxel["column"]))
	fmt.Printf("  %s\t%s%s\tlimit %s\n", printable(asString(p["measurement"])), dicomValue(asMap(p["value"]), asString(p["unit"])), against, dicomNumber(p["threshold"]))
	for _, reason := range asList(p["reasons"]) {
		fmt.Println("  " + printable(asString(reason)))
	}
	fmt.Printf("  clarity in the pictures %s of 1, no probability\n", dicomNumber(p["confidence"]))
}

func printDicomVesselsChanges(a map[string]any) {
	c := asMap(a["comparison"])
	fmt.Printf("contrast agent at both dates\t%s\n", printable(asString(c["phase"])))
	line := func(start, name string, change map[string]any) {
		v := asMap(change["values"])
		judged := dicomBeyond(v["beyondMeasurementError"])
		if why := asString(v["notJudged"]); why != "" {
			judged = "not judged: " + printable(why)
		}
		fmt.Printf("%s%s\t%s\t%s to %s %s\tchange %s%s, %s\n", start, printable(name), printable(asString(change["measurement"])), dicomNumber(asMap(v["before"])["value"]),
			dicomNumber(asMap(v["after"])["value"]), printable(asString(change["unit"])), dicomNumber(v["change"]), dicomError(v["uncertainty"]), judged)
	}
	line("", "all vessels but the aorta", asMap(c["calcium"]))
	for _, item := range asList(c["vessels"]) {
		x := asMap(item)
		for _, change := range asList(x["changes"]) {
			line("", asString(x["name"]), asMap(change))
		}
	}
	for _, item := range asList(c["changesToReview"]) {
		change := asMap(item)
		name := asString(change["vessel"])
		if name == "" {
			name = "all vessels but the aorta"
		}
		line("to review ", name, change)
	}
	for _, status := range []string{"onlyBefore", "onlyAfter"} {
		var names []string
		for _, name := range asList(c[status]) {
			names = append(names, printable(asString(name)))
		}
		if len(names) > 0 {
			fmt.Printf("%s\t%s\n", dicomTwoDates(status), strings.Join(names, ", "))
		}
	}
	dicomWarnings(c["warnings"])
}
