package review

import (
	"math"

	"mddb/internal/stats"
)

// HalfThickness is the thickness of the two halves of a structure that lies across
// the body, such as the pancreas: of the half at the middle of the body and of the
// one at the side. It is the diameter of the largest ball that fits inside.
type HalfThickness struct {
	MiddleMm, SideMm float64
	// Error is that of both.
	Error *stats.Uncertainty
}

// ThicknessOfHalves measures a structure on the left (side 1) or on the right
// (-1) of the body.
func (s *Structure) ThicknessOfHalves(side float64) HalfThickness {
	voxels := s.voxelGrid()
	set := make([]bool, len(s.part.Values))
	low, high := math.Inf(1), math.Inf(-1)
	across := func(i int) float64 {
		v := s.part.Voxel(i)
		return side * s.frame.Place(float64(v.Slice), float64(v.Row), float64(v.Column))[0]
	}
	for i := range set {
		if v := s.part.Voxel(i); s.mask.At(v.Slice, v.Row, v.Column) {
			set[i] = true
			low, high = min(low, across(i)), max(high, across(i))
		}
	}
	voxels.FillHoles(set)
	coarsest := max(voxels.Size[0], voxels.Size[1], voxels.Size[2])
	out := HalfThickness{Error: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: coarsest})}
	for i, d := range voxels.Distances(set, true) {
		if !set[i] {
			continue
		}
		half := &out.MiddleMm
		if across(i) > (low+high)/2 {
			half = &out.SideMm
		}
		// From the centre of a voxel to that of the first one outside, on both
		// sides, is one voxel more than what lies inside.
		*half = max(*half, stats.Rounded(2*math.Sqrt(float64(d))-coarsest, 1))
	}
	return out
}
