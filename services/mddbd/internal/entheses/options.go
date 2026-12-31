package entheses

import (
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// The defaults of Options. They are limits of the method, not of health.
const (
	DefaultMaxSliceMm    = 3.0
	DefaultMaxInPlaneMm  = 1.5
	DefaultLeastVolume   = 10.0
	DefaultMaxDistanceMm = 20.0
	DefaultMaxBytes      = 1 << 30
)

// Options of Analyse. Zero means the default.
type Options struct {
	// MaxSliceMm and MaxInPlaneMm are the largest slice distance or thickness, and
	// the largest pixel, in which small foci are looked for.
	MaxSliceMm   float64 `json:"maxSliceMm"`
	MaxInPlaneMm float64 `json:"maxInPlaneMm"`
	// DenseHu is the value from which a cell counts as dense. 0 takes it from the
	// soft tissue and the noise of the scan.
	DenseHu float64 `json:"denseHu"`
	// LeastVolumeMm3 is the least volume of a focus.
	LeastVolumeMm3 float64 `json:"leastVolumeMm3"`
	// MaxDistanceMm is how far from an attachment site a focus may lie.
	MaxDistanceMm float64 `json:"maxDistanceMm"`
	// Factor is how many times its error a difference must exceed.
	Factor float64 `json:"factor"`
	// MaxBytes bounds the memory.
	MaxBytes int64 `json:"-"`

	// cellMm is the side of the cells, coarser in tests that need no detail.
	cellMm float64
}

// ErrOptions marks options outside their documented range.
var ErrOptions = trunk.ErrOptions

func (o Options) resolve() (Options, error) {
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.cellMm == 0 {
		o.cellMm = cellMm
	}
	automatic := o.DenseHu == 0
	err := bodycomp.Numbers(
		bodycomp.Number{Name: "maxSliceMm", Value: &o.MaxSliceMm, Fallback: DefaultMaxSliceMm, Highest: DefaultMaxSliceMm},
		bodycomp.Number{Name: "maxInPlaneMm", Value: &o.MaxInPlaneMm, Fallback: DefaultMaxInPlaneMm, Highest: DefaultMaxInPlaneMm},
		bodycomp.Number{Name: "denseHu", Value: &o.DenseHu, Fallback: 1, Highest: 1000},
		bodycomp.Number{Name: "leastVolumeMm3", Value: &o.LeastVolumeMm3, Fallback: DefaultLeastVolume, Highest: 1000},
		bodycomp.Number{Name: "maxDistanceMm", Value: &o.MaxDistanceMm, Fallback: DefaultMaxDistanceMm, Highest: 40},
		bodycomp.Number{Name: "factor", Value: &o.Factor, Fallback: measured.DefaultFactor, Highest: 10},
	)
	if automatic {
		o.DenseHu = 0
	}
	return o, err
}
