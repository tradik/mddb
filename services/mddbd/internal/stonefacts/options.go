package stonefacts

import (
	"fmt"
	"slices"

	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// The reference points of the planning factors, all in one place. They are marks
// to compare a measurement with, set near values that urological publications
// often use. This software has not validated them.
const (
	DefaultDensityMarkHu      = 1000.0
	DefaultSkinDistanceMarkMm = 100.0
	DefaultPositionMark       = ThirdLower
)

// DefaultSizeMarksMm part the largest diameter into three bands.
var DefaultSizeMarksMm = []float64{10, 20}

// The other defaults of Options.
const (
	DefaultBoneHu     = 200.0
	DefaultScaleMaxHu = 3071.0
	// DefaultShiftErrorMm is what is left of the motion of a kidney when two
	// scans are laid on each other, when the caller does not give it.
	DefaultShiftErrorMm = 3.0
	DefaultMaxBytes     = 512 << 20
)

// maxMarks is the largest number of size marks.
const maxMarks = 8

// Options are the reference points and the limits. Zero means the default.
type Options struct {
	SizeMarksMm        []float64 `json:"sizeMarksMm"`
	DensityMarkHu      float64   `json:"densityMarkHu"`
	SkinDistanceMarkMm float64   `json:"skinDistanceMarkMm"`
	// PositionMark is the third of the kidney that is pointed out.
	PositionMark string         `json:"positionMark"`
	FatHu        *bodycomp.Band `json:"fatHu"`
	// BoneHu is the value from which a place on a ray counts as bone.
	BoneHu float64 `json:"boneHu"`
	// ScaleMaxHu is the largest value the scan can store.
	ScaleMaxHu float64 `json:"scaleMaxHu"`
	// DensityAccuracyHu is part of the error of a density.
	DensityAccuracyHu float64 `json:"densityAccuracyHu"`
	// Factor is how many times its error a change between dates must exceed.
	Factor float64 `json:"factor"`
	// Models selects published models by their ID, nil all of them and an empty
	// list none.
	Models []string `json:"models"`
	// Table is where they are looked up, nil for the one that comes with the
	// package.
	Table []Model `json:"-"`
	// MaxBytes bounds the memory; Bytes tells what a request may need.
	MaxBytes int64 `json:"-"`
}

// isPositive reports whether a number is above 0. It is false for NaN.
func isPositive(v float64) bool { return v > 0 }

func (o Options) resolve() (Options, error) {
	if len(o.SizeMarksMm) == 0 {
		o.SizeMarksMm = DefaultSizeMarksMm
	}
	o.SizeMarksMm = slices.Clone(o.SizeMarksMm)
	if len(o.SizeMarksMm) > maxMarks || !slices.IsSorted(o.SizeMarksMm) || !isPositive(o.SizeMarksMm[0]) || o.SizeMarksMm[len(o.SizeMarksMm)-1] > 1000 {
		return o, fmt.Errorf("%w: sizeMarksMm must be up to %d rising numbers above 0", trunk.ErrOptions, maxMarks)
	}
	if o.PositionMark == "" {
		o.PositionMark = DefaultPositionMark
	}
	if !slices.Contains([]string{ThirdLower, ThirdMiddle, ThirdUpper}, o.PositionMark) {
		return o, fmt.Errorf("%w: positionMark must be lower, middle or upper", trunk.ErrOptions)
	}
	fat := bodycomp.DefaultFatHu
	if o.FatHu == nil {
		o.FatHu = &fat
	}
	if err := o.FatHu.Check("fatHu"); err != nil {
		return o, err
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.Table == nil {
		o.Table = Models()
	}
	for _, id := range o.Models {
		if !slices.ContainsFunc(o.Table, func(m Model) bool { return m.ID == id }) {
			return o, fmt.Errorf("%w: there is no model %q", trunk.ErrOptions, id)
		}
	}
	return o, bodycomp.Numbers(
		bodycomp.Number{Name: "densityMarkHu", Value: &o.DensityMarkHu, Fallback: DefaultDensityMarkHu, Highest: 4000},
		bodycomp.Number{Name: "skinDistanceMarkMm", Value: &o.SkinDistanceMarkMm, Fallback: DefaultSkinDistanceMarkMm, Highest: 1000},
		bodycomp.Number{Name: "boneHu", Value: &o.BoneHu, Fallback: DefaultBoneHu, Highest: 3000},
		bodycomp.Number{Name: "scaleMaxHu", Value: &o.ScaleMaxHu, Fallback: DefaultScaleMaxHu, Highest: 32767},
		bodycomp.Number{Name: "densityAccuracyHu", Value: &o.DensityAccuracyHu, Fallback: bodycomp.DefaultDensityAccuracyHu, Highest: 100},
		bodycomp.Number{Name: "factor", Value: &o.Factor, Fallback: measured.DefaultFactor, Highest: 10})
}
