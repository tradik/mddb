package stonefacts

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
)

// Statement goes with the planning factors and the outcome estimates.
const Statement = "Reference points are marks to compare a measurement with. Rates are those observed in the cited study groups. " +
	"They carry over to an individual only approximately and were not validated by this software. The clinician decides."

// OutcomeEstimate is what a published model says about a focus.
type OutcomeEstimate struct {
	Model     string `json:"model"`
	Name      string `json:"name"`
	Treatment string `json:"treatment"`
	Outcome   string `json:"outcome"`
	// Applicable: the focus and the patient belong to the group the model comes
	// from, as far as that is known. Otherwise Reasons say why not, and there is no
	// estimate.
	Applicable bool     `json:"applicable"`
	Reasons    []string `json:"reasons,omitempty"`
	// Notes are what to know about the match with that group.
	Notes  []string     `json:"notes,omitempty"`
	Inputs []ModelInput `json:"inputs"`
	// Estimate is the group of the measured values. Possible lists all groups the
	// values can belong to within their errors, the measured one included.
	Estimate *Group  `json:"estimate"`
	Possible []Group `json:"possible,omitempty"`
	// LowPercent and HighPercent are the smallest and the largest rate of Possible.
	LowPercent  *float64 `json:"lowPercent"`
	HighPercent *float64 `json:"highPercent"`

	Population     Population `json:"population"`
	Citation       Citation   `json:"citation"`
	CheckedAgainst string     `json:"checkedAgainst"`
}

// ModelInput is a measurement held against a criterion.
type ModelInput struct {
	Measure string          `json:"measure"`
	Value   *measured.Value `json:"value"`
	Below   float64         `json:"below"`
	Met     bool            `json:"met"`
	// WithinError: the limit lies inside the interval of the value, so the
	// criterion can be met or not.
	WithinError bool `json:"withinError"`
}

// Group is a group of patients of the study.
type Group struct {
	// Score is the number of criteria met, Met their measures.
	Score   int      `json:"score"`
	Met     []string `json:"met"`
	Percent float64  `json:"percent"`
	// Successes and Patients are the numbers behind the rate, 0 when the checked
	// source does not state them.
	Successes int `json:"successes,omitempty"`
	Patients  int `json:"patients,omitempty"`
	// The 95 % confidence interval, nil when there is none for IntervalBasis.
	LowPercent    *float64 `json:"lowPercent"`
	HighPercent   *float64 `json:"highPercent"`
	IntervalBasis string   `json:"intervalBasis"`
}

const (
	intervalPublished  = "published"
	intervalCalculated = "calculated from the published numbers of patients (Wilson, 95 %)"
	intervalNone       = "the checked source gives no interval and no number of patients for the group"
)

// inputsOf are the measurements the models use; missing ones are absent.
func (f *Facts) inputsOf() map[string]measured.Value {
	in := map[string]measured.Value{
		MeasureDensity: f.Density.MeanHu, MeasureEllipsoid: f.Size.EllipsoidVolumeMm3,
		MeasureVolume: f.Size.VolumeMm3, MeasureLargestDiameter: f.Size.LargestDiameterMm,
	}
	if f.SkinDistance.MeanMm != nil {
		in[MeasureSkin] = *f.SkinDistance.MeanMm
	}
	if f.Position.Third != "" {
		lower := measured.Value{}
		if f.Position.Third == ThirdLower {
			lower.Value = 1
		}
		lower.Uncertainty = measured.Interval{Low: lower.Value, High: lower.Value, Sources: f.Position.Along.Uncertainty.Sources}
		if len(f.Position.ThirdsPossible) > 1 && slices.Contains(f.Position.ThirdsPossible, ThirdLower) {
			lower.Uncertainty.Low, lower.Uncertainty.High = 0, 1
		}
		in[MeasureLowerThird] = lower
	}
	return in
}

// estimates applies the selected models.
func (f *Facts) estimates(in *Input, o *Options) []OutcomeEstimate {
	out := []OutcomeEstimate{}
	values := f.inputsOf()
	for i := range o.Table {
		m := &o.Table[i]
		if o.Models == nil || slices.Contains(o.Models, m.ID) {
			out = append(out, m.estimate(f, in, values))
		}
	}
	return out
}

func (m *Model) estimate(f *Facts, in *Input, values map[string]measured.Value) OutcomeEstimate {
	e := OutcomeEstimate{
		Model: m.ID, Name: m.Name, Treatment: m.Treatment, Outcome: m.Outcome, Inputs: []ModelInput{},
		Population: m.Population, Citation: m.Citation, CheckedAgainst: m.CheckedAgainst,
	}
	m.Population.match(&e, f, in)
	// Bits of the criteria that are met, and of those that can go either way.
	met, open := 0, 0
	for i, c := range m.Criteria {
		input := ModelInput{Measure: c.Measure, Below: c.Below}
		v, ok := values[c.Measure]
		if !ok {
			e.Reasons = append(e.Reasons, c.Measure+" was not measured")
			e.Inputs = append(e.Inputs, input)
			continue
		}
		input.Value = &v
		input.Met = v.Value < c.Below
		input.WithinError = v.Uncertainty.Low < c.Below != (v.Uncertainty.High < c.Below)
		if input.Met {
			met |= 1 << i
		}
		if input.WithinError {
			open |= 1 << i
		}
		e.Inputs = append(e.Inputs, input)
	}
	if e.Applicable = len(e.Reasons) == 0; !e.Applicable {
		return e
	}
	own := m.group(met)
	e.Estimate = &own
	for group := range 1 << len(m.Criteria) {
		if group&^open != met&^open {
			continue
		}
		g := m.group(group)
		// With a count, several combinations are the same group.
		same := func(o Group) bool { return m.Scoring == ScoringCount && o.Score == g.Score }
		if !slices.ContainsFunc(e.Possible, same) {
			e.Possible = append(e.Possible, g)
		}
	}
	slices.SortStableFunc(e.Possible, func(a, b Group) int { return a.Score - b.Score })
	low, high := own.Percent, own.Percent
	for _, g := range e.Possible {
		low, high = min(low, g.Percent), max(high, g.Percent)
	}
	e.LowPercent, e.HighPercent = &low, &high
	return e
}

// group describes the group that meets the criteria whose bits are set.
func (m *Model) group(met int) Group {
	r := m.rateOf(met)
	g := Group{Met: []string{}, Percent: *r.Percent, Successes: r.Successes, Patients: r.Patients, IntervalBasis: intervalNone}
	for i, c := range m.Criteria {
		if met>>i&1 == 1 {
			g.Score++
			g.Met = append(g.Met, c.Measure)
		}
	}
	switch {
	case r.LowPercent != nil:
		g.LowPercent, g.HighPercent, g.IntervalBasis = r.LowPercent, r.HighPercent, intervalPublished
	case r.Patients > 0:
		low, high := wilson(r.Successes, r.Patients)
		g.LowPercent, g.HighPercent, g.IntervalBasis = &low, &high, intervalCalculated
	}
	return g
}

// wilson is the 95 % confidence interval of a rate in percent.
func wilson(successes, patients int) (low, high float64) {
	const z = 1.959964
	n, p := float64(patients), float64(successes)/float64(patients)
	middle := (p + z*z/(2*n)) / (1 + z*z/n)
	half := z / (1 + z*z/n) * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return measured.Rounded(100*max(0, middle-half), 1), measured.Rounded(100*min(1, middle+half), 1)
}
