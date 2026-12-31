package spine

import (
	"errors"
	"fmt"
	"math"
)

// The defaults of Options, all in one place.
const (
	DefaultMinDiscHeightRatio = 0.70
	DefaultMinBodyHeightRatio = 0.80
	DefaultMaxOffsetMm        = 3.0
	DefaultMinGasMl           = 0.05
	DefaultMinCalciumMl       = 0.10
	DefaultMaxRimMm           = 4.0
	DefaultMinRimMl           = 0.10
	DefaultMinDensityRatio    = 0.70
	DefaultMinDensityDropHu   = 30.0
	DefaultMinCanalRatio      = 0.70
	DefaultMaxSliceMm         = 3.0
	DefaultMaxBytes           = 512 << 20
)

// Fixed limits.
const (
	// MinVertebrae is the least number of complete vertebral bodies: with fewer
	// there are no neighbours to compare with.
	MinVertebrae = 3
	// MaxCurves is the largest number of curves in one request.
	MaxCurves = 16
)

// ErrOptions marks options outside their documented range.
var ErrOptions = errors.New("spine: invalid options")

// Options says from when on a measurement marks a level for review. Zero means
// the default. A ratio compares a level with its neighbours.
type Options struct {
	// MinDiscHeightRatio: a disc space is marked when its height is a smaller
	// part of the mean height of the adjacent ones.
	MinDiscHeightRatio float64 `json:"minDiscHeightRatio"`
	// MinBodyHeightRatio is used three times: for the anterior height as a part
	// of the posterior one, for the middle height as a part of the mean of those
	// two, and for the mean height as a part of that of the adjacent bodies.
	MinBodyHeightRatio float64 `json:"minBodyHeightRatio"`
	// MaxOffsetMm is for the offset to the front, back or side of a vertebral
	// body against the one below.
	MaxOffsetMm float64 `json:"maxOffsetMm"`
	// MinGasMl and MinCalciumMl are the volumes in a disc space from which on
	// gas-density and calcium-density voxels are marked.
	MinGasMl     float64 `json:"minGasMl"`
	MinCalciumMl float64 `json:"minCalciumMl"`
	// MaxRimMm and MinRimMl are for bone outside the expected outline at an
	// endplate. Both must be exceeded.
	MaxRimMm float64 `json:"maxRimMm"`
	MinRimMl float64 `json:"minRimMl"`
	// MinDensityRatio and MinDensityDropHu are for the trabecular density
	// against that of the adjacent bodies. Both must be exceeded.
	MinDensityRatio  float64 `json:"minDensityRatio"`
	MinDensityDropHu float64 `json:"minDensityDropHu"`
	// MinCanalRatio is for the depth of the spinal canal against that at the
	// adjacent levels.
	MinCanalRatio float64 `json:"minCanalRatio"`
	// MaxSliceMm is the largest distance of slices, and slice thickness, along
	// the column that is measured.
	MaxSliceMm float64 `json:"maxSliceMm"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
	// Curves asks for the angles between more levels.
	Curves []LevelRange `json:"curves,omitempty"`
}

// LevelRange names the end levels of a curve by their numbers, the upper one
// first.
type LevelRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// resolve fills in the defaults and checks the rest.
func (o Options) resolve() (Options, error) {
	for _, f := range []struct {
		name              string
		value             *float64
		fallback, highest float64
	}{
		{"minDiscHeightRatio", &o.MinDiscHeightRatio, DefaultMinDiscHeightRatio, 1},
		{"minBodyHeightRatio", &o.MinBodyHeightRatio, DefaultMinBodyHeightRatio, 1},
		{"maxOffsetMm", &o.MaxOffsetMm, DefaultMaxOffsetMm, 50},
		{"minGasMl", &o.MinGasMl, DefaultMinGasMl, 100},
		{"minCalciumMl", &o.MinCalciumMl, DefaultMinCalciumMl, 100},
		{"maxRimMm", &o.MaxRimMm, DefaultMaxRimMm, 50},
		{"minRimMl", &o.MinRimMl, DefaultMinRimMl, 100},
		{"minDensityRatio", &o.MinDensityRatio, DefaultMinDensityRatio, 1},
		{"minDensityDropHu", &o.MinDensityDropHu, DefaultMinDensityDropHu, 1000},
		{"minCanalRatio", &o.MinCanalRatio, DefaultMinCanalRatio, 1},
		{"maxSliceMm", &o.MaxSliceMm, DefaultMaxSliceMm, DefaultMaxSliceMm},
	} {
		if *f.value == 0 {
			*f.value = f.fallback
		}
		if !(*f.value > 0 && *f.value <= f.highest) || math.IsNaN(*f.value) {
			return o, fmt.Errorf("%w: %s must be above 0 and at most %g", ErrOptions, f.name, f.highest)
		}
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MaxBytes < 0 {
		return o, fmt.Errorf("%w: maximum of %d bytes is negative", ErrOptions, o.MaxBytes)
	}
	if len(o.Curves) > MaxCurves {
		return o, fmt.Errorf("%w: %d curves, at most %d", ErrOptions, len(o.Curves), MaxCurves)
	}
	for _, c := range o.Curves {
		if c.From < 1 || c.To < c.From {
			return o, fmt.Errorf("%w: a curve from level %d to level %d", ErrOptions, c.From, c.To)
		}
	}
	return o, nil
}
