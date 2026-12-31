package wall

import "mddb/internal/segment"

// The values of PlaceToReview.Kind.
const (
	KindWallOpening = "possibleWallDefect"
	KindGroin       = "possibleGroinProtrusion"
	KindHiatus      = "possibleHiatusProtrusion"
	// KindSeparation is a part of the midline over which the rectus muscles are
	// farther apart than the reference by more than the measurement error.
	KindSeparation = "midlineSeparation"
)

// The values of PlaceToReview.Location.
const (
	LocationMidline        = "midline"
	LocationAboveUmbilicus = "midlineAboveUmbilicus"
	LocationUmbilicus      = "midlineAtUmbilicus"
	LocationBelowUmbilicus = "midlineBelowUmbilicus"
	LocationLateral        = "lateral"
	LocationGroin          = "groin"
	LocationHiatus         = "oesophagealHiatus"
)

// The values of Side.
const (
	SideLeft  = "left"
	SideRight = "right"
)

// Contents are the parts of a protrusion by density. Together they are 1.
// Densities overlap: soft tissue may be bowel wall, bowel contents or omentum
// with vessels.
type Contents struct {
	Fat        float64 `json:"fat"`
	SoftTissue float64 `json:"softTissue"`
	Fluid      float64 `json:"fluid"`
	Gas        float64 `json:"gas"`
}

// Check is one condition the confidence is made of.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}

// PlaceToReview is a suggestion for a clinician to look at.
type PlaceToReview struct {
	Kind     string `json:"kind"`
	Location string `json:"location"`
	// Side is that of the patient, empty in the midline.
	Side string `json:"side,omitempty"`
	// Level is the vertebra at this height, empty when it is not known.
	Level string `json:"level,omitempty"`
	// Clock is the place on the ring seen from the feet: 12 is the front, 3 the
	// left side of the patient. 0 for places that are not on the ring.
	Clock  float64 `json:"clock,omitempty"`
	Centre Place   `json:"centre"`
	Box    Box     `json:"box"`
	// Measurements are listed by name; see the constants named Measure.
	Measurements map[string]Value `json:"measurements"`
	Contents     *Contents        `json:"contents,omitempty"`
	// Segment is the part of the midline of a KindSeparation, nil for the others.
	Segment *MidlineSegment `json:"midlineSegment,omitempty"`
	// Reasons says in words why the place is listed.
	Reasons []string `json:"reasons"`
	// Confidence, 0 to 1, is the share of the checks that were passed. It says
	// how clearly the pictures show the place and is no probability.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`
	// Mask holds the voxels of the protrusion, nil without one.
	Mask *segment.Mask `json:"-"`
}

// The keys of PlaceToReview.Measurements.
const (
	MeasureOpeningWidth   = "openingWidthMm"
	MeasureOpeningLength  = "openingLengthMm"
	MeasureOpeningArea    = "openingAreaCm2"
	MeasureVolume         = "protrusionMl"
	MeasureHeight         = "protrusionHeightMm"
	MeasureSacWidth       = "sacWidthMm"
	MeasureSacLength      = "sacLengthMm"
	MeasureNeckToSac      = "neckToSacRatio"
	MeasureCalibre        = "calibreMm"
	MeasureExcess         = "excessOverOtherSideMl"
	MeasureAboveDiaphragm = "aboveDiaphragmMm"
	MeasureHiatusWidth    = "hiatusWidthMm"
	// MeasureSeparation is the largest distance between the rectus muscles in a part
	// of the midline, and MeasureSeparationLength the height of that part.
	MeasureSeparation       = "separationWidthMm"
	MeasureSeparationLength = "separationLengthMm"
)

// UnclearPlace is one where the layer cannot be followed and nothing with a
// border of its own lies beyond it. It is no suggestion.
type UnclearPlace struct {
	Centre   Place   `json:"centre"`
	Level    string  `json:"level,omitempty"`
	Clock    float64 `json:"clock"`
	WidthMm  float64 `json:"widthMm"`
	LengthMm float64 `json:"lengthMm"`
	Reason   string  `json:"reason"`
}
