package vessels

import (
	"errors"
	"fmt"
)

// The defaults of Options, all in one place. They are starting points for a
// review and not validated limits.
const (
	DefaultMinNarrowingPercent = 50.0
	DefaultMaxWideningRatio    = 1.5
	DefaultMinCalciumShare     = 0.50
	DefaultMinDefectMm3        = 40.0
	DefaultMaxGapMm            = 25.0
	DefaultMinEnhancementHu    = 80.0
	DefaultMaxSliceMm          = 3.0
	DefaultMaxBytes            = 1 << 30
)

// ErrOptions marks options outside their documented range, and masks of another
// series.
var ErrOptions = errors.New("vessels: invalid options")

// Options says from when on a measurement marks a place for review. Zero means
// the default.
type Options struct {
	// MinNarrowingPercent is by how much the diameter is smaller than that of the
	// vessel before and behind.
	MinNarrowingPercent float64 `json:"minNarrowingPercent"`
	// MaxWideningRatio is for the diameter against that of the same vessel before
	// and behind.
	MaxWideningRatio float64 `json:"maxWideningRatio"`
	// MinCalciumShare is the part of the circumference with calcium.
	MinCalciumShare float64 `json:"minCalciumShare"`
	// MinDefectMm3 is the volume of a part without contrast agent that has
	// contrast agent all around it.
	MinDefectMm3 float64 `json:"minDefectMm3"`
	// MaxGapMm is the longest part without contrast agent across which a vessel is
	// looked for on the other side.
	MaxGapMm float64 `json:"maxGapMm"`
	// MinEnhancementHu is how much denser than soft tissue the blood must be for a
	// tree.
	MinEnhancementHu float64 `json:"minEnhancementHu"`
	// MaxSliceMm is the largest distance of slices, and slice thickness, a tree is
	// built from.
	MaxSliceMm float64 `json:"maxSliceMm"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
}

// resolve fills in the defaults and checks the rest.
func (o Options) resolve() (Options, error) {
	for _, f := range []struct {
		name              string
		value             *float64
		fallback, highest float64
	}{
		{"minNarrowingPercent", &o.MinNarrowingPercent, DefaultMinNarrowingPercent, 100},
		{"maxWideningRatio", &o.MaxWideningRatio, DefaultMaxWideningRatio, 10},
		{"minCalciumShare", &o.MinCalciumShare, DefaultMinCalciumShare, 1},
		{"minDefectMm3", &o.MinDefectMm3, DefaultMinDefectMm3, 100000},
		{"maxGapMm", &o.MaxGapMm, DefaultMaxGapMm, 60},
		{"minEnhancementHu", &o.MinEnhancementHu, DefaultMinEnhancementHu, 1000},
		{"maxSliceMm", &o.MaxSliceMm, DefaultMaxSliceMm, 5},
	} {
		if *f.value == 0 {
			*f.value = f.fallback
		}
		if !(*f.value > 0 && *f.value <= f.highest) {
			return o, fmt.Errorf("%w: %s must be above 0 and at most %g", ErrOptions, f.name, f.highest)
		}
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MaxBytes < 0 {
		return o, fmt.Errorf("%w: maximum of %d bytes is negative", ErrOptions, o.MaxBytes)
	}
	return o, nil
}
