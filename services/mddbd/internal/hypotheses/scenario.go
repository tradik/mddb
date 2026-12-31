package hypotheses

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"mddb/internal/stonefacts"
)

// The classes of a factor.
const (
	ClassPublished = "published"
	ClassMeasured  = "measured"
	ClassAssumed   = "assumed"
)

// Scenario is a set of explanations that exclude each other.
type Scenario struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Preconditions must all be met by the evidence.
	Preconditions []Precondition `json:"preconditions"`
	Hypotheses    []Hypothesis   `json:"hypotheses"`
	Factors       []Factor       `json:"factors"`
}

// Precondition is one of the Check constants.
type Precondition struct {
	Check string `json:"check"`
	// Kinds are the treatments CheckTreatment accepts.
	Kinds []string `json:"kinds,omitempty"`
}

// Hypothesis is one explanation. Prior and Likelihood name factors.
type Hypothesis struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Prior      string   `json:"prior"`
	Likelihood []string `json:"likelihood"`
}

// Factor is a probability that enters the calculation.
type Factor struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Class string `json:"class"`
	// Hint says what the clinician has to enter for an assumed factor. It never
	// holds a number to enter.
	Hint string `json:"hint,omitempty"`
	// Measure is one of the Measure constants for a measured factor, and Uses the
	// factors it depends on.
	Measure string   `json:"measure,omitempty"`
	Uses    []string `json:"uses,omitempty"`
	// Studies are the sources of a published factor, the first gives its value.
	Studies []Study `json:"studies,omitempty"`
	// Cumulative: the rates are cumulative over the years since the treatment and
	// are interpolated. Otherwise every study has one rate, which holds from
	// MinYears to MaxYears.
	Cumulative bool    `json:"cumulative,omitempty"`
	MinYears   float64 `json:"minYears,omitempty"`
	MaxYears   float64 `json:"maxYears,omitempty"`
}

// Study is a source of a rate.
type Study struct {
	Citation   stonefacts.Citation `json:"citation"`
	Patients   int                 `json:"patients"`
	Population string              `json:"population"`
	// Outcome is what the study counted, and Derivation how the rates here follow
	// from the numbers it prints; empty when they are printed as they are.
	Outcome    string        `json:"outcome"`
	Derivation string        `json:"derivation,omitempty"`
	Rates      []StudiedRate `json:"rates"`
	// CheckedAgainst is the part of the publication the numbers were compared
	// with: "abstract" or "fullText".
	CheckedAgainst string `json:"checkedAgainst"`
}

// StudiedRate is a published rate.
type StudiedRate struct {
	// Years since the treatment, for a cumulative factor.
	Years   float64  `json:"years,omitempty"`
	Percent *float64 `json:"percent"`
	// LowPercent and HighPercent are a published 95 % interval. Without one a
	// Wilson interval is computed from Percent and the number of patients.
	LowPercent  *float64 `json:"lowPercent,omitempty"`
	HighPercent *float64 `json:"highPercent,omitempty"`
}

//go:embed scenarios.json
var shipped []byte

// ErrScenario marks a scenario that cannot be used.
var ErrScenario = errors.New("hypotheses: invalid scenario")

// Scenarios are those that come with the package.
func Scenarios() []Scenario {
	table, err := LoadScenarios(bytes.NewReader(shipped))
	if err != nil {
		panic(err) // a test loads the table
	}
	return table
}

// LoadScenarios reads a table like scenarios.json. It is refused as a whole when
// one scenario cannot be used.
func LoadScenarios(r io.Reader) ([]Scenario, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	table := []Scenario{}
	if err := decoder.Decode(&table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrScenario, err)
	}
	seen := map[string]bool{}
	for i := range table {
		if err := table[i].check(); err != nil {
			return nil, err
		}
		if seen[table[i].ID] {
			return nil, fmt.Errorf("%w: two have the id %q", ErrScenario, table[i].ID)
		}
		seen[table[i].ID] = true
	}
	return table, nil
}

// index is the place of a factor in the scenario, -1 for none.
func (s *Scenario) index(id string) int {
	for i := range s.Factors {
		if s.Factors[i].ID == id {
			return i
		}
	}
	return -1
}
