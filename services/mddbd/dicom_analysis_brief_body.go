package main

import (
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/stats"
)

// The short forms of the build of the body.

type dicomBodyBrief struct {
	Level        string `json:"level"`
	LevelCertain bool   `json:"levelCertain"`
	Basis        string `json:"basis"`
	// Slice is the one closest to the level.
	Slice      int      `json:"slice"`
	SlabMm     float64  `json:"slabMm"`
	Position   string   `json:"position"`
	ArmsBeside bool     `json:"armsBeside"`
	OutlineCut bool     `json:"outlineCut"`
	Warnings   []string `json:"warnings"`
	// AtLevel are means over slabMm to each side of the level, OverRange the
	// volumes over the part of the abdomen in the scan.
	AtLevel   []dicomBodyValue `json:"atLevel"`
	OverRange []dicomBodyValue `json:"overRange"`
}

type dicomBodyValue struct {
	Measurement string  `json:"measurement"`
	Unit        string  `json:"unit"`
	Value       float64 `json:"value"`
	// LowerBound: a part of the body was outside the scanned field.
	LowerBound  bool               `json:"lowerBound"`
	Uncertainty *stats.Uncertainty `json:"uncertainty"`
}

func newDicomBodyBrief(b *bodycomp.Body) dicomBodyBrief {
	r, m, t := &b.Reference, &b.Reference.Slab, &b.Totals
	out := dicomBodyBrief{
		Level: r.Level, LevelCertain: r.LevelCertain, Basis: r.Basis, Slice: r.Slice, SlabMm: r.SlabMm, Position: b.Position,
		ArmsBeside: b.ArmsBeside, OutlineCut: b.OutlineCut, Warnings: b.Warnings,
	}
	value := func(name, unit string, v *measured.Value) dicomBodyValue {
		return dicomBodyValue{name, unit, v.Value, v.LowerBound, intervalError(v.Value, &v.Uncertainty)}
	}
	out.AtLevel = []dicomBodyValue{
		value("bodyAreaCm2", "cm²", &m.BodyAreaCm2), value("circumferenceMm", "mm", &m.CircumferenceMm),
		value("anteroposteriorMm", "mm", &m.AnteroposteriorMm), value("transverseMm", "mm", &m.TransverseMm),
		value("subcutaneousFatCm2", "cm²", &m.SubcutaneousFatCm2), value("visceralFatCm2", "cm²", &m.VisceralFatCm2),
		value("intermuscularFatCm2", "cm²", &m.IntermuscularFatCm2), value("muscleCm2", "cm²", &m.MuscleCm2),
	}
	if m.VisceralToSubcutaneous != nil {
		out.AtLevel = append(out.AtLevel, value("visceralToSubcutaneous", "", m.VisceralToSubcutaneous))
	}
	if m.MuscleHu != nil {
		out.AtLevel = append(out.AtLevel, value("muscleHu", "HU", m.MuscleHu))
	}
	out.OverRange = []dicomBodyValue{
		value("bodyMl", "ml", &t.BodyMl), value("subcutaneousFatMl", "ml", &t.SubcutaneousFatMl), value("visceralFatMl", "ml", &t.VisceralFatMl),
	}
	return out
}

// intervalError gives an interval around a value in the form the module uses
// elsewhere: plusMinus is its longer side.
func intervalError(value float64, i *measured.Interval) *stats.Uncertainty {
	below, above := roundTo(value-i.Low, 2), roundTo(i.High-value, 2)
	u := &stats.Uncertainty{PlusMinus: max(below, above), Basis: make([]stats.Term, len(i.Sources))}
	for n, source := range i.Sources {
		u.Basis[n] = stats.Term{Source: source.Basis, PlusMinus: max(source.Minus, source.Plus)}
	}
	if below != above {
		u.Interval = &stats.Interval{Low: i.Low, High: i.High}
	}
	if below < above {
		u.Bias = stats.BiasLow
	}
	return u
}

type dicomBodyChange struct {
	dicomDifference
	Uncertainty *stats.Uncertainty `json:"uncertainty"`
	// Beyond is absent for a change that is not held against its error.
	Beyond *bool `json:"beyondMeasurementError,omitempty"`
}

type dicomBodyWhole struct {
	dicomBodyChange
	// NotJudged says why a change is not held against its error.
	NotJudged string `json:"notJudged,omitempty"`
}

// briefBodyChanges lists all changes; to review are those beyond their error,
// as there is no other threshold.
func briefBodyChanges(c *bodycomp.Comparison) dicomPairBrief[dicomBodyWhole, dicomBodyChange] {
	b := dicomPairBrief[dicomBodyWhole, dicomBodyChange]{
		MatchedBy: c.MatchedBy, Warnings: make([]string, len(c.Notes)), Overall: []dicomBodyWhole{}, ChangesToReview: []dicomBodyChange{},
	}
	for i := range c.Notes {
		b.Warnings[i] = c.Notes[i].Text
	}
	for _, list := range [2][]bodycomp.Difference{c.AtLevel, c.OverRange} {
		for i := range list {
			d := &list[i]
			change := dicomBodyChange{
				dicomDifference: dicomDifference{d.Measure, d.Unit, d.Before.Value, d.After.Value, d.Change.Change},
				Uncertainty:     intervalError(d.Change.Change, &d.Uncertainty),
			}
			if d.NotJudged == "" {
				change.Beyond = &d.BeyondMeasurementError
			}
			b.Overall = append(b.Overall, dicomBodyWhole{change, d.NotJudged})
			if d.BeyondMeasurementError {
				b.ChangesToReview = append(b.ChangesToReview, change)
			}
		}
	}
	return b
}
