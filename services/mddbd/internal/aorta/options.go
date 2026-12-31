package aorta

import (
	"errors"
	"fmt"

	"mddb/internal/spine"
)

// The defaults of Options, all in one place. They are starting points for a
// review and not validated limits.
const (
	DefaultMaxAbdominalMm   = 30.0
	DefaultMaxThoracicMm    = 40.0
	DefaultMaxIliacMm       = 18.0
	DefaultMaxWideningRatio = 1.5
	DefaultMinLayerMm       = 4.0
	DefaultMinLayerShare    = 0.15
	DefaultMinChannelMm2    = 20.0
	DefaultMinDenseHu       = 15.0
	DefaultMinDenseShare    = 0.20
	DefaultMinGasMm2        = 2.0
	DefaultMinCalciumShare  = 0.50
	DefaultMinUnclearMm     = 20.0
	DefaultMaxSliceMm       = 5.0
	DefaultMaxBytes         = 512 << 20
)

// ErrOptions marks options outside their documented range.
var ErrOptions = errors.New("aorta: invalid options")

// Options says from when on a measurement marks a place for review. Zero means
// the default.
type Options struct {
	// MaxThoracicMm is for the largest diameter in the zones thoracic and
	// ascendingOrArch, MaxAbdominalMm for that in all others, also in an unknown
	// one, and MaxIliacMm for that of a common iliac artery. A diameter that reaches it is
	// marked.
	MaxAbdominalMm float64 `json:"maxAbdominalMm"`
	MaxThoracicMm  float64 `json:"maxThoracicMm"`
	MaxIliacMm     float64 `json:"maxIliacMm"`
	// MaxWideningRatio is for the diameter against that of the adjacent vessel.
	// It does not depend on the zone.
	MaxWideningRatio float64 `json:"maxWideningRatio"`
	// MinLayerMm and MinLayerShare are the thickness of a layer without contrast
	// agent and the part of the circumference it covers.
	MinLayerMm    float64 `json:"minLayerMm"`
	MinLayerShare float64 `json:"minLayerShare"`
	// MinChannelMm2 is the area of a second channel.
	MinChannelMm2 float64 `json:"minChannelMm2"`
	// MinDenseHu and MinDenseShare are for a wall that is denser than the blood
	// in a scan without contrast agent.
	MinDenseHu    float64 `json:"minDenseHu"`
	MinDenseShare float64 `json:"minDenseShare"`
	MinGasMm2     float64 `json:"minGasMm2"`
	// MinCalciumShare is the part of the circumference with calcium.
	MinCalciumShare float64 `json:"minCalciumShare"`
	// MinUnclearMm is the length without a clear boundary.
	MinUnclearMm float64 `json:"minUnclearMm"`
	// MaxSliceMm is the largest distance of slices, and slice thickness, that is
	// measured.
	MaxSliceMm float64 `json:"maxSliceMm"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
	// Spine is the result of package spine for the same series, nil without. Its
	// named vertebrae make the zones certain.
	Spine *spine.Spine `json:"-"`
}

// resolve fills in the defaults and checks the rest.
func (o Options) resolve() (Options, error) {
	for _, f := range []struct {
		name              string
		value             *float64
		fallback, highest float64
	}{
		{"maxAbdominalMm", &o.MaxAbdominalMm, DefaultMaxAbdominalMm, 200},
		{"maxThoracicMm", &o.MaxThoracicMm, DefaultMaxThoracicMm, 200},
		{"maxIliacMm", &o.MaxIliacMm, DefaultMaxIliacMm, 200},
		{"maxWideningRatio", &o.MaxWideningRatio, DefaultMaxWideningRatio, 10},
		{"minLayerMm", &o.MinLayerMm, DefaultMinLayerMm, 50},
		{"minLayerShare", &o.MinLayerShare, DefaultMinLayerShare, 1},
		{"minChannelMm2", &o.MinChannelMm2, DefaultMinChannelMm2, 10000},
		{"minDenseHu", &o.MinDenseHu, DefaultMinDenseHu, 1000},
		{"minDenseShare", &o.MinDenseShare, DefaultMinDenseShare, 1},
		{"minGasMm2", &o.MinGasMm2, DefaultMinGasMm2, 10000},
		{"minCalciumShare", &o.MinCalciumShare, DefaultMinCalciumShare, 1},
		{"minUnclearMm", &o.MinUnclearMm, DefaultMinUnclearMm, 1000},
		{"maxSliceMm", &o.MaxSliceMm, DefaultMaxSliceMm, DefaultMaxSliceMm},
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
