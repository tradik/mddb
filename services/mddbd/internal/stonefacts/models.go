package stonefacts

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Model is a published rule that sorts treated stones into groups by
// measurements in CT, with the rate of success seen in every group.
type Model struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Treatment string `json:"treatment"`
	// Outcome is what the study counted as success.
	Outcome  string      `json:"outcome"`
	Criteria []Criterion `json:"criteria"`
	// Scoring is ScoringCount or ScoringCombination.
	Scoring    string     `json:"scoring"`
	Rates      []Rate     `json:"rates"`
	Population Population `json:"population"`
	Citation   Citation   `json:"citation"`
	// CheckedAgainst is the part of the publication the numbers were compared
	// with: "abstract" or "fullText".
	CheckedAgainst string `json:"checkedAgainst"`
}

// The values of Model.Scoring.
const (
	// ScoringCount: the score is the number of criteria that are met.
	ScoringCount = "count"
	// ScoringCombination: every combination of met criteria is a group.
	ScoringCombination = "combination"
)

// Criterion is met by a measure below a number.
type Criterion struct {
	Measure string  `json:"measure"`
	Below   float64 `json:"below"`
}

// The measures of a criterion.
const (
	MeasureDensity         = "meanDensityHu"
	MeasureSkin            = "skinToStoneMm"
	MeasureEllipsoid       = "ellipsoidVolumeMm3"
	MeasureVolume          = "volumeMm3"
	MeasureLargestDiameter = "largestDiameterMm"
	// MeasureLowerThird is 1 for a focus in the lower third of the kidney and 0
	// elsewhere.
	MeasureLowerThird = "lowerThird"
)

var measures = []string{MeasureDensity, MeasureSkin, MeasureEllipsoid, MeasureVolume, MeasureLargestDiameter, MeasureLowerThird}

// Rate is the published rate of a group.
type Rate struct {
	// Score selects the group when Scoring is count, Met when it is combination.
	Score *int     `json:"score,omitempty"`
	Met   []string `json:"met,omitempty"`
	// Percent is the rate as published.
	Percent *float64 `json:"percent"`
	// Successes and Patients are the numbers behind it, 0 when the source does not
	// state them.
	Successes int `json:"successes,omitempty"`
	Patients  int `json:"patients,omitempty"`
	// LowPercent and HighPercent are a published 95 % confidence interval.
	LowPercent  *float64 `json:"lowPercent,omitempty"`
	HighPercent *float64 `json:"highPercent,omitempty"`
}

// Population is the group of patients a model comes from.
type Population struct {
	Patients    int    `json:"patients"`
	Description string `json:"description"`
	// The limits of the largest diameter and the age; nil for those the source does
	// not state.
	MinDiameterMm *float64 `json:"minDiameterMm,omitempty"`
	MaxDiameterMm *float64 `json:"maxDiameterMm,omitempty"`
	MinAgeYears   *float64 `json:"minAgeYears,omitempty"`
	MaxAgeYears   *float64 `json:"maxAgeYears,omitempty"`
	// Solitary: only patients with a single stone.
	Solitary bool `json:"solitary,omitempty"`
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

//go:embed models.json
var shipped []byte

// ErrModel marks a table of models that cannot be used.
var ErrModel = errors.New("stonefacts: invalid table of models")

// Models are those that come with the package.
func Models() []Model {
	table, err := LoadModels(bytes.NewReader(shipped))
	if err != nil {
		panic(err) // a test loads the table
	}
	return table
}

// LoadModels reads a table, such as models.json with models added or taken out.
// It is refused as a whole when a model lacks its citation or a rate.
func LoadModels(r io.Reader) ([]Model, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	table := []Model{}
	if err := decoder.Decode(&table); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrModel, err)
	}
	seen := map[string]bool{}
	for i := range table {
		if err := table[i].check(); err != nil {
			return nil, fmt.Errorf("%w: model %d %q: %w", ErrModel, i+1, table[i].ID, err)
		}
		if seen[table[i].ID] {
			return nil, fmt.Errorf("%w: two models have the id %q", ErrModel, table[i].ID)
		}
		seen[table[i].ID] = true
	}
	return table, nil
}

// rateOf is the rate of the group that meets the criteria whose bits are set.
func (m *Model) rateOf(met int) *Rate {
	var names []string
	for i, c := range m.Criteria {
		if met>>i&1 == 1 {
			names = append(names, c.Measure)
		}
	}
	for i := range m.Rates {
		r := &m.Rates[i]
		if m.Scoring == ScoringCount {
			if r.Score != nil && *r.Score == len(names) {
				return r
			}
			continue
		}
		if len(r.Met) == len(names) && !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(r.Met, n) }) {
			return r
		}
	}
	return nil
}
