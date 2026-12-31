package imgcompare

import (
	"mddb/internal/register"
	"mddb/internal/stats"
)

// Status is the part a point takes in the comparison.
type Status string

// The states of a point.
const (
	// StatusComparable: compared, may be flagged, and serves as a reference for
	// the other points.
	StatusComparable Status = "comparable"
	// StatusFlagSuppressed: compared but never flagged, and not used as a
	// reference for other points.
	StatusFlagSuppressed Status = "flagSuppressed"
	// StatusLeftOut: not compared.
	StatusLeftOut Status = "leftOut"
	// StatusTechnicalOnly: projection X-ray; no numbers are compared.
	StatusTechnicalOnly Status = "technicalOnly"
)

// Basis names the rule that decided about a value.
type Basis string

// The rules. BasisNone means that no rule could be applied; the statement says
// why.
const (
	BasisHistory   Basis = "history"
	BasisThreshold Basis = "threshold"
	BasisNone      Basis = "none"
)

// The reasons for dropping a point before any check. The other reasons in
// LeftOut are check codes.
const (
	ReasonInvalidDate  = "invalidDate"
	ReasonDuplicateKey = "duplicateSeriesKey"
)

// Result is the outcome of Compare. It always marshals to JSON.
type Result struct {
	Summary Summary `json:"summary"`
	// Points are in order of date, then series key.
	Points []Point `json:"points"`
}

// Summary is the part to read first.
type Summary struct {
	Statement string `json:"statement"`
	// Points counts the input; Comparable, FlagSuppressed and LeftOut say what
	// became of it.
	Points         int       `json:"points"`
	Comparable     int       `json:"comparable"`
	FlagSuppressed int       `json:"flagSuppressed"`
	LeftOut        []LeftOut `json:"leftOut"`
	// ValuesCompared is false when only dates and technical differences are
	// listed.
	ValuesCompared bool        `json:"valuesCompared"`
	Baseline       *PointRef   `json:"baseline,omitempty"`
	Candidates     []Candidate `json:"candidates"`
	// NotMeasured lists requested measures that no point has a value for.
	NotMeasured []string `json:"notMeasured,omitempty"`
	Rules       Rules    `json:"rules"`
	Caveats     []string `json:"caveats"`
}

// PointRef names a point.
type PointRef struct {
	StudyDate string `json:"studyDate"`
	SeriesKey string `json:"seriesKey"`
}

// LeftOut is a point that was not compared, with the reasons.
type LeftOut struct {
	PointRef

	Reasons []Reason `json:"reasons"`
}

// Reason is a machine-readable code with its sentence.
type Reason struct {
	Code      string `json:"code"`
	Statement string `json:"statement"`
}

// Rules are the numbers the comparison ran with.
type Rules struct {
	MinChangePercent float64 `json:"minChangePercent"`
	MaxZ             float64 `json:"maxZ"`
	MinHistory       int     `json:"minHistory"`
	MADFloorPercent  float64 `json:"madFloorPercent"`
}

// Point is one time point of the timeline.
type Point struct {
	PointRef

	Baseline  bool   `json:"baseline"`
	Status    Status `json:"status"`
	Statement string `json:"statement"`
	// Comparability holds the checks against the baseline that did not pass;
	// ChecksPassed holds the codes of the others.
	Comparability []Check         `json:"comparability"`
	ChecksPassed  []string        `json:"checksPassed"`
	Measures      []MeasureResult `json:"measures"`
	// Registration and Outline are filled in by the caller for masks: how the
	// mask was laid on that of the baseline, and where the outlines differ.
	Registration *register.Report  `json:"registration,omitempty"`
	Outline      *register.Outline `json:"outline,omitempty"`
	// Focus is filled in for the mask of a dense focus of an organ.
	Focus *Focus `json:"focus,omitempty"`
}

// Focus is the size and the place of a focus at a point.
type Focus struct {
	// SizeMm is the extent along the columns, rows and slices.
	SizeMm        []float64 `json:"sizeMm,omitempty"`
	MaxDiameterMm float64   `json:"maxDiameterMm"`
	MaxHu         float64   `json:"maxHu"`
	CoreHu        float64   `json:"coreHu"`
	// CentreMm is in the frame of the baseline, DisplacementMm the distance
	// from the place there, both by the outlines of the organ. They are absent
	// where the outlines do not match.
	CentreMm       *register.Vec `json:"centreMm,omitempty"`
	DisplacementMm *float64      `json:"displacementMm,omitempty"`
	// Uncertainty is that of maxDiameterMm and displacementMm, by name; Beyond
	// says whether the displacement is larger than its own.
	Uncertainty map[string]*stats.Uncertainty `json:"uncertainty,omitempty"`
	Beyond      map[string]bool               `json:"beyondMeasurementError,omitempty"`
}

// MeasureResult is one measure at one point.
type MeasureResult struct {
	// Measure is the ID: kind, colon, interval or scalar name; the kind alone
	// for the volume of a mask.
	Measure  string    `json:"measure"`
	Kind     string    `json:"kind"`
	Interval *Interval `json:"interval,omitempty"`
	// Value is absent when none was stored or the stored one is unusable.
	Value *float64 `json:"value,omitempty"`
	// Uncertainty is that of Value; absent where it is not known, as for counts
	// of voxels in an interval.
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
	// Previous is the change against the latest earlier comparable point that
	// has a value, FromBaseline the change against the baseline.
	Previous        *Change `json:"previous,omitempty"`
	FromBaseline    *Change `json:"fromBaseline,omitempty"`
	ReviewCandidate bool    `json:"reviewCandidate"`
	Basis           Basis   `json:"basis"`
	Rule
	// SuppressedBy lists the check codes that withheld the flag from a value
	// that left its band or threshold.
	SuppressedBy []string `json:"suppressedBy,omitempty"`
	// WithinError: the value left its band or threshold by no more than its
	// measurement error, so it is not flagged.
	WithinError bool   `json:"withinMeasurementError,omitempty"`
	Statement   string `json:"statement"`
}

// Rule carries the numbers of the rule named by the basis.
type Rule struct {
	Band      *Band      `json:"band,omitempty"`
	Threshold *Threshold `json:"threshold,omitempty"`
}

// Change is the difference from a reference point.
type Change struct {
	PointRef

	Value      float64 `json:"value"`
	Difference float64 `json:"difference"`
	// Percent is relative to |Value|; absent when Value is 0.
	Percent *float64 `json:"percent,omitempty"`
	// Uncertainty is that of Difference, Beyond whether Difference is larger;
	// both are absent where an error is not known.
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
	Beyond      *bool              `json:"beyondMeasurementError,omitempty"`
}

// Band is the range expected from the other comparable points.
type Band struct {
	Points int     `json:"points"`
	Median float64 `json:"median"`
	// MAD is the spread used, after the floor.
	MAD          float64 `json:"mad"`
	FloorApplied bool    `json:"floorApplied"`
	Low          float64 `json:"low"`
	High         float64 `json:"high"`
	Z            float64 `json:"z"`
	MaxZ         float64 `json:"maxZ"`
}

// Threshold is the change against the previous point and its limit.
type Threshold struct {
	ChangePercent float64 `json:"changePercent"`
	LimitPercent  float64 `json:"limitPercent"`
}

// Candidate is a value that left its band or threshold.
type Candidate struct {
	PointRef

	Measure string  `json:"measure"`
	Value   float64 `json:"value"`
	Basis   Basis   `json:"basis"`
	Rule
	Statement string `json:"statement"`
}
