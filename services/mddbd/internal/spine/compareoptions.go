package spine

import (
	"fmt"
	"math"
)

// The defaults of CompareOptions, all in one place.
const (
	DefaultBodyHeightChangeMm = 2.0
	DefaultDiscHeightChangeMm = 1.5
	DefaultOffsetChangeMm     = 2.0
	DefaultRimChangeMm        = 2.0
	DefaultCanalChangeMm      = 2.0
	DefaultDensityChangeHu    = 30.0
	DefaultDiscVolumeChangeMl = 0.10
	DefaultAngleChangeDegrees = 5.0
)

// CompareOptions says from which change on a measurement is marked. Zero means
// the default.
type CompareOptions struct {
	BodyHeightChangeMm float64 `json:"bodyHeightChangeMm"`
	DiscHeightChangeMm float64 `json:"discHeightChangeMm"`
	OffsetChangeMm     float64 `json:"offsetChangeMm"`
	RimChangeMm        float64 `json:"rimChangeMm"`
	CanalChangeMm      float64 `json:"canalChangeMm"`
	DensityChangeHu    float64 `json:"densityChangeHu"`
	// DiscVolumeChangeMl is for gas and calcium in a disc space.
	DiscVolumeChangeMl float64 `json:"discVolumeChangeMl"`
	AngleChangeDegrees float64 `json:"angleChangeDegrees"`
}

func (o CompareOptions) resolve() (CompareOptions, error) {
	for _, f := range []struct {
		name     string
		value    *float64
		fallback float64
	}{
		{"bodyHeightChangeMm", &o.BodyHeightChangeMm, DefaultBodyHeightChangeMm},
		{"discHeightChangeMm", &o.DiscHeightChangeMm, DefaultDiscHeightChangeMm},
		{"offsetChangeMm", &o.OffsetChangeMm, DefaultOffsetChangeMm},
		{"rimChangeMm", &o.RimChangeMm, DefaultRimChangeMm},
		{"canalChangeMm", &o.CanalChangeMm, DefaultCanalChangeMm},
		{"densityChangeHu", &o.DensityChangeHu, DefaultDensityChangeHu},
		{"discVolumeChangeMl", &o.DiscVolumeChangeMl, DefaultDiscVolumeChangeMl},
		{"angleChangeDegrees", &o.AngleChangeDegrees, DefaultAngleChangeDegrees},
	} {
		if *f.value == 0 {
			*f.value = f.fallback
		}
		if *f.value <= 0 || math.IsNaN(*f.value) || math.IsInf(*f.value, 0) {
			return o, fmt.Errorf("%w: %s must be above 0", ErrOptions, f.name)
		}
	}
	return o, nil
}
