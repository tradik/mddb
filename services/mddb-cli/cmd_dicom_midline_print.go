package main

import "fmt"

// dicomMidlinePlaces are the names of the standard places in words.
var dicomMidlinePlaces = map[string]string{
	"aboveUmbilicus": "30 mm above the umbilicus", "atUmbilicus": "at the umbilicus", "belowUmbilicus": "20 mm below the umbilicus",
}

// dicomMidline prints where the rectus muscles are farthest apart, and how far at
// the standard places.
func dicomMidline(m map[string]any) {
	if at := asMap(m["widestLocation"]); at != nil {
		printMidlineWidest(at)
	}
	for _, item := range asList(m["aboveReference"]) {
		printMidlineWidePart(asMap(item))
	}
	for _, item := range asList(m["standardPlaces"]) {
		place := asMap(item)
		printMidlineValue(dicomMidlinePlaces[asString(place["place"])], place["widthMm"], place)
	}
}

// printMidlineValue prints the length v, or why from has none.
func printMidlineValue(name string, v any, from map[string]any) {
	if v == nil {
		fmt.Printf("  %s\tnot known: %s\n", name, printable(asString(from["reason"])))
		return
	}
	doubt := ""
	if from["certain"] != true {
		doubt = "\tdoubtful landmark"
	}
	fmt.Printf("  %s\t%s%s\n", name, dicomValue(asMap(v), "mm"), doubt)
}

// printMidlineWidest prints where the muscles are farthest apart.
func printMidlineWidest(at map[string]any) {
	level := asString(at["level"])
	if level == "" {
		level = "no level: " + asString(at["levelUnknown"])
	}
	fmt.Printf("  at\tslice %.0f\t%s\n", asFloat(at["slice"]), printable(level))
	for _, landmark := range [][2]string{{"fromUmbilicusMm", "above the umbilicus"}, {"fromXiphoidMm", "above the xiphoid process"}} {
		from := asMap(at[landmark[0]])
		var v any
		if from["value"] != nil {
			v = from
		}
		printMidlineValue(landmark[1], v, from)
	}
	if at["nearCostalMargin"] == true {
		fmt.Println("  near the ribs, where the muscles run apart in everyone")
	}
}

// printMidlineWidePart prints a part that is wider than the reference.
func printMidlineWidePart(part map[string]any) {
	length, levels := dicomValue(asMap(part["lengthMm"]), "mm"), ""
	if part["atLeast"] == true {
		length += " or more"
	}
	if top, bottom := asString(part["topLevel"]), asString(part["bottomLevel"]); top != "" && bottom != "" {
		levels = printable(top+" to "+bottom) + "\t"
	}
	within := ""
	if part["beyondMeasurementError"] == false {
		within = ", above the reference by no more than its error"
	}
	fmt.Printf("  farther apart than the reference over\t%s\t%sup to %s mm%s\n", length, levels, dicomNumber(part["widestMm"]), within)
}
