package main

import (
	"fmt"
	"math"
	"strings"

	"mddb/internal/wall"
)

// The section wall of a report: the study itself, the dates before it, and what
// changed between them.

var (
	wallKindLabels = map[string]string{
		wall.KindWallOpening: "possible opening in the abdominal wall", wall.KindGroin: "possible protrusion in the groin", wall.KindHiatus: "possible protrusion above the diaphragm",
		wall.KindSeparation: "rectus muscles farther apart than the reference",
	}
	wallLocationLabels = map[string]string{
		wall.LocationMidline: "midline", wall.LocationAboveUmbilicus: "midline above the umbilicus", wall.LocationUmbilicus: "midline at the umbilicus",
		wall.LocationBelowUmbilicus: "midline below the umbilicus", wall.LocationLateral: "side wall", wall.LocationGroin: "groin", wall.LocationHiatus: "opening of the diaphragm for the oesophagus",
	}
	// wallNames are the names in a report by those of the package, in the order they
	// are listed.
	wallNames = [][2]string{
		{wall.MeasureOpeningWidth, "openingWidthMm"}, {wall.MeasureOpeningLength, "openingLengthMm"}, {wall.MeasureOpeningArea, "openingAreaCm2"},
		{wall.MeasureVolume, "protrusionMl"}, {wall.MeasureHeight, "protrusionHeightMm"}, {wall.MeasureSacWidth, "protrusionWidthMm"},
		{wall.MeasureSacLength, "protrusionLengthMm"}, {wall.MeasureNeckToSac, "openingToProtrusion"}, {wall.MeasureCalibre, "groinCalibreMm"},
		{wall.MeasureExcess, "groinExcessMl"}, {wall.MeasureAboveDiaphragm, "hiatusAboveMm"}, {wall.MeasureHiatusWidth, "hiatusWidthMm"},
		{wall.MeasureSeparation, "separationWidthMm"}, {wall.MeasureSeparationLength, "separationLengthMm"},
	}
)

func wallPlaceWords(location, side string) string {
	return strings.TrimSpace(side + " " + labelled(wallLocationLabels, location))
}

func wallPlaceOf(p *wall.PlaceToReview) string {
	return joinWords(wallPlaceWords(p.Location, p.Side), p.Level)
}

// clarityWords closes the line of a place. The number says nothing about how
// probable a finding is.
func clarityWords(confidence float64) string {
	return fmt.Sprintf("Clarity in the pictures: %s of 1, no probability.", dicomNumber(confidence))
}

func wallMarks(w *wall.Wall) []string {
	var out []string
	for i := range w.PlacesToReview {
		p := &w.PlacesToReview[i]
		text := joinWords(wallPlaceOf(p), wallKindLabels[p.Kind]) + ": " + strings.Join(p.Reasons, " ")
		for _, name := range wallNames {
			if v, ok := p.Measurements[name[0]]; ok {
				text += fmt.Sprintf(" %s: %s.", sentenceStart(dicomReportLabels[name[1]]), plainMeasure(name[1], v.Value, v.Uncertainty))
			}
		}
		out = append(out, text+" "+clarityWords(p.Confidence))
	}
	return out
}

func (l *dicomMeasures) addWall(w *wall.Wall) {
	add := func(name string, v *wall.Value) {
		if v != nil {
			l.add(name, &v.Value, v.Uncertainty)
		}
	}
	l.add("wallPlacesToReview", new(float64(len(w.PlacesToReview))), nil)
	l.add("wallUnclearPlaces", new(float64(len(w.UnclearPlaces))), nil)
	l.add("wallAssessedShare", &w.AssessedShare, nil)
	add("midlineWidestMm", w.Midline.Widest)
	l.add("midlineMedianMm", w.Midline.MedianWidthMm, nil)
	for _, side := range []struct {
		name string
		side *wall.GroinSide
	}{{"groinLeftCalibreMm", w.Groin.Left}, {"groinRightCalibreMm", w.Groin.Right}} {
		if side.side != nil {
			add(side.name, side.side.CalibreMm)
		}
	}
	add("groinAsymmetryMl", w.Groin.AsymmetryMl)
	add("hiatusAboveMm", w.Hiatus.AboveMm)
}

// clockWords is a direction as on a clock seen from the feet.
func clockWords(clock float64) string {
	minutes := int(math.Round(clock * 60))
	return fmt.Sprintf("%d:%02d", (minutes/60+11)%12+1, minutes%60)
}

