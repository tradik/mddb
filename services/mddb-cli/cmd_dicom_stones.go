package main

import (
	"fmt"
	"strings"
)

// What "dicom review" prints about a dense focus of a kidney measured as a possible
// stone.

// dicomSpan is a measurement with its range and unit, "-" for a missing one.
func dicomSpan(v any, unit string) string {
	m := asMap(v)
	if m == nil {
		return "-"
	}
	return dicomNumber(m["value"]) + dicomError(m["uncertainty"]) + " " + unit
}

func printDicomStone(f map[string]any) {
	if reason := asString(f["stoneFactsReason"]); reason != "" {
		fmt.Println("  not measured as a stone:", printable(reason))
	}
	s := asMap(f["stoneFacts"])
	if s == nil {
		return
	}
	size, density, skin := asMap(s["size"]), asMap(s["density"]), asMap(s["skinDistance"])
	fmt.Printf("  largest diameter\t%s\n", dicomSpan(size["largestDiameterMm"], "mm"))
	fmt.Printf("  volume\t%s\n", dicomSpan(size["volumeMm3"], "mm³"))
	fmt.Printf("  mean density\t%s\n", dicomSpan(density["meanHu"], "HU"))
	fmt.Printf("  distance to the skin\t%s\n", dicomSpan(skin["meanMm"], "mm"))
	for _, item := range asList(s["planningFactors"]) {
		p := asMap(item)
		var marks []string
		for _, mark := range asList(p["references"]) {
			marks = append(marks, dicomNumber(mark))
		}
		if mark := asString(p["reference"]); mark != "" {
			marks = append(marks, printable(mark))
		}
		line := fmt.Sprintf("  beside a mark\t%s\t%s\tmarks %s %s", printable(asString(p["name"])), printable(asString(p["relation"])), strings.Join(marks, ", "), printable(asString(p["unit"])))
		if p["withinError"] == true {
			line += "\twithin the error"
		}
		fmt.Println(strings.TrimRight(line, " "))
	}
	for _, item := range asList(s["outcomeEstimates"]) {
		printDicomEstimate(asMap(item))
	}
	fmt.Println("  note:", printable(asString(s["statement"])))
}

// printDicomEstimate prints the published rate of the group the focus belongs to.
func printDicomEstimate(e map[string]any) {
	fmt.Printf("  published rate\t%s\t%s, %s\n", printable(asString(e["name"])), printable(asString(e["treatment"])), printable(asString(e["outcome"])))
	if g := asMap(e["estimate"]); g != nil {
		line := fmt.Sprintf("    %s %% with a score of %s", dicomNumber(g["percent"]), dicomNumber(g["score"]))
		if g["lowPercent"] != nil {
			line += fmt.Sprintf(", 95 %% confidence interval %s to %s", dicomNumber(g["lowPercent"]), dicomNumber(g["highPercent"]))
		}
		if e["lowPercent"] != e["highPercent"] {
			line += fmt.Sprintf(", %s to %s %% within the errors of the measurements", dicomNumber(e["lowPercent"]), dicomNumber(e["highPercent"]))
		}
		fmt.Println(line)
	} else {
		fmt.Println("    not applicable because", dicomTexts(e["reasons"], "; "))
	}
	fmt.Printf("    from %s patients, %s\n", dicomNumber(asMap(e["population"])["patients"]), dicomCitation(e["citation"]))
	if notes := dicomTexts(e["notes"], "; "); notes != "" {
		fmt.Println("    notes:", notes)
	}
}
