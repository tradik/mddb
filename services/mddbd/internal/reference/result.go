package reference

import "mddb/internal/bodycomp/measured"

// Measurement is a value of this module with its interval of error.
type Measurement struct {
	// Name and Place are constants of names.go.
	Name  string         `json:"name"`
	Place string         `json:"place"`
	Value measured.Value `json:"value"`
}

// Options say how the series was made and which references are used.
type Options struct {
	// Table replaces the entries that come with the package. A caller with many
	// measurements sets it, so that the table is read once.
	Table []Entry `json:"-"`
	// Only keeps the entries and studies with these ids; empty keeps all.
	Only []string `json:"only,omitempty"`
	// ContrastAgent and KVp are nil when the series does not tell.
	ContrastAgent *bool    `json:"contrastAgent,omitempty"`
	KVp           *float64 `json:"kvp,omitempty"`
}

// Assessment is a measurement beside the published references for it.
type Assessment struct {
	Measurement Measurement `json:"measurement"`
	// Results has every entry for the measurement, also those that do not apply.
	Results []Result `json:"results"`
	// Agreement is nil with fewer than two studies that give a percentile.
	Agreement *Agreement `json:"agreement,omitempty"`
	Statement string     `json:"statement"`
	// OutsideWindow and Warning are set by a caller who took a fact about the patient
	// far from the scan.
	OutsideWindow bool   `json:"outsideWindow,omitempty"`
	Warning       string `json:"warning,omitempty"`
}

// Result is a measurement held against one entry.
type Result struct {
	EntryID    string `json:"entryId"`
	Applicable bool   `json:"applicable"`
	// Reasons say why the entry does not apply. MissingFacts are the Fact
	// constants that have to be known first.
	Reasons      []string `json:"reasons"`
	MissingFacts []string `json:"missingFacts"`
	// Notes say what to keep in mind about a result.
	Notes []string `json:"notes"`

	Study                Study  `json:"study"`
	Definition           string `json:"definition"`
	DefinitionMatch      string `json:"definitionMatch"`
	DefinitionDifference string `json:"definitionDifference,omitempty"`

	// Compared is the value in the form of the study, such as divided by the
	// square of the height, in Unit.
	Compared *measured.Value `json:"compared,omitempty"`
	Unit     string          `json:"unit"`
	Group    *UsedGroup      `json:"group,omitempty"`
	// Expected is the mean of the group, the median where the study gives no mean,
	// or what the regression gives for this patient.
	Expected   *Span           `json:"expected,omitempty"`
	ZScore     *Span           `json:"zScore,omitempty"`
	Percentile *PercentileSpan `json:"percentile,omitempty"`
	// Range is the part of the group between its outermost percentiles.
	Range   *Range         `json:"range,omitempty"`
	CutOffs []CutOffResult `json:"cutOffs,omitempty"`

	// final: no missing fact would make the entry apply.
	final bool
}

// UsedGroup is the part of the population the value is held against.
type UsedGroup struct {
	Sex    string   `json:"sex,omitempty"`
	Strata []Limits `json:"strata"`
	N      int      `json:"n,omitempty"`
}

// Span is a number with its range from the error of the measurement and, for an
// expected value, from the age band. High is nil when the measurement is a lower
// bound.
type Span struct {
	Value float64  `json:"value"`
	Low   float64  `json:"low"`
	High  *float64 `json:"high"`
}

// Rank is a percentile. With Edge it lies below or above the outermost one that
// is known, which is Percent.
type Rank struct {
	Percent float64 `json:"percent"`
	Edge    string  `json:"edge,omitempty"`
}

// PercentileSpan is a percentile with its range from the error of the
// measurement.
type PercentileSpan struct {
	Value Rank `json:"value"`
	Low   Rank `json:"low"`
	High  Rank `json:"high"`
}

// The sides of a limit: Rank.Edge, CutOff.Marks, CutOffResult.Side, Range.Side.
const (
	SideAbove  = "above"
	SideBelow  = "below"
	SideWithin = "within"
)

// Range is a part of the group between two percentiles. One of the ends is nil
// when the study gives a single percentile.
type Range struct {
	FromPercent *float64 `json:"fromPercent,omitempty"`
	ToPercent   *float64 `json:"toPercent,omitempty"`
	From        *float64 `json:"from,omitempty"`
	To          *float64 `json:"to,omitempty"`
	Side        string   `json:"side"`
	// BeyondMeasurementError: the whole interval of the measurement lies on Side.
	BeyondMeasurementError bool `json:"beyondMeasurementError"`
}

// CutOffResult is a value beside a published limit.
type CutOffResult struct {
	Value          float64 `json:"value"`
	Marks          string  `json:"marks"`
	DerivedAgainst string  `json:"derivedAgainst"`
	// Side is where the value lies, SideAbove or SideBelow. A value at the limit
	// lies on the side the study marks.
	Side                   string `json:"side"`
	BeyondMeasurementError bool   `json:"beyondMeasurementError"`
}

// Agreement is how far the studies of a measurement are apart.
type Agreement struct {
	Studies int  `json:"studies"`
	Lowest  Rank `json:"lowest"`
	Highest Rank `json:"highest"`
	// Differ: in one study the value lies inside the range of its group and in
	// another outside, or on different sides.
	Differ bool `json:"differ"`
}
