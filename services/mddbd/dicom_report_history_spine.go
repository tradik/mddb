package main

import "mddb/internal/spine"

// What the history of a report has of the spine.

func (l *dicomMeasures) addHeights(names [3]string, at string, h *spine.Heights) {
	for i, value := range [3]*float64{&h.AnteriorMm, &h.MiddleMm, &h.PosteriorMm} {
		l.addPlace(names[i], at, value, nil)
	}
}

// addSome adds a value that is above 0, and nothing for the usual 0.
func (l *dicomMeasures) addSome(name, at string, value *float64) {
	if value != nil && *value > 0 {
		l.addPlace(name, at, value, nil)
	}
}

func spineAtDate(result any, d *dicomReportDate) {
	sp, l := result.(*spine.Spine), dicomMeasures{}
	for i := range sp.Vertebrae {
		v := &sp.Vertebrae[i]
		l.addHeights(vertebraHeights, v.Label, &v.Heights)
		l.addPlace("vertebraDensityHu", v.Label, v.TrabecularHu, nil)
		l.addPlace("canalDepthMm", v.Label, v.CanalMm, nil)
		l.addSome("rimUpperMm", v.Label, &v.UpperRim.ExtentMm)
		l.addSome("rimLowerMm", v.Label, &v.LowerRim.ExtentMm)
	}
	for i := range sp.Discs {
		v := &sp.Discs[i]
		l.addHeights(discHeights, v.Label, &v.Heights)
		l.addSome("discGasMl", v.Label, &v.GasMl)
		l.addSome("discCalciumMl", v.Label, v.CalciumMl)
	}
	for i := range sp.Alignments {
		v := &sp.Alignments[i]
		l.addPlace("offsetForwardMm", v.Label, &v.SagittalMm, nil)
		l.addPlace("offsetSidewaysMm", v.Label, &v.CoronalMm, nil)
	}
	for i := range sp.Curvatures {
		if v := &sp.Curvatures[i]; v.Kind == spine.CurveLumbar {
			l.addPlace("curveSagittalDegrees", v.From+" to "+v.To, &v.SagittalDegrees, nil)
			l.addPlace("curveCoronalDegrees", v.From+" to "+v.To, &v.CoronalDegrees, nil)
		}
	}
	d.Measures, d.ToReview, d.Limits = l, spineMarks(sp), sp.Warnings
	if !sp.LabelsCertain {
		d.Limits = append([]string{"The names of the vertebrae are not certain."}, d.Limits...)
	}
}

var (
	vertebraHeights = [3]string{"vertebraHeightFrontMm", "vertebraHeightMiddleMm", "vertebraHeightBackMm"}
	discHeights     = [3]string{"discHeightFrontMm", "discHeightMiddleMm", "discHeightBackMm"}
	heightNames     = [3]string{"anteriorMm", "middleMm", "posteriorMm"}
)

// spineNames are the names in a report, by those of a comparison.
var spineNames = map[string]string{
	spine.MeasureTrabecular: "vertebraDensityHu", spine.MeasureCanal: "canalDepthMm", spine.MeasureUpperRim: "rimUpperMm", spine.MeasureLowerRim: "rimLowerMm",
	spine.MeasureGas: "discGasMl", spine.MeasureCalcium: "discCalciumMl", spine.MeasureSagittal: "offsetForwardMm", spine.MeasureCoronal: "offsetSidewaysMm",
	"sagittalDegrees": "curveSagittalDegrees", "coronalDegrees": "curveCoronalDegrees",
}

// spineName is the name of a measurement of a comparison: a height is that of a
// body or of a disc space.
func spineName(kind, measurement string) string {
	for i, name := range heightNames {
		switch {
		case name != measurement:
		case kind == spine.KindDisc:
			return discHeights[i]
		default:
			return vertebraHeights[i]
		}
	}
	return spineNames[measurement]
}

func spineBetween(before, after any, c *dicomReportChange) {
	found, err := spine.Compare(before.(*spine.Spine), after.(*spine.Spine), spine.CompareOptions{})
	if err != nil {
		c.unmatched(err)
		return
	}
	c.matched(found.MatchedBy, found.Warnings)
	for i := range found.Levels {
		l := &found.Levels[i]
		for j := range l.Changes {
			v := &l.Changes[j]
			c.addAt(&dicomDifferenceAt{
				name: spineName(l.Kind, v.Measurement), at: v.Label, before: v.Before, after: v.After, change: v.Change, percent: v.ChangePercent, flagged: v.Marked,
			})
		}
	}
}

func spineTrends(results []any) (names []string, reason string) {
	for _, r := range results {
		if !r.(*spine.Spine).LabelsCertain {
			return nil, "No trend: the names of the vertebrae are not certain at every date, so a name may stand for another level."
		}
	}
	names = append(names, vertebraHeights[:]...)
	names = append(names, discHeights[:]...)
	return append(names, "vertebraDensityHu", "canalDepthMm", "offsetForwardMm", "offsetSidewaysMm", "curveSagittalDegrees"), ""
}
