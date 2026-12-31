package wall

import (
	"fmt"
	"math"

	"mddb/internal/spine"
)

// The defaults of Options, all in one place. They are starting points and were
// not validated as cut-offs in patients.
const (
	DefaultMinOpeningMm = 8.0
	// DefaultMidlineReferenceMm: the guideline of the European Hernia Society of
	// 2021 calls a distance of more than 2 cm a rectus diastasis.
	DefaultMidlineReferenceMm  = 20.0
	DefaultMinProtrusionMl     = 1.0
	DefaultMinProtrusionMm     = 8.0
	DefaultMinGrooveCalibreMm  = 25.0
	DefaultMinGrooveExcessMl   = 10.0
	DefaultMinHiatusGasMm      = 18.0
	DefaultMinHiatusFatCm2     = 8.0
	DefaultMinHiatusExtentMm   = 20.0
	DefaultMaxSliceMm          = 5.0
	DefaultMaxBytes            = 768 << 20
	highestMm, highestMl       = 200.0, 5000.0
	highestSliceMm, highestCm2 = 10.0, 200.0
)

// Options says from when on a place is suggested for review. Zero means the
// default.
type Options struct {
	// MinOpeningMm is the least width and the least length of an opening in the
	// layer of muscle and fascia.
	MinOpeningMm float64 `json:"minOpeningMm"`
	// MinProtrusionMl and MinProtrusionMm are the least volume and height of what
	// lies beyond the layer. Both must be reached.
	MinProtrusionMl float64 `json:"minProtrusionMl"`
	MinProtrusionMm float64 `json:"minProtrusionMm"`
	// MinGrooveCalibreMm is the least diameter of a structure in front of the
	// pubic bone. The normal cord is thinner.
	MinGrooveCalibreMm float64 `json:"minGrooveCalibreMm"`
	// MinGrooveExcessMl is by how much one side must hold more than the other.
	MinGrooveExcessMl float64 `json:"minGrooveExcessMl"`
	// MinHiatusGasMm is the least diameter of gas, and MinHiatusFatCm2 the least
	// area of fat, behind the heart. One of them must be present over
	// MinHiatusExtentMm from the feet to the head.
	MinHiatusGasMm    float64 `json:"minHiatusGasMm"`
	MinHiatusFatCm2   float64 `json:"minHiatusFatCm2"`
	MinHiatusExtentMm float64 `json:"minHiatusExtentMm"`
	// MidlineReferenceMm is the distance of the rectus muscles above which
	// Midline.AboveReference lists the heights. A part is suggested for review when
	// its largest distance is above it by more than the measurement error.
	MidlineReferenceMm float64 `json:"midlineReferenceMm"`
	// MaxSliceMm is the largest distance of slices, and slice thickness, along
	// the patient that is measured.
	MaxSliceMm float64 `json:"maxSliceMm"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
	// Spine names the heights and gives the front of the vertebral column. It is
	// the result of the same series, nil when there is none.
	Spine *spine.Spine `json:"-"`
	// PatientPosition is the DICOM attribute of that name, such as "HFS" or "FFP".
	// Without it the pictures tell how the patient lay.
	PatientPosition string `json:"-"`
}

func (o Options) resolve() (Options, error) {
	for _, f := range []struct {
		name              string
		value             *float64
		fallback, highest float64
	}{
		{"minOpeningMm", &o.MinOpeningMm, DefaultMinOpeningMm, highestMm},
		{"minProtrusionMl", &o.MinProtrusionMl, DefaultMinProtrusionMl, highestMl},
		{"minProtrusionMm", &o.MinProtrusionMm, DefaultMinProtrusionMm, highestMm},
		{"minGrooveCalibreMm", &o.MinGrooveCalibreMm, DefaultMinGrooveCalibreMm, highestMm},
		{"minGrooveExcessMl", &o.MinGrooveExcessMl, DefaultMinGrooveExcessMl, highestMl},
		{"minHiatusGasMm", &o.MinHiatusGasMm, DefaultMinHiatusGasMm, highestMm},
		{"minHiatusFatCm2", &o.MinHiatusFatCm2, DefaultMinHiatusFatCm2, highestCm2},
		{"minHiatusExtentMm", &o.MinHiatusExtentMm, DefaultMinHiatusExtentMm, highestMm},
		{"midlineReferenceMm", &o.MidlineReferenceMm, DefaultMidlineReferenceMm, highestMm},
		{"maxSliceMm", &o.MaxSliceMm, DefaultMaxSliceMm, highestSliceMm},
	} {
		if *f.value == 0 {
			*f.value = f.fallback
		}
		if !(*f.value > 0 && *f.value <= f.highest) || math.IsNaN(*f.value) {
			return o, fmt.Errorf("wall: %w: %s must be above 0 and at most %g", ErrOptions, f.name, f.highest)
		}
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MaxBytes < 0 {
		return o, fmt.Errorf("wall: %w: the memory limit must not be negative", ErrOptions)
	}
	return o, nil
}
