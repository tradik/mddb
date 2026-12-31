package vessels

import (
	"mddb/internal/segment"
)

// Calcium sums up the calcium in the walls of vessels other than the aorta.
type Calcium struct {
	// ThresholdHu is from which value on a voxel counts.
	ThresholdHu float64 `json:"thresholdHu"`
	VolumeMm3   Value   `json:"volumeMm3"`
	// Spots are separate deposits, the largest first.
	Spots []Spot `json:"spots"`
	// Omitted is how many more spots there are than are listed.
	Omitted int `json:"omitted"`
}

// Spot is a deposit of calcium.
type Spot struct {
	// Region is the name of the vessel, or without a tree one of the Region
	// constants.
	Region string `json:"region"`
	// ExpectedCourse: a vessel is known to run there. Without it the spot can be
	// something else, and it is not in CalciumMask.
	ExpectedCourse bool    `json:"expectedCourse"`
	Centre         Place   `json:"centre"`
	VolumeMm3      float64 `json:"volumeMm3"`
	MaxHu          float64 `json:"maxHu"`
}

// The kinds of a place to review.
const (
	KindNarrowing    = "narrowing"
	KindWidening     = "widening"
	KindContrastStop = "contrastStop"
	KindDefect       = "fillingDefect"
	KindCalcium      = "heavyCalcium"
)

// Review marks a place for a clinician to look at.
type Review struct {
	Kind    string `json:"kind"`
	System  string `json:"system"`
	Segment int    `json:"segment"`
	Name    string `json:"name"`
	// DistanceMm is that along the segment.
	DistanceMm float64 `json:"distanceMm"`
	// Measurement names what was measured, in Unit.
	Measurement string `json:"measurement"`
	Value       Value  `json:"value"`
	Unit        string `json:"unit"`
	// Comparison is the diameter it was compared with, nil without one.
	Comparison *Value  `json:"comparison"`
	Threshold  float64 `json:"threshold"`
	// BeyondMeasurementError: the threshold is reached also at the lower end of the
	// measurement error.
	BeyondMeasurementError bool     `json:"beyondMeasurementError"`
	Reasons                []string `json:"reasons"`
	Centre                 Place    `json:"centre"`
	Box                    Box      `json:"box"`
	// Confidence is the part of Checks that passed. It is not a probability.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`

	Mask *segment.Mask `json:"-"`
}

// Check is one test of a marked place.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}
