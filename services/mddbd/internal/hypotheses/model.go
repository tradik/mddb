package hypotheses

import "slices"

// input is a factor made ready for the calculation.
type input struct {
	span

	factor *Factor
	class  string
	basis  string
	// used is false for a factor that no scan calls for.
	used bool
	// open: there is a range but no value. missing: nothing was entered.
	open, missing bool
	// depends calculates a measured factor from the one it uses, nil for others.
	depends func(seen float64) span
	on      int
}

// model is a scenario with its inputs.
type model struct {
	scenario *Scenario
	course   *course
	inputs   []input
	// rows are the inputs of each hypothesis, its prior first.
	rows [][]int
	// order holds the used inputs: first the one others depend on, then those that
	// depend on it, so that they are worked out once for each of its values.
	order []int
	// stepped is the input that the scans between depend on, -1 for none.
	stepped int
}

func newModel(s *Scenario, c *course, set Settings) *model {
	m := &model{scenario: s, course: c, stepped: -1}
	for i := range s.Factors {
		f := &s.Factors[i]
		in := input{factor: f, class: f.Class, used: true}
		switch f.Class {
		case ClassMeasured:
			m.measure(&in)
		case ClassPublished:
			if p, ok := f.published(c.years); ok {
				in.span, in.basis = p, f.source(c.years)
				break
			}
			in.class = ClassAssumed
			fallthrough
		default:
			in.span, in.open, in.missing = span{high: 1}, true, true
			in.basis = "not entered"
			if f.Class == ClassPublished {
				in.basis = f.covers() + "; not entered"
			}
		}
		if e, ok := set.Factors[f.ID]; ok {
			in.enter(e)
		}
		m.inputs = append(m.inputs, in)
	}
	for _, h := range s.Hypotheses {
		row := []int{s.index(h.Prior)}
		for _, id := range h.Likelihood {
			row = append(row, s.index(id))
		}
		m.rows = append(m.rows, row)
	}
	m.sort()
	return m
}

func (in *input) enter(e Estimate) {
	in.class, in.missing, in.open = ClassAssumed, false, e.Value == nil
	in.basis = "entered by the clinician"
	in.span = span{}
	if e.Value != nil {
		in.span = span{*e.Value, *e.Value, *e.Value}
	}
	if e.Low != nil {
		in.low, in.high = *e.Low, *e.High
	}
}

func (m *model) measure(in *input) {
	f, c := in.factor, m.course
	if f.Measure == MeasurePosition {
		in.span = c.position()
		in.basis = "error of the distance between the two places, read as normal along each axis"
		return
	}
	in.on = m.scenario.index(f.Uses[0])
	in.used = len(c.between) > 0
	in.span = span{1, 1, 1}
	in.basis = "not used: no scan between the treatment and the last date can be assessed"
	if !in.used {
		return
	}
	in.basis = "states of the place in the scans between, with their rates of false marks"
	m.stepped = in.on
	in.depends = func(seen float64) span {
		p := c.betweenPresent(seen)
		return span{p, p, p}
	}
	if f.Measure == MeasureBetweenNew {
		rate := &m.scenario.Factors[m.scenario.index(f.Uses[1])]
		in.depends = func(seen float64) span { return c.betweenNew(seen, rate) }
	}
}

// sort leaves out what is only needed by factors that are not used.
func (m *model) sort() {
	needed := slices.Concat(m.rows...)
	if m.stepped >= 0 {
		needed = append(needed, m.stepped)
		m.order = append(m.order, m.stepped)
	}
	var last []int
	for i := range m.inputs {
		in := &m.inputs[i]
		in.used = in.used && slices.Contains(needed, i)
		switch {
		case !in.used:
			in.open, in.missing = false, false
		case in.depends != nil:
			m.order = append(m.order, i)
		case i != m.stepped:
			last = append(last, i)
		}
	}
	m.order = append(m.order, last...)
}
