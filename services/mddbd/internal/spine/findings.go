package spine

// Alignment is the place of a vertebral body relative to the one below,
// measured at the disc between them. There is none at the end of the scan when too
// little of the outer body shows.
type Alignment struct {
	UpperLevel int    `json:"upperLevel"`
	LowerLevel int    `json:"lowerLevel"`
	Label      string `json:"label"`
	// SagittalMm is above 0 when the upper body lies farther to the front,
	// CoronalMm when it lies farther to the left. The percentages are those of
	// the depth of the lower body.
	SagittalMm      float64 `json:"sagittalMm"`
	SagittalPercent float64 `json:"sagittalPercent"`
	CoronalMm       float64 `json:"coronalMm"`
	CoronalPercent  float64 `json:"coronalPercent"`
}

// Curvature is the angle between the upper endplate of one level and the lower
// endplate of another.
type Curvature struct {
	Kind      string `json:"kind"`
	FromLevel int    `json:"fromLevel"`
	ToLevel   int    `json:"toLevel"`
	From      string `json:"from"`
	To        string `json:"to"`
	// SagittalDegrees is above 0 when the curve opens to the back (lordosis) and
	// below 0 when it opens to the front (kyphosis).
	SagittalDegrees float64 `json:"sagittalDegrees"`
	// CoronalDegrees is above 0 when the upper end leans to the left.
	CoronalDegrees float64 `json:"coronalDegrees"`
}

// The values of Curvature.Kind.
const (
	// CurveVisible spans all levels.
	CurveVisible = "visible"
	// CurveLumbar spans L1 to L5, when the labels are certain.
	CurveLumbar = "lumbar"
	// CurveLargestCoronal has the ends with the largest angle seen from the
	// front.
	CurveLargestCoronal = "largestCoronal"
	// CurveRequested is one of Options.Curves.
	CurveRequested = "requested"
)

// Review marks a measurement of a level for a person to look at.
type Review struct {
	// Kind is "vertebra", "disc" or "alignment", and Level that of the vertebra
	// or the upper one of the two.
	Kind  string `json:"kind"`
	Level int    `json:"level"`
	Label string `json:"label"`
	// Measurement names what was measured, in Unit.
	Measurement string  `json:"measurement"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit"`
	// Comparison is the value it was compared with, nil when there is only the
	// threshold.
	Comparison *float64 `json:"comparison"`
	Threshold  float64  `json:"threshold"`
	Reason     string   `json:"reason"`
	Centre     Place    `json:"centre"`
	Box        Box      `json:"box"`
}
