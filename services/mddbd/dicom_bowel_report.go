package main

import (
	"fmt"
	"math"
	"strings"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bowel"
)

// The section bowel of a report: the study itself and the dates before it.
// dicom_bowel_report_change.go has what changed between them.

var (
	bowelKindLabels = map[string]string{
		bowel.KindWideCalibre: "wide lumen", bowel.KindCalibre: "abrupt change of the calibre", bowel.KindLevels: "gas-fluid levels", bowel.KindOutsideGas: "gas that may lie outside bowel",
		bowel.KindOutpouchings: "outpouchings", bowel.KindWall: "thick wall", bowel.KindFat: "dense fat around the bowel",
	}
	bowelClassLabels = map[string]string{
		bowel.ClassLarge: "part like large bowel", bowel.ClassSmall: "part like small bowel", bowel.ClassStomach: "part like the stomach",
		bowel.ClassRectum: "part like the rectum", bowel.ClassUndetermined: "part of undetermined class",
	}
	bowelQuadrantLabels = map[string]string{
		bowel.QuadrantUpperLeft: "upper left of the abdomen", bowel.QuadrantUpperRight: "upper right of the abdomen",
		bowel.QuadrantLowerLeft: "lower left of the abdomen", bowel.QuadrantLowerRight: "lower right of the abdomen",
	}
	bowelLocationLabels = map[string]string{
		bowel.LocationWall: "under the upper wall of the abdomen", bowel.LocationDiaphragm: "under the diaphragm", bowel.LocationLiver: "around the liver",
		bowel.LocationRetroperitoneal: "behind the abdominal cavity", bowel.LocationBowelWall: "in the wall of bowel", bowel.LocationBetween: "between loops",
	}
	// bowelNames are the names in a report by those of the package, in the order they
	// are listed.
	bowelNames = [][2]string{
		{bowel.MeasureCalibre, "bowelCalibreMm"}, {bowel.MeasureRatio, "bowelCalibreRatio"}, {bowel.MeasureWide, "bowelWiderSideMm"}, {bowel.MeasureNarrow, "bowelNarrowerSideMm"},
		{bowel.MeasureCount, "bowelCount"}, {bowel.MeasureWidth, "bowelWidestLevelMm"}, {bowel.MeasureVolume, "bowelGasPocketMl"}, {bowel.MeasureSize, "bowelLargestMm"},
		{bowel.MeasureWall, "bowelWallMm"}, {bowel.MeasureFat, "bowelFatHu"}, {bowel.MeasureFatElsewhere, "bowelFatElsewhereHu"}, {bowel.MeasureFatRise, "bowelFatRiseHu"},
	}
)

func bowelPlaceOf(p *bowel.PlaceToReview) string {
	return joinWords(labelled(bowelQuadrantLabels, p.Quadrant), bowelLocationLabels[p.Location], bowelClassLabels[p.Class])
}

func bowelMarks(b *bowel.Bowel) []string {
	var out []string
	for i := range b.PlacesToReview {
		p := &b.PlacesToReview[i]
		text := joinWords(bowelPlaceOf(p), bowelKindLabels[p.Kind]) + ": " + strings.Join(p.Reasons, " ")
		for _, name := range bowelNames {
			v, ok := p.Measurements[name[0]]
			if !ok {
				continue
			}
			text += fmt.Sprintf(" %s: %s", sentenceStart(dicomReportLabels[name[1]]), plainMeasure(name[1], v.Value, intervalError(v.Value, &v.Uncertainty)))
			if m := &p.ComparedWith; m.Measurement == name[0] {
				text += fmt.Sprintf(", compared with %s (%s)", plainAmount(m.Value, m.Unit, nil), m.Basis)
			}
			text += "."
		}
		out = append(out, text+" "+clarityWords(p.Confidence))
	}
	return out
}

func (l *dicomMeasures) addBowel(b *bowel.Bowel) {
	pouches := 0
	for i := range b.PouchesByArea {
		pouches += int(b.PouchesByArea[i].Count.Value)
	}
	l.addMeasured("bowelTracedShare", "", &b.Coverage.TracedShare)
	l.add("bowelPlacesToReview", new(float64(len(b.PlacesToReview))), nil)
	l.addMeasured("bowelGasMl", "", &b.Contents.GasMl)
	l.addMeasured("bowelFluidMl", "", &b.Contents.FluidMl)
	l.addMeasured("bowelDenseMl", "", &b.Contents.DenseMl)
	l.addMeasured("gasOutsideBowelMl", "", &b.GasOutsideBowelMl)
	l.add("gasFluidLevels", new(float64(len(b.Levels))), nil)
	l.add("bowelOutpouchings", new(float64(pouches)), nil)
}

// addMeasured adds a value that may be missing.
func (l *dicomMeasures) addMeasured(name, at string, v *measured.Value) {
	if v != nil {
		l.addPlace(name, at, &v.Value, intervalError(v.Value, &v.Uncertainty))
	}
}

// bowelNotAssessed begins with how much was followed.
func bowelNotAssessed(b *bowel.Bowel) []string {
	share := &b.Coverage.TracedShare
	out := []string{fmt.Sprintf("Followed: %s %% of what may be bowel, at most %s %%. %s", percentWords(share.Value), percentWords(share.Uncertainty.High), b.Coverage.Statement)}
	out = append(out, fmt.Sprintf("Outpouchings were looked for in %s %% of the length of the parts like large bowel.", percentWords(b.OutpouchingsAssessed)))
	if n := len(b.GasUnclear); n > 0 {
		out = append(out, fmt.Sprintf("%d pockets of gas show no wall and have the round form of a loop. They are no suggestions.", n))
	}
	return out
}

func percentWords(share float64) string { return dicomNumber(math.Round(100 * share)) }

func reportBowel(b *bowel.Bowel) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addBowel(b)
	s.Measures = l
	s.Notes = append(s.Notes, bowelNotAssessed(b)...)
	for i := range b.Widest {
		w := &b.Widest[i]
		s.note("Widest calibre, %s, %s: %s.", labelled(bowelClassLabels, w.Class), labelled(bowelQuadrantLabels, w.Quadrant),
			plainMeasure("bowelCalibreMm", w.CalibreMm.Value, intervalError(w.CalibreMm.Value, &w.CalibreMm.Uncertainty)))
	}
	if n := len(b.StomaLike); n > 0 {
		s.note("At %d places contents with gas reach the skin through the wall, as at a stoma.", n)
	}
	s.close(bowelMarks(b), b.Warnings)
	s.limits(b.Limits)
	return s
}

func bowelAtDate(result any, d *dicomReportDate) {
	b, l := result.(*bowel.Bowel), dicomMeasures{}
	l.addBowel(b)
	for i := range b.Widest {
		l.addMeasured("bowelCalibreMm", labelled(bowelClassLabels, b.Widest[i].Class), &b.Widest[i].CalibreMm)
	}
	for i := range b.PouchesByArea {
		if p := &b.PouchesByArea[i]; p.Count.Value > 0 {
			l.addMeasured("bowelOutpouchings", labelled(bowelQuadrantLabels, p.Quadrant), &p.Count)
		}
	}
	d.Measures, d.ToReview, d.Limits = l, bowelMarks(b), append(bowelNotAssessed(b), b.Warnings...)
}
