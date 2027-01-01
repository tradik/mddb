package hypotheses

import (
	"cmp"
	"math"
	"slices"
)

// explore adds how the result depends on the inputs.
func (m *model) explore(out *Result, open bool) {
	if !open {
		m.rank(out)
		if len(out.Sensitivity) > 0 {
			out.Functions = append(out.Functions, m.function(m.scenario.index(out.Sensitivity[0].Factor), false))
		}
		return
	}
	for _, i := range m.order {
		if m.inputs[i].open {
			others := slices.ContainsFunc(m.order, func(j int) bool { return j != i && m.inputs[j].open })
			out.Functions = append(out.Functions, m.function(i, others))
		}
	}
}

// rank moves one input at a time to the ends of its range.
func (m *model) rank(out *Result) {
	sum, assumed := 0.0, 0.0
	for _, i := range m.order {
		one, ok := m.influence(i)
		if !ok {
			continue
		}
		sum += one.Share
		if one.Class == ClassAssumed {
			assumed += one.Share
		}
		out.Sensitivity = append(out.Sensitivity, one)
	}
	for i := range out.Sensitivity {
		one := &out.Sensitivity[i]
		if sum > 0 {
			one.Share = rounded(one.Share / sum)
		}
		one.Swing = rounded(one.Swing)
	}
	slices.SortStableFunc(out.Sensitivity, func(a, b Influence) int { return cmp.Compare(b.Swing, a.Swing) })
	if sum > 0 {
		out.AssumedShare = new(rounded(assumed / sum))
	}
}

// influence compares the results at the ends of the range of one input. Share is the
// square of Swing. ok is false for an input without a range or without a result at an
// end.
func (m *model) influence(i int) (one Influence, ok bool) {
	in := &m.inputs[i]
	atPoint := make([]pick, len(m.inputs))
	values := make([]float64, len(m.inputs))
	m.values(atPoint, values)
	s := in.span
	if in.depends != nil {
		s = in.depends(values[in.on])
	}
	if s.low == s.high {
		return one, false
	}
	atPoint[i] = pick{part: true}
	low, okLow := m.at(atPoint)
	atPoint[i].along = 1
	high, okHigh := m.at(atPoint)
	if !okLow || !okHigh {
		// An end that rules out every explanation has no result.
		return one, false
	}
	one = Influence{Factor: in.factor.ID, Name: in.factor.Name, Class: in.class, Low: rounded(s.low), High: rounded(s.high)}
	for h := range low {
		one.AtLow, one.AtHigh = append(one.AtLow, rounded(low[h])), append(one.AtHigh, rounded(high[h]))
		one.Swing = max(one.Swing, math.Abs(high[h]-low[h]))
	}
	one.Share = one.Swing * one.Swing
	return one, true
}

// function runs one input through its range. others: another input has no value
// either, so every point is a range only.
func (m *model) function(i int, others bool) Function {
	const parts = 10
	f := Function{Factor: m.inputs[i].factor.ID, Points: []Point{}}
	s := m.inputs[i].span
	if in := &m.inputs[i]; in.depends != nil {
		s = in.depends(m.inputs[in.on].value)
	}
	for k := range parts + 1 {
		p := pick{true, float64(k) / parts}
		low, high, ok := m.ends(map[int]pick{i: p})
		picks := make([]pick, len(m.inputs))
		picks[i] = p
		value, possible := m.at(picks)
		if !ok {
			continue
		}
		point := Point{At: rounded(s.at(p))}
		for h := range low {
			point.Hypotheses = append(point.Hypotheses, share(value[h], low[h], high[h], others || !possible))
		}
		f.Points = append(f.Points, point)
	}
	return f
}
