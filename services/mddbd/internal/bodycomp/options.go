package bodycomp

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// Band is a range of values in HU, both ends included.
type Band struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Holds reports whether a value lies in the band.
func (b Band) Holds(hu float64) bool { return hu >= b.Min && hu <= b.Max }

// Check reports whether the band is one of values a CT has.
func (b Band) Check(name string) error {
	if !(b.Min < b.Max && b.Min >= -1024 && b.Max <= 4095) {
		return fmt.Errorf("%w: %s from %g to %g HU", trunk.ErrOptions, name, b.Min, b.Max)
	}
	return nil
}

// The default bands. They are commonly used for adults in CT without contrast
// agent, at about 120 kV.
var (
	DefaultFatHu    = Band{-190, -30}
	DefaultMuscleHu = Band{-29, 150}
)

// The other defaults of Options, all in one place.
const (
	DefaultLevel  = "L3"
	DefaultSlabMm = 10.0
	DefaultBoneHu = 200.0
	// DefaultDensityAccuracyHu is a working assumption for how far the values of
	// two scanners, or of one at two dates, lie apart. The quality checks of a
	// scanner give the number that holds for it.
	DefaultDensityAccuracyHu = 5.0
	DefaultMaxBytes          = 512 << 20
)

// Options says what counts as fat, muscle and bone, and where to measure. Zero
// means the default.
type Options struct {
	FatHu    *Band `json:"fatHu"`
	MuscleHu *Band `json:"muscleHu"`
	// BoneHu is the value from which a cell counts as bone.
	BoneHu float64 `json:"boneHu"`
	// Level is the name of the vertebra at whose middle the areas are measured.
	Level string `json:"level"`
	// SlabMm is how far the slab reaches to each side of the level.
	SlabMm float64 `json:"slabMm"`
	// DensityAccuracyHu is part of the error of a density.
	DensityAccuracyHu float64 `json:"densityAccuracyHu"`
	// Factor is how many times its error a change must exceed in Compare.
	Factor float64 `json:"factor"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
}

func (o Options) resolve() (Options, error) {
	fat, muscle := DefaultFatHu, DefaultMuscleHu
	if o.FatHu == nil {
		o.FatHu = &fat
	}
	if o.MuscleHu == nil {
		o.MuscleHu = &muscle
	}
	if err := o.FatHu.Check("fatHu"); err != nil {
		return o, err
	}
	if err := o.MuscleHu.Check("muscleHu"); err != nil {
		return o, err
	}
	if o.FatHu.Max >= o.MuscleHu.Min {
		return o, fmt.Errorf("%w: the bands of fat and muscle overlap", trunk.ErrOptions)
	}
	if o.Level == "" {
		o.Level = DefaultLevel
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	return o, Numbers(
		Number{"boneHu", &o.BoneHu, DefaultBoneHu, 3000},
		Number{"slabMm", &o.SlabMm, DefaultSlabMm, 100},
		Number{"densityAccuracyHu", &o.DensityAccuracyHu, DefaultDensityAccuracyHu, 100},
		Number{"factor", &o.Factor, measured.DefaultFactor, 10})
}

// Number is an option that is a number above 0.
type Number struct {
	Name              string
	Value             *float64
	Fallback, Highest float64
}

// Numbers fills in the defaults of options that are 0 and checks the rest.
func Numbers(all ...Number) error {
	for _, n := range all {
		if *n.Value == 0 {
			*n.Value = n.Fallback
		}
		if !(*n.Value > 0 && *n.Value <= n.Highest) || math.IsNaN(*n.Value) {
			return fmt.Errorf("%w: %s must be above 0 and at most %g", trunk.ErrOptions, n.Name, n.Highest)
		}
	}
	return nil
}
