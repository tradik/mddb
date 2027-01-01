package aorta

import (
	"fmt"
	"math"
)

// The defaults of CompareOptions, all in one place.
const (
	DefaultDiameterChangeMm = 3.0
	DefaultCalciumChangeMm3 = 100.0
)

// CompareOptions says from which change on a measurement is marked. Zero means
// the default.
type CompareOptions struct {
	DiameterChangeMm float64 `json:"diameterChangeMm"`
	CalciumChangeMm3 float64 `json:"calciumChangeMm3"`
	// IntervalDays is the time between the two series, 0 when it is not known.
	// Changes are given per year only with it.
	IntervalDays float64 `json:"intervalDays"`
}

func (o CompareOptions) resolve() (CompareOptions, error) {
	for _, f := range []struct {
		name     string
		value    *float64
		fallback float64
	}{
		{"diameterChangeMm", &o.DiameterChangeMm, DefaultDiameterChangeMm},
		{"calciumChangeMm3", &o.CalciumChangeMm3, DefaultCalciumChangeMm3},
	} {
		if *f.value == 0 {
			*f.value = f.fallback
		}
		above := *f.value > 0 && !math.IsInf(*f.value, 0) // NaN is not above 0
		if !above {
			return o, fmt.Errorf("%w: %s must be above 0", ErrOptions, f.name)
		}
	}
	known := o.IntervalDays >= 0 && !math.IsInf(o.IntervalDays, 0) // nor is NaN an interval
	if !known {
		return o, fmt.Errorf("%w: intervalDays must not be negative", ErrOptions)
	}
	return o, nil
}
