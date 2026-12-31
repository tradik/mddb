package main

import "mddb/internal/vessels"

// What changed in the vessels between two dates of a report.

func vesselsBetween(before, after any, c *dicomReportChange) {
	found, err := vessels.Compare(before.(*vessels.Vessels), after.(*vessels.Vessels), vessels.CompareOptions{IntervalDays: float64(derefInt(c.Days, 0))})
	if err != nil {
		c.unmatched(err)
		return
	}
	c.Limits = append(c.Limits, found.Warnings...)
	add := func(name, at string, v *vessels.Change) { c.addJudged(name, at, &v.Values, v.Marked) }
	add("vesselCalciumMm3", "", &found.Calcium)
	for i := range found.Vessels {
		x := &found.Vessels[i]
		if x.Name == vessels.NameAorta {
			continue // it has a section of its own
		}
		at := vesselWords(x.Name)
		for j := range x.Changes {
			add(vesselChangeNames[x.Changes[j].Measurement], at, &x.Changes[j])
		}
		for j := range x.Positions {
			if p := &x.Positions[j]; p.Diameter.Marked {
				add("vesselCalibreMm", joinWords(at, dicomNumber(p.DistanceMm)+" mm from its beginning"), &p.Diameter)
			}
		}
	}
	for _, name := range found.OnlyBefore {
		c.onOneDate(true, false, vesselWords(name), "the scan")
	}
	for _, name := range found.OnlyAfter {
		c.onOneDate(false, true, vesselWords(name), "the scan")
	}
}

// vesselChangeNames are the names in a report by those of the package.
var vesselChangeNames = map[string]string{
	vessels.MeasureOrigin: "vesselOriginMm", vessels.MeasureTypical: "vesselTypicalMm", vessels.MeasureNarrowing: "vesselNarrowestPercent",
	vessels.MeasureCalcium: "vesselCalciumMm3",
}

func vesselsTrends(results []any) (names []string, reason string) {
	for _, r := range results {
		if r.(*vessels.Vessels).Contrast.State != results[0].(*vessels.Vessels).Contrast.State {
			return nil, "No trend: the scans are not at the same phase of the contrast agent."
		}
	}
	return []string{"vesselTypicalMm", "vesselCalciumMm3"}, ""
}
