package review

import (
	"math"

	"mddb/internal/cells"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// FocusErrors are the uncertainties of the measurements of a dense focus.
type FocusErrors struct {
	SizeMm        [3]*stats.Uncertainty
	MaxDiameterMm *stats.Uncertainty
	VolumeMm3     *stats.Uncertainty
	// CoreHU has an interval that also holds what the scan would show without
	// the blur over the border of the focus and over the thickness of a slice.
	CoreHU *stats.Uncertainty
}

const (
	// edgeStep is how far the border of a focus is moved to see how much its
	// size depends on it, as a part of its contrast.
	edgeStep = 0.1
	// scaleEndHU is where the usual scale of a scan ends.
	scaleEndHU = 3071
)

// focusErrors repeats the measurement of a group of dense voxels with a higher
// and a lower border. top is the value of its dense part.
func (s *Structure) focusErrors(f *DenseFocus, group []int32, top, border float64) FocusErrors {
	grid := s.voxelGrid()
	step := edgeStep * (top - s.Density.Median)
	if noise := s.noise(); noise != nil {
		step = max(step, *noise)
	}
	small, large := s.above(group, min(border+step, top)), s.above(group, border-step)
	volume := func(set []int32) float64 { return float64(len(set)) * grid.CellVolume() }
	half := func(a, b float64) stats.Term {
		return stats.Term{Source: stats.SourceThreshold, PlusMinus: (b - a) / 2}
	}
	voxel := func(mm float64) stats.Term { return stats.Term{Source: stats.SourceVoxel, PlusMinus: mm} }
	shortest, _ := longest(&grid, small)
	most, _ := longest(&grid, large)
	_, along := longest(&grid, f.core)
	e := FocusErrors{
		MaxDiameterMm: stats.Combine(1, voxel(along), half(shortest, most)),
		VolumeMm3:     stats.Combine(1, voxel(float64(surfaceOf(&grid, f.core))/2*grid.CellVolume()), half(volume(small), volume(large))),
	}
	in, out := s.focus(small).Bounds, s.focus(large).Bounds
	for a, r := range [3][2]segment.Range{{in.Columns, out.Columns}, {in.Rows, out.Rows}, {in.Slices, out.Slices}} {
		size := func(r segment.Range) float64 { return float64(r.End-r.Start) * grid.Size[a] }
		e.SizeMm[a] = stats.Combine(1, voxel(grid.Size[a]), half(size(r[0]), size(r[1])))
	}
	ci := f.Measured.Density.MeanCI95
	e.CoreHU = stats.Combine(0, stats.Term{Source: stats.SourceNoise, PlusMinus: (ci.High - ci.Low) / 2}, half(s.mean(large), s.mean(small)))
	e.CoreHU.Interval = &stats.Interval{Low: f.CoreHU - e.CoreHU.PlusMinus, High: f.CoreHU + e.CoreHU.PlusMinus}
	if sharp := s.unblurred(f, group); sharp > e.CoreHU.Interval.High {
		e.CoreHU.Interval.High, e.CoreHU.Bias = sharp, stats.BiasLow
	}
	return e
}

func (s *Structure) above(group []int32, least float64) []int32 {
	var out []int32
	for _, i := range group {
		if float64(s.part.Values[i]) >= least {
			out = append(out, i)
		}
	}
	return out
}

func (s *Structure) mean(set []int32) float64 {
	sum := 0.0
	for _, i := range set {
		sum += float64(s.part.Values[i]) / float64(len(set))
	}
	return sum
}

// unblurred is the highest density that fits what is seen. Blur spreads the
// focus over more voxels and keeps the sum of what they have above the tissue;
// the focus itself may be shorter by up to a voxel along every axis.
func (s *Structure) unblurred(f *DenseFocus, group []int32) float64 {
	grid := s.voxelGrid()
	seen := map[int32]bool{}
	excess := 0.0
	take := func(i int32) {
		if !seen[i] {
			seen[i] = true
			excess += max(0, float64(s.part.Values[i])-s.Density.Median)
		}
	}
	for _, i := range group {
		take(i)
		grid.Neighbours(int(i), func(n int) { take(int32(n)) }) // #nosec G115 -- a voxel of the part
	}
	least := float64(len(f.core))
	for _, r := range []segment.Range{f.Bounds.Slices, f.Bounds.Rows, f.Bounds.Columns} {
		n := float64(r.End - r.Start)
		least *= (n - 1) / n
	}
	if least == 0 {
		return scaleEndHU
	}
	return math.Ceil(min(scaleEndHU, s.Density.Median+excess/least))
}

// surfaceOf counts the voxels of a set with a neighbour outside it.
func surfaceOf(g *cells.Grid, set []int32) int {
	in := make(map[int32]bool, len(set))
	for _, i := range set {
		in[i] = true
	}
	count := 0
	for _, i := range set {
		inside := 0
		g.Neighbours(int(i), func(n int) {
			if in[int32(n)] { // #nosec G115 -- a voxel of the part
				inside++
			}
		})
		if inside < 6 {
			count++
		}
	}
	return count
}
