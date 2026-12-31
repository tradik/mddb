package stonefacts

import (
	"mddb/internal/bodycomp/measured"
)

// Factor is a measurement next to its reference points.
type Factor struct {
	Name  string          `json:"name"`
	Value *measured.Value `json:"value"`
	// Text is the value of a factor that is no number.
	Text       string    `json:"text,omitempty"`
	Unit       string    `json:"unit,omitempty"`
	References []float64 `json:"references,omitempty"`
	Reference  string    `json:"reference,omitempty"`
	// Relation is one of the Relation constants.
	Relation string `json:"relation"`
	// WithinError: a reference point lies inside the interval of the value, so the
	// relation can be the other one.
	WithinError bool `json:"withinError"`
	// Reason says why there is no value, or what limits it.
	Reason string `json:"reason,omitempty"`
}

// The names of the factors.
const (
	FactorSize     = "largestDiameter"
	FactorDensity  = "meanDensity"
	FactorSkin     = "skinToStoneDistance"
	FactorPosition = "position"
)

// The values of Factor.Relation.
const (
	RelationBelow       = "below"
	RelationBetween     = "between"
	RelationAbove       = "above"
	RelationSame        = "same"
	RelationOther       = "other"
	RelationNotMeasured = "notMeasured"
)

// factorOf holds a number against marks in rising order. A value at a mark
// counts as above it.
func factorOf(name, unit string, v *measured.Value, marks []float64, reason string) Factor {
	f := Factor{Name: name, Unit: unit, Value: v, References: marks, Relation: RelationNotMeasured, Reason: reason}
	if v == nil {
		return f
	}
	switch {
	case v.Value < marks[0]:
		f.Relation = RelationBelow
	case v.Value >= marks[len(marks)-1]:
		f.Relation = RelationAbove
	default:
		f.Relation = RelationBetween
	}
	for _, m := range marks {
		f.WithinError = f.WithinError || v.Uncertainty.Low < m && v.Uncertainty.High >= m
	}
	return f
}

// factors restate the measurements next to the reference points.
func (f *Facts) factors(o *Options) []Factor {
	density := f.Density.ContrastReason
	if density == "" && f.Density.Bias == BiasLow {
		density = "the focus is small for the voxels, so its density reads lower than it is"
	}
	place := Factor{Name: FactorPosition, Text: f.Position.Third, Reference: o.PositionMark, Relation: RelationOther, Reason: f.Position.Reason}
	switch f.Position.Third {
	case "":
		place.Relation = RelationNotMeasured
	case o.PositionMark:
		place.Relation = RelationSame
	}
	for _, t := range f.Position.ThirdsPossible {
		place.WithinError = place.WithinError || (t == o.PositionMark) != (place.Relation == RelationSame)
	}
	return []Factor{
		factorOf(FactorSize, "mm", &f.Size.LargestDiameterMm, o.SizeMarksMm, ""),
		factorOf(FactorDensity, "HU", &f.Density.MeanHu, []float64{o.DensityMarkHu}, density),
		factorOf(FactorSkin, "mm", f.SkinDistance.MeanMm, []float64{o.SkinDistanceMarkMm}, f.SkinDistance.Reason),
		place,
	}
}
