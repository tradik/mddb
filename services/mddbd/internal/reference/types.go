package reference

// Study is a publication and the group of persons it measured.
type Study struct {
	ID       string   `json:"id"`
	Citation Citation `json:"citation"`
	// CheckedAgainst is the part of the publication the numbers were compared
	// with: "abstract" or "fullText".
	CheckedAgainst string     `json:"checkedAgainst"`
	Population     Population `json:"population"`
}

// Citation names the publication.
type Citation struct {
	Authors string `json:"authors"`
	Title   string `json:"title"`
	Journal string `json:"journal"`
	Year    int    `json:"year"`
	Volume  string `json:"volume"`
	Pages   string `json:"pages"`
	DOI     string `json:"doi"`
	PMID    string `json:"pmid,omitempty"`
}

// Population is the group of persons of a study.
type Population struct {
	N       int    `json:"n"`
	Country string `json:"country"`
	// Description says how the persons were chosen and how they were scanned.
	Description string `json:"description"`
	// Covers are the limits outside which the study has no persons. The age is
	// always among them.
	Covers []Limits `json:"covers"`
}

// Limits is a range of a covariate, both ends included. nil is an open end.
type Limits struct {
	Covariate string   `json:"covariate"`
	From      *float64 `json:"from,omitempty"`
	To        *float64 `json:"to,omitempty"`
	// Basis says where limits of a population come from: one of the Basis
	// constants. Limits of a group have none; the study states them.
	Basis string `json:"basis,omitempty"`
}

// The values of Limits.Basis.
const (
	BasisStated = "stated"
	// BasisSpread: the study gives only a mean and a standard deviation, and the
	// limits are two of these to both sides.
	BasisSpread = "meanPlusMinus2Sd"
	// BasisAdults: the study says no more than that they were adults.
	BasisAdults = "adultsOnly"
)

// The covariates. Ages are in whole years.
const (
	CovariateAge    = "ageYears"
	CovariateHeight = "heightCm"
	CovariateWeight = "weightKg"
	CovariateBMI    = "bmi"
	// CovariateBSA is the body surface area in m².
	CovariateBSA = "bodySurfaceM2"
)

// Entry is what a study says about one measurement.
type Entry struct {
	ID    string `json:"id"`
	Study Study  `json:"study"`
	// Measurement and Place are the name of the measurement in this module and
	// what it was taken of: one of the constants in names.go.
	Measurement string `json:"measurement"`
	Place       string `json:"place"`
	Unit        string `json:"unit"`
	// PerHeightSquared: the study divides the measurement by the square of the
	// height in m.
	PerHeightSquared bool `json:"perHeightSquared,omitempty"`
	// Definition is how the study took the measurement, DefinitionMatch how close
	// that is to this module and DefinitionDifference in what it differs.
	Definition           string `json:"definition"`
	DefinitionMatch      string `json:"definitionMatch"`
	DefinitionDifference string `json:"definitionDifference,omitempty"`
	// Contrast is what the values hold for: one of the Contrast constants.
	Contrast string `json:"contrast"`
	// KVp is the tube voltage the values hold for, KVpNote why there is none for
	// a density.
	KVp     *float64 `json:"kvp,omitempty"`
	KVpNote string   `json:"kvpNote,omitempty"`
	Groups  []Group  `json:"groups"`
}

// The values of Entry.DefinitionMatch.
const (
	MatchSame  = "same"
	MatchClose = "close"
	// MatchDifferent: the entry is kept for the record and never used.
	MatchDifferent = "different"
)

// The values of Entry.Contrast.
const (
	ContrastWithout = "without"
	ContrastWith    = "with"
	ContrastAny     = "any"
)

// Group is a part of the population with its numbers, in exactly one form.
type Group struct {
	// Sex is SexFemale, SexMale or empty for both together.
	Sex    string   `json:"sex,omitempty"`
	Strata []Limits `json:"strata,omitempty"`
	// N is the number of persons, 0 when the study does not state it.
	N int `json:"n,omitempty"`

	Distribution *Distribution `json:"distribution,omitempty"`
	Percentiles  []Point       `json:"percentiles,omitempty"`
	Regression   *Regression   `json:"regression,omitempty"`
	CutOffs      []CutOff      `json:"cutOffs,omitempty"`
}

// Distribution is a mean with its spread: SD, or HalfWidth95, which is 1.96
// standard deviations.
type Distribution struct {
	Mean        float64  `json:"mean"`
	SD          *float64 `json:"sd,omitempty"`
	HalfWidth95 *float64 `json:"halfWidth95,omitempty"`
}

// Point is the value that a percentage of the group does not exceed.
type Point struct {
	Percent float64 `json:"percent"`
	Value   float64 `json:"value"`
}

// Linear is a sum of an intercept and of slopes times covariates.
type Linear struct {
	Intercept float64 `json:"intercept"`
	Terms     []Term  `json:"terms,omitempty"`
}

// Term is the share of one covariate.
type Term struct {
	Covariate string  `json:"covariate"`
	Slope     float64 `json:"slope"`
}

// Regression gives the expected value of a person. Without ResidualSD there is no
// z-score; the spread is then what MeanAbsoluteError says.
type Regression struct {
	Linear

	ResidualSD        *float64 `json:"residualSd,omitempty"`
	MeanAbsoluteError *float64 `json:"meanAbsoluteError,omitempty"`
}

// CutOff is a published limit.
type CutOff struct {
	Linear

	// Cap replaces the sum for large persons.
	Cap *Cap `json:"cap,omitempty"`
	// Marks is the side the study singles out: SideAbove or SideBelow.
	Marks string `json:"marks"`
	// DerivedAgainst is what the study compared with to find the limit.
	DerivedAgainst string `json:"derivedAgainst"`
}

// Cap is a constant value above a limit of a covariate.
type Cap struct {
	Covariate string  `json:"covariate"`
	Above     float64 `json:"above"`
	Value     float64 `json:"value"`
}
