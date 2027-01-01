package hypotheses

import (
	"errors"
	"slices"

	"mddb/internal/bodycomp/measured"
)

// ErrImpossible: the inputs give every explanation the probability 0.
var ErrImpossible = errors.New("hypotheses: with these inputs none of the explanations is possible")

const digits = 4

func rounded(v float64) float64 { return measured.Rounded(v, digits) }

// prepare checks the inputs. The model is nil when the scenario does not fit,
// for the reasons.
func prepare(s *Scenario, e *Evidence, set Settings) (m *model, c *course, reasons []string, err error) {
	if err = s.check(); err != nil {
		return nil, nil, nil, err
	}
	if err = s.checkSettings(set); err != nil {
		return nil, nil, nil, err
	}
	if c, err = e.course(); err != nil {
		return nil, nil, nil, err
	}
	if reasons = s.unmet(c); len(reasons) > 0 {
		return nil, c, reasons, nil
	}
	m = newModel(s, c, set)
	return m, c, reasons, m.checkPriors()
}

// Missing lists the inputs the clinician still has to give. It is empty when the
// scenario does not fit or an input cannot be used; Evaluate says why.
func Missing(s Scenario, e Evidence, set Settings) []Factor {
	out := []Factor{}
	m, _, _, err := prepare(&s, &e, set)
	if err != nil || m == nil {
		return out
	}
	for _, in := range m.inputs {
		if in.missing {
			out = append(out, *in.factor)
		}
	}
	return out
}

// Evaluate weighs the explanations of a scenario.
func Evaluate(s Scenario, e Evidence, set Settings) (*Result, error) {
	m, c, reasons, err := prepare(&s, &e, set)
	if err != nil {
		return nil, err
	}
	out := &Result{Scenario: s.ID, Name: s.Name, Status: StatusNotApplicable, Reasons: reasons, YearsSinceTreatment: measured.Rounded(c.years, 2),
		Hypotheses: []Posterior{}, Factors: []FactorValue{}, Missing: []string{}, Sensitivity: []Influence{}, Functions: []Function{},
		Method: Method, Statement: Statement, Notes: []string{}}
	if m == nil {
		return out, nil
	}
	out.Status = StatusCalculated
	low, high, ok := m.ends(nil)
	point, possible := m.at(make([]pick, len(m.inputs)))
	open := slices.ContainsFunc(m.inputs, func(in input) bool { return in.open })
	if !ok || !open && !possible {
		return nil, ErrImpossible
	}
	m.describe(out, open)
	for h := range out.Hypotheses {
		out.Hypotheses[h].Share = share(point[h], low[h], high[h], open)
	}
	if len(out.Missing) > 0 {
		out.Status = StatusNeedsInput
	}
	m.explore(out, open)
	m.notes(out)
	return out, nil
}

func share(value, low, high float64, open bool) Share {
	if open {
		return Share{Low: rounded(low), High: rounded(high)}
	}
	// The input tried in steps can have its value between two of them.
	return Share{Value: new(rounded(value)), Low: rounded(min(low, value)), High: rounded(max(high, value))}
}

// describe lists the inputs and the explanations.
func (m *model) describe(out *Result, open bool) {
	values := make([]float64, len(m.inputs))
	m.values(make([]pick, len(m.inputs)), values)
	for i := range m.inputs {
		in := &m.inputs[i]
		f := in.factor
		s, unknown := m.reach(in)
		v := FactorValue{ID: f.ID, Name: f.Name, Class: in.class, Used: in.used, Share: share(s.value, s.low, s.high, unknown), Basis: in.basis, Hint: f.Hint}
		if in.class == ClassPublished {
			v.Studies = f.Studies
		}
		out.Factors = append(out.Factors, v)
		if in.missing {
			out.Missing = append(out.Missing, f.ID)
		}
	}
	for h, row := range m.rows {
		from := m.scenario.Hypotheses[h]
		p := Posterior{ID: from.ID, Name: from.Name, Prior: from.Prior, Likelihood: from.Likelihood, Classes: m.classes()}
		if !open {
			product := 1.0
			for _, i := range row {
				product *= values[i]
			}
			p.Product = new(measured.Rounded(product, 6))
		}
		out.Hypotheses = append(out.Hypotheses, p)
	}
}

// reach is the value of an input with its whole range. unknown: there is only the
// range.
func (m *model) reach(in *input) (s span, unknown bool) {
	if in.depends == nil {
		return in.span, in.open
	}
	seen := m.inputs[in.on]
	s, unknown = in.depends(seen.value), seen.open
	if unknown {
		s = in.depends(seen.low)
	}
	for k := range steps + 1 {
		a := in.depends(seen.at(pick{true, float64(k) / steps}))
		s.low, s.high = min(s.low, a.low), max(s.high, a.high)
	}
	return s, unknown
}

// classes are those of all used inputs: every posterior depends on the products
// of all explanations.
func (m *model) classes() []string {
	out := []string{}
	for _, class := range []string{ClassPublished, ClassMeasured, ClassAssumed} {
		if slices.ContainsFunc(m.order, func(i int) bool { return m.inputs[i].class == class }) {
			out = append(out, class)
		}
	}
	return out
}

// notes says what the calculation leaves out.
func (m *model) notes(out *Result) {
	c := m.course
	if d := c.displacement; d != nil && d.Uncertainty.Low > 0 {
		out.Notes = append(out.Notes, "The focus lies further from the earlier place than the error of the distance. The calculation only uses that both places are followed as one.")
	}
	if c.treatment.ClearedConfirmedByImaging == ClearedYes {
		out.Notes = append(out.Notes, "A scan after the treatment is entered as free of stones. The calculation uses this only through the priors.")
	}
	if len(c.before) > 1 {
		out.Notes = append(out.Notes, "Scans before the last one ahead of the treatment are not used: the treated stone explains what they show under every explanation.")
	}
}
