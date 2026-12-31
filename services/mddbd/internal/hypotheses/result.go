package hypotheses

// The values of Result.Status.
const (
	StatusCalculated = "calculated"
	// StatusNeedsInput: assumed inputs are missing. Posteriors are ranges, and
	// Functions give them over each missing input.
	StatusNeedsInput = "needsInput"
	// StatusNotApplicable: the scenario does not fit, for Reasons.
	StatusNotApplicable = "notApplicable"
)

// Statement goes with every result.
const Statement = "This is a calculation from the inputs listed here. Inputs marked assumed are those of the clinician. " +
	"It is not a diagnosis, and this software has not validated it."

// Method says how the ranges come about.
const Method = "Posterior = prior × likelihood, divided by the sum over all explanations. The factors of a likelihood count as independent. " +
	"The range of a posterior holds its lowest and highest value while every input lies anywhere in its own range; the priors are scaled to add up to 1."

// Result is the outcome of a scenario. Probabilities are fractions of 1.
type Result struct {
	Scenario string   `json:"scenario"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Reasons  []string `json:"reasons"`
	// YearsSinceTreatment is the time to the last date.
	YearsSinceTreatment float64       `json:"yearsSinceTreatment"`
	Hypotheses          []Posterior   `json:"hypotheses"`
	Factors             []FactorValue `json:"factors"`
	// Missing are the ids of the inputs the clinician still has to give.
	Missing []string `json:"missing"`
	// Sensitivity has the input that moves the result most first. It is empty
	// while an input has no value.
	Sensitivity []Influence `json:"sensitivity"`
	// AssumedShare is the part of the spread that comes from assumed inputs, nil
	// without a sensitivity or a spread.
	AssumedShare *float64 `json:"assumedShare"`
	// Functions give the result over single inputs: over those without a value, or
	// else over the one that moves the result most.
	Functions []Function `json:"functions"`
	Method    string     `json:"method"`
	Statement string     `json:"statement"`
	Notes     []string   `json:"notes"`
}

// Share is a probability with its range. Value is nil while an input has none.
type Share struct {
	Value *float64 `json:"value"`
	Low   float64  `json:"low"`
	High  float64  `json:"high"`
}

// Posterior is one explanation after the evidence.
type Posterior struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Share
	// Prior and Likelihood name the factors, and Product is prior × likelihood
	// before it is divided by the sum, nil while an input has no value.
	Prior      string   `json:"prior"`
	Likelihood []string `json:"likelihood"`
	Product    *float64 `json:"product"`
	// Classes are those of the inputs the result rests on.
	Classes []string `json:"classes"`
}

// FactorValue is an input as it was used.
type FactorValue struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Class string `json:"class"`
	// Used is false for a factor that no scan calls for; it counts as 1.
	Used bool `json:"used"`
	Share
	// Basis says where the value and the range come from.
	Basis   string  `json:"basis"`
	Hint    string  `json:"hint,omitempty"`
	Studies []Study `json:"studies,omitempty"`
}

// Influence is how far one input moves the result while all others stay at
// their values.
type Influence struct {
	Factor string `json:"factor"`
	Name   string `json:"name"`
	Class  string `json:"class"`
	// Low and High are the ends of the input, AtLow and AtHigh the posteriors there
	// in the order of Hypotheses.
	Low    float64   `json:"low"`
	High   float64   `json:"high"`
	AtLow  []float64 `json:"atLow"`
	AtHigh []float64 `json:"atHigh"`
	// Swing is the largest change of a posterior, and Share the part of its square
	// in the sum of the squares of all.
	Swing float64 `json:"swing"`
	Share float64 `json:"share"`
}

// Function is the result over one input.
type Function struct {
	Factor string  `json:"factor"`
	Points []Point `json:"points"`
}

// Point has the posteriors, in the order of Hypotheses, with the input at At.
type Point struct {
	At         float64 `json:"at"`
	Hypotheses []Share `json:"hypotheses"`
}
