package main

import (
	"slices"
	"strings"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/stats"
)

// What the history of a report has of the aorta and of the body. The spine is in
// dicom_report_history_spine.go.

func (l *dicomMeasures) addPlace(name, at string, value *float64, u *stats.Uncertainty) {
	if value != nil {
		m := newMeasure(name, *value, u)
		m.At = at
		*l = append(*l, m)
	}
}

func aortaAtDate(result any, d *dicomReportDate) {
	a, l := result.(*aorta.Aorta), dicomMeasures{}
	l.addAorta(a)
	l.addZones(a, "")
	for _, z := range newDicomAortaBrief(a).Iliacs {
		l.addPlace("iliacMaxMm", iliacLabel(z.Name), &z.MaxMm, &z.Uncertainty)
	}
	d.Measures, d.ToReview, d.Limits = l, aortaMarks(a), a.Warnings
	if !a.ZonesCertain {
		d.Limits = append([]string{"The parts of the aorta are not certain."}, d.Limits...)
	}
}

const (
	dicomAortaMax     = "aortaMaxMm"
	dicomAortaPartMax = "aortaPartMaxMm"
)

// addZones adds the largest diameter of each part of the aorta but one.
func (l *dicomMeasures) addZones(a *aorta.Aorta, but aorta.Zone) {
	for i := range a.Summary.Zones {
		if z := &a.Summary.Zones[i]; z.Zone != but {
			l.addPlace(dicomAortaPartMax, dicomZoneLabels[z.Zone], &z.MaxMm, &z.Uncertainty)
		}
	}
}

// widestStation is the cross-section with the largest diameter, nil without one.
func widestStation(a *aorta.Aorta) *aorta.Station {
	if n := a.Summary.MaxStation; n < len(a.Stations) {
		return &a.Stations[n]
	}
	return nil
}

// sameAsLargest reports whether m is the largest diameter of the part that holds the
// largest of the whole aorta: the same number a second time.
func sameAsLargest(list []dicomReportMeasure, m *dicomReportMeasure) bool {
	return m.Name == dicomAortaPartMax && slices.ContainsFunc(list, func(whole dicomReportMeasure) bool {
		if whole.Name != dicomAortaMax || whole.Value != m.Value {
			return false
		}
		for zone, label := range dicomZoneLabels {
			if part, _, _ := strings.Cut(whole.At, " at "); label == m.At {
				return part == dicomZoneParts[zone]
			}
		}
		return false
	})
}

func iliacLabel(side string) string { return side + " common iliac artery" }

// aortaNames are the measures of a comparison, of the whole vessel and of a part.
var aortaNames = map[string][2]string{
	aorta.MeasureDiameter:   {"aortaMaxMm", "aortaPartMaxMm"},
	aorta.MeasureEquivalent: {"aortaPartEquivalentMm", "aortaPartEquivalentMm"},
	aorta.MeasureVolume:     {"aortaCalciumMm3", "aortaPartCalciumMm3"},
}

func aortaBetween(before, after any, c *dicomReportChange) {
	found, err := aorta.Compare(before.(*aorta.Aorta), after.(*aorta.Aorta), aorta.CompareOptions{IntervalDays: float64(derefInt(c.Days, 0))})
	if err != nil {
		c.unmatched(err)
		return
	}
	c.matched(found.MatchedBy, found.Warnings)
	add := func(v *aorta.Change, part int, at string) {
		d := &dicomDifferenceAt{
			name: aortaNames[v.Measurement][part], at: at, before: v.Before, after: v.After, change: v.Change, uncertainty: &v.Uncertainty,
			percent: v.ChangePercent, beyond: &v.BeyondMeasurementError, flagged: v.Marked,
		}
		if p := v.PerYear; p != nil {
			d.perYear = &dicomReportValue{p.Value, &stats.Uncertainty{PlusMinus: p.PlusMinus, Basis: []stats.Term{}, Interval: &stats.Interval{Low: p.Low, High: p.High}}}
		}
		c.addAt(d)
	}
	for i := range found.Maximum {
		add(&found.Maximum[i], 0, "")
	}
	if found.Calcium != nil {
		add(found.Calcium, 0, "")
	}
	for i := range found.Segments {
		s := &found.Segments[i]
		// Parts of 20 mm can share a name, so they are counted.
		at := joinWords("part "+dicomNumber(float64(i+1)), dicomZoneLabels[s.Zone], s.Level)
		for j := range s.Changes {
			add(&s.Changes[j], 1, at)
		}
	}
}

func aortaTrends(results []any) (names []string, reason string) {
	names = []string{"iliacMaxMm"}
	certain, contrast := true, map[bool]bool{}
	for _, r := range results {
		a := r.(*aorta.Aorta)
		contrast[a.Contrast], certain = true, certain && a.ZonesCertain
	}
	if certain {
		names = append(names, "aortaPartMaxMm")
	}
	if len(contrast) == 1 {
		names = append(names, "aortaCalciumMm3")
	}
	return names, "A trend is that of the part of the vessel each scan shows. The comparisons use only what both scans show."
}

func bodyAtDate(result any, d *dicomReportDate) {
	b, l := result.(*bodycomp.Body), dicomMeasures{}
	for _, name := range l.addBody(b) {
		d.Limits = append(d.Limits, sentenceStart(dicomReportLabels[name])+" is at least this large: a part of the body was outside the scanned field.")
	}
	d.Measures = l
	if !b.Reference.LevelCertain {
		d.Limits = append(d.Limits, "The level "+b.Reference.Level+" is not certain.")
	}
	d.Limits = append(d.Limits, b.Warnings...)
}

// bodyNames are the names in a report that differ from those of the package.
var bodyNames = map[string]string{"muscleHu": "muscleMeanHu", "bodyMl": "trunkVolumeMl"}

func bodyBetween(before, after any, c *dicomReportChange) {
	found, err := bodycomp.Compare(before.(*bodycomp.Body), after.(*bodycomp.Body))
	if err != nil {
		c.unmatched(err)
		return
	}
	brief := briefBodyChanges(found)
	c.matched(found.MatchedBy, brief.Warnings)
	list := append(append([]bodycomp.Difference{}, found.AtLevel...), found.OverRange...)
	for i := range brief.Overall {
		v := &brief.Overall[i]
		c.addAt(&dicomDifferenceAt{
			name: labelled(bodyNames, v.Measurement), before: v.Before, after: v.After, change: v.Change, uncertainty: v.Uncertainty,
			percent: list[i].Percent, beyond: v.Beyond, flagged: v.Beyond != nil && *v.Beyond,
		})
	}
}

func bodyTrends(results []any) (names []string, reason string) {
	names = []string{"bodyAreaCm2", "subcutaneousFatCm2", "visceralFatCm2", "visceralToSubcutaneous", "muscleCm2"}
	first := results[0].(*bodycomp.Body)
	position, contrast := true, true // the same at all dates
	for _, r := range results {
		b := r.(*bodycomp.Body)
		if at := &b.Reference; !at.LevelCertain || at.Level != first.Reference.Level {
			return nil, "No trend: the level of the body is not certainly the same at every date."
		}
		position = position && b.Position == first.Position
		contrast = contrast && derefBool(b.ContrastAgent, false) == derefBool(first.ContrastAgent, false)
	}
	if position {
		names = append(names, "circumferenceMm")
	}
	if contrast {
		names = append(names, "muscleMeanHu")
	}
	return names, ""
}
