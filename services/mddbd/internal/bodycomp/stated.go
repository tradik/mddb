package bodycomp

import (
	"math"
	"time"

	"mddb/internal/bodycomp/measured"
)

// Stated is what the series says about the person at a date. Nothing of it is
// measured in the pictures.
type Stated struct {
	// Date is that of the study.
	Date     time.Time
	WeightKg *float64
	HeightCm *float64
}

// The values of Row.Source.
const (
	// SourceStated: written down at the time of the scan.
	SourceStated = "stated"
	// SourceStatedCalculated: calculated from stated numbers.
	SourceStatedCalculated = "calculatedFromStated"
	// SourceMeasured: measured in the pictures.
	SourceMeasured = "measured"
)

// Row is one number at both dates.
type Row struct {
	Name   string   `json:"name"`
	Unit   string   `json:"unit"`
	Source string   `json:"source"`
	Before *float64 `json:"before"`
	After  *float64 `json:"after"`
	Change *float64 `json:"change"`
	// BeyondMeasurementError is nil for stated numbers, whose error is not known.
	BeyondMeasurementError *bool `json:"beyondMeasurementError"`
}

// SideBySide are stated and measured numbers of two dates.
type SideBySide struct {
	Dates [2]string `json:"dates"`
	Days  int       `json:"days"`
	Rows  []Row     `json:"rows"`
	Notes []string  `json:"notes"`
}

// Stated weights and heights outside these limits are taken as not filled in.
const (
	leastKg, mostKg = 20, 400
	leastCm, mostCm = 100, 250
)

// Together lays the stated weight and height of two dates beside the measures of
// a comparison.
func Together(before, after Stated, c *Comparison) SideBySide {
	out := SideBySide{
		Dates: [2]string{before.Date.Format(time.DateOnly), after.Date.Format(time.DateOnly)},
		Days:  int(math.Round(after.Date.Sub(before.Date).Hours() / 24)),
		Notes: []string{"Weight and height are the numbers written down with the scan. They are not measured in the pictures."},
	}
	weights := [2]*float64{plausible(before.WeightKg, leastKg, mostKg), plausible(after.WeightKg, leastKg, mostKg)}
	tall := [2]*float64{plausible(before.HeightCm, leastCm, mostCm), plausible(after.HeightCm, leastCm, mostCm)}
	for i, s := range [2]Stated{before, after} {
		if s.WeightKg != nil && weights[i] == nil || s.HeightCm != nil && tall[i] == nil {
			out.Notes = append(out.Notes, "The weight or height stated on "+out.Dates[i]+" cannot be right for an adult and is left out.")
		}
	}
	out.Rows = append([]Row{
		row("weight", "kg", SourceStated, weights),
		row("height", "cm", SourceStated, tall),
		row("bodyMassIndex", "kg/m²", SourceStatedCalculated, massIndex(weights, tall)),
	}, measuredRows(c)...)
	return out
}

// massIndex is the body mass index at both dates, nil where a number is missing.
func massIndex(weights, tall [2]*float64) (index [2]*float64) {
	for i := range index {
		if weights[i] != nil && tall[i] != nil {
			metres := *tall[i] / 100
			v := measured.Rounded(*weights[i]/(metres*metres), 1)
			index[i] = &v
		}
	}
	return index
}

// measuredRows are the measures of a comparison as rows.
func measuredRows(c *Comparison) []Row {
	var out []Row
	for _, list := range [2][]Difference{c.AtLevel, c.OverRange} {
		for _, d := range list {
			r := row(d.Measure, d.Unit, SourceMeasured, [2]*float64{&d.Before.Value, &d.After.Value})
			if d.NotJudged == "" {
				r.BeyondMeasurementError = &d.BeyondMeasurementError
			}
			out = append(out, r)
		}
	}
	return out
}

func plausible(v *float64, least, most float64) *float64 {
	if v == nil || !(*v >= least && *v <= most) {
		return nil
	}
	return v
}

func row(name, unit, source string, v [2]*float64) Row {
	r := Row{Name: name, Unit: unit, Source: source, Before: v[0], After: v[1]}
	if v[0] != nil && v[1] != nil {
		change := measured.Rounded(*v[1]-*v[0], 2)
		r.Change = &change
	}
	return r
}
