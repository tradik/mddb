package appendix

import (
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// The defaults of Options. They are limits of the method, not of health.
const (
	DefaultMaxSliceMm    = 3.0
	DefaultMaxInPlaneMm  = 1.2
	DefaultMaxDiameterMm = 20.0
	DefaultDenseHu       = 200.0
	DefaultMaxBytes      = 1 << 30
)

// Options of Analyse. Zero means the default.
type Options struct {
	// MaxSliceMm and MaxInPlaneMm are the largest slice distance or thickness, and
	// the largest pixel, in which a tube of a few millimetres is looked for.
	MaxSliceMm   float64 `json:"maxSliceMm"`
	MaxInPlaneMm float64 `json:"maxInPlaneMm"`
	// MaxDiameterMm is the widest tube that is followed. A wider one looks like a
	// loop of bowel.
	MaxDiameterMm float64 `json:"maxDiameterMm"`
	// DenseHu is the value from which content counts as dense.
	DenseHu float64 `json:"denseHu"`
	// ReviewDiameterMm is the outer diameter from which the clinician wants the
	// structure listed. There is no default: 0 compares with nothing.
	ReviewDiameterMm float64 `json:"reviewDiameterMm"`
	// Factor is how many times its error a change must exceed in Compare.
	Factor float64 `json:"factor"`
	// MaxBytes bounds the memory.
	MaxBytes int64 `json:"-"`
}

// ErrOptions marks options outside their documented range.
var ErrOptions = trunk.ErrOptions

func (o Options) resolve() (Options, error) {
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	none := o.ReviewDiameterMm == 0
	err := bodycomp.Numbers(
		bodycomp.Number{Name: "maxSliceMm", Value: &o.MaxSliceMm, Fallback: DefaultMaxSliceMm, Highest: DefaultMaxSliceMm},
		bodycomp.Number{Name: "maxInPlaneMm", Value: &o.MaxInPlaneMm, Fallback: DefaultMaxInPlaneMm, Highest: DefaultMaxInPlaneMm},
		bodycomp.Number{Name: "maxDiameterMm", Value: &o.MaxDiameterMm, Fallback: DefaultMaxDiameterMm, Highest: 30},
		bodycomp.Number{Name: "denseHu", Value: &o.DenseHu, Fallback: DefaultDenseHu, Highest: 1000},
		bodycomp.Number{Name: "reviewDiameterMm", Value: &o.ReviewDiameterMm, Fallback: 1, Highest: 30},
		bodycomp.Number{Name: "factor", Value: &o.Factor, Fallback: measured.DefaultFactor, Highest: 10},
	)
	if none {
		o.ReviewDiameterMm = 0
	}
	return o, err
}
