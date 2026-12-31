package main

import (
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bowel"
)

// What changed in the bowel between two dates of a report.

// addMeasured adds a change with its error. passing marks what differs from hour
// to hour: it is never marked and has no rate in a year.
func (c *dicomReportChange) addMeasured(name, at string, v *measured.Change, passing bool) {
	c.addJudged(name, at, v, !passing && v.NotJudged == "" && v.BeyondMeasurementError)
	if passing {
		c.Differences[len(c.Differences)-1].PerYear = nil
	}
}

// addJudged adds a change with its error, flagged when it reached a limit.
func (c *dicomReportChange) addJudged(name, at string, v *measured.Change, flagged bool) {
	d := &dicomDifferenceAt{
		name: name, at: at, before: v.Before.Value, after: v.After.Value, change: v.Change, uncertainty: intervalError(v.Change, &v.Uncertainty), percent: v.Percent, flagged: flagged,
	}
	if v.NotJudged == "" {
		d.beyond = &v.BeyondMeasurementError
	} else if why := "Some differences are not held against their error: " + sentence(v.NotJudged); !slices.Contains(c.Limits, why) {
		c.Limits = append(c.Limits, why)
	}
	c.addAt(d)
}

func bowelBetween(before, after any, c *dicomReportChange) {
	a, b := before.(*bowel.Bowel), after.(*bowel.Bowel)
	found, err := bowel.Compare(a, b)
	if err != nil {
		c.unmatched(err)
		return
	}
	c.matched(found.AlignedBy, append(found.Warnings, found.Limits...))
	for _, v := range bowelPassing(found) {
		c.addMeasured(v.name, "", v.change, true)
	}
	const content = "the content of the bowel or to the scan"
	for i := range found.Widest {
		w := &found.Widest[i]
		at := labelled(bowelClassLabels, w.Class)
		if w.CalibreMm != nil {
			c.addMeasured("bowelCalibreMm", at, w.CalibreMm, true)
		}
		c.onOneDate(w.Status == bowel.StatusOnlyBefore, w.Status == bowel.StatusOnlyAfter, at, content)
	}
	for i := range found.Outpouchings {
		p := &found.Outpouchings[i]
		c.addMeasured("bowelOutpouchings", labelled(bowelQuadrantLabels, p.Quadrant), &p.Count, false)
	}
	for i := range found.CalibreChanges {
		p := &found.CalibreChanges[i]
		at := joinWords(bowelPlaceOf(bowelPlaceAt(p, a, b)), bowelKindLabels[bowel.KindCalibre])
		if p.CalibreRatio != nil {
			c.addMeasured("bowelCalibreRatio", at, p.CalibreRatio, false)
		}
		c.onOneDate(p.Status == bowel.StatusOnlyBefore, p.Status == bowel.StatusOnlyAfter, at, content)
	}
}

// bowelPlaceAt is the place of a change, on the later date if it is there.
func bowelPlaceAt(p *bowel.PlaceChange, before, after *bowel.Bowel) *bowel.PlaceToReview {
	if p.After != nil {
		return &after.PlacesToReview[*p.After]
	}
	return &before.PlacesToReview[*p.Before]
}

type bowelPassingChange struct {
	name   string
	change *measured.Change
}

// bowelPassing are the values that differ from hour to hour, by the names of a
// report.
func bowelPassing(c *bowel.Comparison) []bowelPassingChange {
	return []bowelPassingChange{
		{"bowelGasMl", &c.Contents.GasMl}, {"bowelFluidMl", &c.Contents.FluidMl}, {"bowelDenseMl", &c.Contents.DenseMl},
		{"gasFluidLevels", &c.Levels}, {"gasOutsideBowelMl", &c.GasOutsideBowelMl},
	}
}

func bowelTrends([]any) (names []string, reason string) {
	return nil, "No trend: gas, fluid and calibre of the bowel change from hour to hour."
}
