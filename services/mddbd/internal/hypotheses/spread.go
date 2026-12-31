package hypotheses

import (
	"math"
	"slices"
)

// pick says where in its range an input is taken: at its value, or at a part of
// the way from the low to the high end.
type pick struct {
	part  bool
	along float64
}

func (s span) at(p pick) float64 {
	if !p.part {
		return s.value
	}
	return s.low + p.along*(s.high-s.low)
}

// values takes every input at its pick.
func (m *model) values(picks []pick, out []float64) {
	for i := range m.inputs {
		out[i] = 1
	}
	for _, i := range m.order {
		in := &m.inputs[i]
		s := in.span
		if in.depends != nil {
			s = in.depends(out[in.on])
		}
		out[i] = s.at(picks[i])
	}
}

// posteriors fills in the result for the values. ok is false when they leave no
// explanation possible.
func (m *model) posteriors(values, out []float64) bool {
	sum := 0.0
	for h, row := range m.rows {
		out[h] = 1
		for _, i := range row {
			out[h] *= values[i]
		}
		sum += out[h]
	}
	if sum == 0 {
		return false
	}
	for h := range out {
		out[h] /= sum
	}
	return true
}

// at is the result with every input at its pick.
func (m *model) at(picks []pick) ([]float64, bool) {
	values, out := make([]float64, len(m.inputs)), make([]float64, len(m.rows))
	m.values(picks, values)
	return out, m.posteriors(values, out)
}

// steps are the places at which the input that several scans depend on is tried:
// the result can turn between the ends of its range.
const steps = 8

// ends finds the lowest and highest results while the inputs lie anywhere in
// their ranges, except those in fixed, which stay at their pick. Values that make
// every explanation impossible are passed over: along the way to them the result
// does not change.
func (m *model) ends(fixed map[int]pick) (low, high []float64, ok bool) {
	n := len(m.rows)
	low, high = make([]float64, n), make([]float64, n)
	for h := range low {
		low[h], high[h] = math.Inf(1), math.Inf(-1)
	}
	holds := m.holds()
	values := make([]float64, len(m.inputs))
	// products[d] are those of the first d inputs, for every explanation.
	products := make([][]float64, len(m.order)+1)
	for d := range products {
		products[d] = slices.Repeat([]float64{1}, n)
	}
	var try func(d int)
	try = func(d int) {
		if d == len(m.order) {
			sum := 0.0
			for _, p := range products[d] {
				sum += p
			}
			for h, p := range products[d] {
				if sum > 0 {
					ok = true
					low[h], high[h] = min(low[h], p/sum), max(high[h], p/sum)
				}
			}
			return
		}
		i := m.order[d]
		s := m.inputs[i].span
		if depends := m.inputs[i].depends; depends != nil {
			s = depends(values[m.inputs[i].on])
		}
		for _, p := range m.picks(i, s, fixed) {
			values[i] = s.at(p)
			for h, before := range products[d] {
				if holds[i][h] {
					before *= values[i]
				}
				products[d+1][h] = before
			}
			try(d + 1)
		}
	}
	try(0)
	return low, high, ok
}

// picks are the places at which an input is tried.
func (m *model) picks(i int, s span, fixed map[int]pick) []pick {
	if p, is := fixed[i]; is {
		return []pick{p}
	}
	if s.low == s.high {
		return []pick{{}}
	}
	parts := 1
	if i == m.stepped {
		parts = steps
	}
	out := make([]pick, parts+1)
	for k := range out {
		out[k] = pick{true, float64(k) / float64(parts)}
	}
	return out
}

// holds tells for every input which explanations it is a factor of.
func (m *model) holds() [][]bool {
	out := make([][]bool, len(m.inputs))
	for i := range out {
		out[i] = make([]bool, len(m.rows))
		for h, row := range m.rows {
			out[i][h] = slices.Contains(row, i)
		}
	}
	return out
}