// wallNotAssessed says which parts were not looked at.
func wallNotAssessed(w *wall.Wall) []string {
	var out []string
	for _, part := range []struct {
		name       string
		assessable bool
		reason     string
	}{
		{"the distance between the rectus muscles", w.Midline.Assessable, w.Midline.Reason}, {"the groins", w.Groin.Assessable, w.Groin.Reason},
		{"the opening of the diaphragm for the oesophagus", w.Hiatus.Assessable, w.Hiatus.Reason},
	} {
		if !part.assessable {
			out = append(out, "Not assessed, "+part.name+": "+sentence(part.reason))
		}
	}
	for _, side := range []struct {
		name string
		side *wall.GroinSide
	}{{"left", w.Groin.Left}, {"right", w.Groin.Right}} {
		if side.side != nil && side.side.CalibreMm == nil {
			out = append(out, "Not measured, thickest structure in the "+side.name+" groin: "+sentence(side.side.Reason))
		}
	}
	for i := range w.NotAssessed {
		a := &w.NotAssessed[i]
		out = append(out, fmt.Sprintf("Not assessed, wall from %s to %s on the clock seen from the feet, over %s mm of height: %s",
			clockWords(a.FromClock), clockWords(a.ToClock), dicomNumber(math.Round(a.ToZMm-a.FromZMm)), sentence(a.Reason)))
	}
	if n := len(w.UnclearPlaces); n > 0 {
		out = append(out, fmt.Sprintf("At %d places the layer cannot be followed and nothing with a border of its own lies beyond it. They are no suggestions.", n))
	}
	return out
}

func reportWall(w *wall.Wall) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addWall(w)
	s.Measures = l
	if n := len(w.StomaLike); n > 0 {
		s.note("At %d places contents with gas reach the skin through the wall, as at a stoma.", n)
	}
	s.Notes = append(s.Notes, midlineNotes(w)...)
	s.close(wallMarks(w), w.Warnings)
	s.Notes = append(s.Notes, wallNotAssessed(w)...)
	s.limits(w.Limits)
	return s
}

func (s *dicomReportSection) limits(list []string) {
	for _, text := range list {
		s.note("Limit: %s", text)
	}
}

func wallAtDate(result any, d *dicomReportDate) {
	w, l := result.(*wall.Wall), dicomMeasures{}
	l.addWall(w)
	for i := range w.PlacesToReview {
		p := &w.PlacesToReview[i]
		for _, name := range wallNames {
			if v, ok := p.Measurements[name[0]]; ok {
				l.addPlace(name[1], wallPlaceOf(p), &v.Value, v.Uncertainty)
			}
		}
	}
	d.Measures, d.ToReview, d.Limits, d.Notes = l, wallMarks(w), append(wallNotAssessed(w), w.Warnings...), midlineNotes(w)
}

func wallBetween(before, after any, c *dicomReportChange) {
	found, err := wall.Compare(before.(*wall.Wall), after.(*wall.Wall))
	if err != nil {
		c.unmatched(err)
		return
	}
	c.matched(found.AlignedBy, found.Warnings)
	add := func(name, at string, v *wall.Change, flagged bool) {
		c.addAt(&dicomDifferenceAt{
			name: name, at: at, before: v.Before, after: v.After, change: v.Change, uncertainty: v.Uncertainty, percent: v.ChangePercent,
			beyond: v.BeyondMeasurementError, flagged: flagged && derefBool(v.BeyondMeasurementError, false),
		})
	}
	if found.Midline != nil {
		// It differs with every breath, near the ribs most, so no change of it is
		// flagged, nor that of a part of the midline below.
		add("midlineWidestMm", "", found.Midline, false)
	}
	names := map[string]string{}
	for _, name := range wallNames {
		names[name[0]] = name[1]
	}
	for i := range found.Places {
		p := &found.Places[i]
		at := joinWords(wallPlaceWords(p.Location, p.Side), p.Level)
		for j := range p.Changes {
			add(names[p.Changes[j].Measurement], at, &p.Changes[j], p.Kind != wall.KindSeparation)
		}
		c.onOneDate(p.Status == wall.StatusOnlyBefore, p.Status == wall.StatusOnlyAfter, joinWords(at, wallKindLabels[p.Kind]), "the scan")
	}
}

// onOneDate says that something was found on one of the dates only.
func (c *dicomReportChange) onOneDate(before, after bool, what, why string) {
	date := "earlier"
	switch {
	case after:
		date = "later"
	case !before:
		return
	}
	c.Limits = append(c.Limits, fmt.Sprintf("%s: found at the %s of the two dates only. The difference may be due to %s.", sentenceStart(what), date, why))
}

func wallTrends([]any) (names []string, reason string) { return []string{"midlineWidestMm"}, "" }
