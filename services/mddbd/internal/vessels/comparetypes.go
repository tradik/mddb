package vessels

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

// The defaults of CompareOptions, all in one place.
const (
	DefaultCalibreChangeMm        = 1.5
	DefaultNarrowingChangePercent = 20.0
	DefaultCalciumChangeMm3       = 50.0
)

// CompareOptions says from which change on a measurement is marked. Zero means the
// default.
type CompareOptions struct {
	CalibreChangeMm        float64 `json:"calibreChangeMm"`
	NarrowingChangePercent float64 `json:"narrowingChangePercent"`
	CalciumChangeMm3       float64 `json:"calciumChangeMm3"`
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
		{"calibreChangeMm", &o.CalibreChangeMm, DefaultCalibreChangeMm},
		{"narrowingChangePercent", &o.NarrowingChangePercent, DefaultNarrowingChangePercent},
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

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	// Phase is the state of the contrast agent, the same in both series.
	Phase   string         `json:"phase"`
	Vessels []VesselChange `json:"vessels"`
	// Calcium is the change of the volume in the walls of all vessels but the
	// aorta that both series show.
	Calcium Change `json:"calcium"`
	// OnlyBefore and OnlyAfter are the names that one series alone has. A vessel
	// can be missing because of the scan.
	OnlyBefore []string `json:"onlyBefore"`
	OnlyAfter  []string `json:"onlyAfter"`
	// ChangesToReview are the marked changes.
	ChangesToReview []Change       `json:"changesToReview"`
	Warnings        []string       `json:"warnings"`
	Options         CompareOptions `json:"options"`
}

// VesselChange holds the changes of a named vessel.
type VesselChange struct {
	Name           string   `json:"name"`
	SegmentsBefore []int    `json:"segmentsBefore"`
	SegmentsAfter  []int    `json:"segmentsAfter"`
	Changes        []Change `json:"changes"`
	// Positions are the diameters every 10 mm from the origin.
	Positions []Position `json:"positions"`
}

// Position is a place along a vessel in both series.
type Position struct {
	DistanceMm   float64 `json:"distanceMm"`
	CentreBefore Place   `json:"centreBefore"`
	CentreAfter  Place   `json:"centreAfter"`
	Diameter     Change  `json:"diameter"`
}

// The values of Change.Measurement.
const (
	MeasureOrigin    = "originMm"
	MeasureTypical   = "typicalMm"
	MeasureDiameter  = "equivalentMm"
	MeasureNarrowing = "narrowingPercent"
	MeasureCalcium   = "calciumMm3"
)

// Change is one measurement in both series.
type Change struct {
	// Vessel is its name, empty for all together.
	Vessel      string          `json:"vessel"`
	Measurement string          `json:"measurement"`
	Unit        string          `json:"unit"`
	Values      measured.Change `json:"values"`
	// PerYear is nil when the interval is not known.
	PerYear   *measured.Rate `json:"perYear"`
	Threshold float64        `json:"threshold"`
	// Marked: the change reaches the threshold and is beyond the measurement
	// error.
	Marked bool `json:"marked"`
}
