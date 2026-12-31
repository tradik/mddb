package bowel

import (
	"fmt"

	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// The defaults of Options, all in one place. They are marks to compare with,
// starting points as commonly used in radiology, and were not validated as
// cut-offs in patients.
const (
	DefaultSmallBowelCalibreMm = 30.0
	DefaultLargeBowelCalibreMm = 60.0
	DefaultCaecumCalibreMm     = 90.0
	DefaultCalibreRatio        = 2.0
	DefaultMinLevels           = 3
	DefaultMinLevelWidthMm     = 25.0
	DefaultMinOutsideGasMl     = 0.1
	DefaultMinOutpouchings     = 3
	DefaultWallThicknessMm     = 5.0
	DefaultFatDensityRiseHu    = 25.0
	DefaultDenseHu             = 150.0
	DefaultMaxSliceMm          = 5.0
	DefaultMaxBytes            = 1 << 30
)

// Options says from when on a measurement marks a place for review. Zero means
// the default.
type Options struct {
	// SmallBowelCalibreMm, LargeBowelCalibreMm and CaecumCalibreMm are the
	// area-equivalent inner diameters from which a segment is marked. A segment of
	// undetermined class is held against LargeBowelCalibreMm.
	SmallBowelCalibreMm float64 `json:"smallBowelCalibreMm"`
	LargeBowelCalibreMm float64 `json:"largeBowelCalibreMm"`
	CaecumCalibreMm     float64 `json:"caecumCalibreMm"`
	// CalibreRatio is the least ratio of the calibres before and behind an abrupt
	// change. The wider side must also reach the calibre of its class.
	CalibreRatio float64 `json:"calibreRatio"`
	// MinLevels is the least number of gas-fluid levels of MinLevelWidthMm or more
	// outside the stomach and the large bowel.
	MinLevels       int     `json:"minLevels"`
	MinLevelWidthMm float64 `json:"minLevelWidthMm"`
	// MinOutsideGasMl is the least volume of a gas pocket outside bowel.
	MinOutsideGasMl float64 `json:"minOutsideGasMl"`
	// MinOutpouchings is the least number on one segment.
	MinOutpouchings int `json:"minOutpouchings"`
	// WallThicknessMm is for the median over at least 20 mm of a distended segment.
	WallThicknessMm float64 `json:"wallThicknessMm"`
	// FatDensityRiseHu is by how much the fat around a segment is denser than the
	// fat of the same person elsewhere in the abdomen.
	FatDensityRiseHu float64 `json:"fatDensityRiseHu"`
	// DenseHu is the value from which content counts as contrast agent.
	DenseHu float64 `json:"denseHu"`
	// MaxSliceMm is the largest distance of slices, and slice thickness, that is
	// measured.
	MaxSliceMm float64 `json:"maxSliceMm"`
	// Factor is how many times its error a change must exceed in Compare.
	Factor float64 `json:"factor"`
	// MaxBytes bounds the memory; Bytes tells what a series may need.
	MaxBytes int64 `json:"-"`
}

// maxCount is more than any count that makes sense as a mark.
const maxCount = 1000

func (o Options) resolve() (Options, error) {
	for _, n := range []struct {
		name     string
		value    *int
		fallback int
	}{{"minLevels", &o.MinLevels, DefaultMinLevels}, {"minOutpouchings", &o.MinOutpouchings, DefaultMinOutpouchings}} {
		if *n.value == 0 {
			*n.value = n.fallback
		}
		if *n.value < 1 || *n.value > maxCount {
			return o, fmt.Errorf("%w: %s must be 1 to %d", trunk.ErrOptions, n.name, maxCount)
		}
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	return o, bodycomp.Numbers(
		bodycomp.Number{Name: "smallBowelCalibreMm", Value: &o.SmallBowelCalibreMm, Fallback: DefaultSmallBowelCalibreMm, Highest: 200},
		bodycomp.Number{Name: "largeBowelCalibreMm", Value: &o.LargeBowelCalibreMm, Fallback: DefaultLargeBowelCalibreMm, Highest: 200},
		bodycomp.Number{Name: "caecumCalibreMm", Value: &o.CaecumCalibreMm, Fallback: DefaultCaecumCalibreMm, Highest: 200},
		bodycomp.Number{Name: "calibreRatio", Value: &o.CalibreRatio, Fallback: DefaultCalibreRatio, Highest: 20},
		bodycomp.Number{Name: "minLevelWidthMm", Value: &o.MinLevelWidthMm, Fallback: DefaultMinLevelWidthMm, Highest: 200},
		bodycomp.Number{Name: "minOutsideGasMl", Value: &o.MinOutsideGasMl, Fallback: DefaultMinOutsideGasMl, Highest: 1000},
		bodycomp.Number{Name: "wallThicknessMm", Value: &o.WallThicknessMm, Fallback: DefaultWallThicknessMm, Highest: 15},
		bodycomp.Number{Name: "fatDensityRiseHu", Value: &o.FatDensityRiseHu, Fallback: DefaultFatDensityRiseHu, Highest: 100},
		bodycomp.Number{Name: "denseHu", Value: &o.DenseHu, Fallback: DefaultDenseHu, Highest: 1000},
		bodycomp.Number{Name: "maxSliceMm", Value: &o.MaxSliceMm, Fallback: DefaultMaxSliceMm, Highest: DefaultMaxSliceMm},
		bodycomp.Number{Name: "factor", Value: &o.Factor, Fallback: measured.DefaultFactor, Highest: 10},
	)
}
