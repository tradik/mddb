package spine

import "math"

// expected is what a value should be by its neighbours in the column: the mean
// of the two beside it. At an end there is one, and the smaller of its value and
// of the line through the next two counts, since heights change steadily along
// the column. NaN marks places without a value.
func expected(values []float64, i int) float64 {
	at := func(j int) float64 {
		if j < 0 || j >= len(values) {
			return math.NaN()
		}
		return values[j]
	}
	up, down := at(i-1), at(i+1)
	switch {
	case !math.IsNaN(up) && !math.IsNaN(down):
		return (up + down) / 2
	case !math.IsNaN(up):
		return beyond(up, at(i-2))
	case !math.IsNaN(down):
		return beyond(down, at(i+2))
	}
	return math.NaN()
}

func beyond(near, far float64) float64 {
	if math.IsNaN(far) {
		return near
	}
	return min(near, 2*near-far)
}

// byLevel spreads values over all levels, NaN where there is none.
func byLevel(s *Spine, value func(*Vertebra) float64) []float64 {
	out := make([]float64, s.Vertebrae[len(s.Vertebrae)-1].Level)
	for i := range out {
		out[i] = math.NaN()
	}
	for i := range s.Vertebrae {
		if v := &s.Vertebrae[i]; !v.Metal {
			out[v.Level-1] = value(v)
		}
	}
	return out
}

func discHeights(s *Spine) []float64 {
	out := make([]float64, s.Discs[len(s.Discs)-1].LowerLevel)
	for i := range out {
		out[i] = math.NaN()
	}
	for _, d := range s.Discs {
		out[d.UpperLevel] = d.Heights.mean()
	}
	return out
}

func orNaN(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

// compareNeighbours fills in the ratios to the adjacent levels, 0 where there is
// nothing to compare with.
func compareNeighbours(s *Spine) {
	ratio := func(values []float64, i int) float64 {
		if e := expected(values, i); e > 0 && !math.IsNaN(values[i]) {
			return rounded(values[i]/e, 2)
		}
		return 0
	}
	bodies, discs := byLevel(s, func(v *Vertebra) float64 { return v.Heights.mean() }), discHeights(s)
	for i := range s.Vertebrae {
		s.Vertebrae[i].HeightRatio = ratio(bodies, s.Vertebrae[i].Level-1)
	}
	for i := range s.Discs {
		s.Discs[i].HeightRatio = ratio(discs, s.Discs[i].UpperLevel)
	}
}
