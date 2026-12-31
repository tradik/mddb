package review

import (
	"math"
	"slices"

	"mddb/internal/segment"
	"mddb/internal/stats"
)

// Measured describes the values of a part of a structure and how far they lie
// from the rest.
type Measured struct {
	Density stats.Density
	stats.Deviation
}

// The ring next to a part that it is compared with starts far enough away for
// the blur of the scan.
const (
	ringFromMm = 2
	ringToMm   = 6
)

// noise is that of the scan, nil when it was not measured.
func (s *Structure) noise() *float64 {
	if s.Errors == nil {
		return nil
	}
	return s.Errors.Noise()
}

// measured describes some voxels of the part, at least one. Values from the
// limit on are kept out of the surroundings.
func (s *Structure) measured(voxels []int32, limit float64) Measured {
	var h stats.Histogram
	blocks, side := map[[3]int]*[2]float64{}, s.blockSide()
	full := float64(side[0] * side[1] * side[2])
	for _, i := range voxels {
		h.Add(s.part.Values[i])
		v := s.part.Voxel(int(i))
		at := [3]int{v.Slice / side[0], v.Row / side[1], v.Column / side[2]}
		if blocks[at] == nil {
			blocks[at] = &[2]float64{}
		}
		blocks[at][0]++
		blocks[at][1] += float64(s.part.Values[i])
	}
	m := Measured{Density: h.Density()}
	var means []float64
	for _, b := range blocks {
		if 2*b[0] >= full {
			means = append(means, b[1]/b[0])
		}
	}
	slices.Sort(means) // a map has no order, and sums depend on it
	half, known := stats.MeanError(means)
	if !known {
		half, means = segment.SmallMeanError(m.Density.SD, s.independent(len(voxels))), nil
	}
	m.Density.SetMeanError(half, len(means))
	m.Deviation = stats.Deviate(m.Density.Mean, &s.Density, s.beside(voxels, limit), s.noise())
	return m
}

func (s *Structure) blockSide() (side [3]int) {
	slice, row, column := s.frame.Spacing()
	for a, mm := range [3]float64{slice, row, column} {
		side[a] = max(1, int(math.Round(segment.BlockMm/mm)))
	}
	return side
}

// independent is how many values with a noise of their own some voxels hold.
func (s *Structure) independent(voxels int) float64 {
	grid := s.voxelGrid()
	return float64(voxels) * grid.CellVolume() / segment.IndependentMm3
}

// beside is the mean of the tissue of the structure in a ring about some
// voxels; nil when there is none.
func (s *Structure) beside(voxels []int32, limit float64) *float64 {
	around := s.frame.Around(s.focus(voxels).Bounds, ringToMm)
	grid := s.voxelGrid()
	grid.NX, grid.NY, grid.NZ = around.Columns.End-around.Columns.Start, around.Rows.End-around.Rows.Start, around.Slices.End-around.Slices.Start
	set := make([]bool, grid.Count())
	for _, i := range voxels {
		v := s.part.Voxel(int(i))
		set[grid.Index(v.Column-around.Columns.Start, v.Row-around.Rows.Start, v.Slice-around.Slices.Start)] = true
	}
	var ring []float64
	for i, d := range grid.Distances(set, false) {
		if d < ringFromMm*ringFromMm || d > ringToMm*ringToMm {
			continue
		}
		x, y, z := grid.Place(i)
		at := segment.Voxel{Slice: z + around.Slices.Start, Row: y + around.Rows.Start, Column: x + around.Columns.Start}
		if v, ok := s.tissue(at); ok && v < limit {
			ring = append(ring, v)
		}
	}
	if len(ring) == 0 {
		return nil
	}
	return new(stats.Mean(ring))
}

// tissue is the value of a voxel of the mask; ok is false for any other.
func (s *Structure) tissue(v segment.Voxel) (value float64, ok bool) {
	if !s.loaded(v) || !s.mask.At(v.Slice, v.Row, v.Column) {
		return 0, false
	}
	return float64(s.part.At(v.Slice, v.Row, v.Column)), true
}

// loaded reports whether the value of a voxel is known.
func (s *Structure) loaded(v segment.Voxel) bool {
	in := func(i int, r segment.Range) bool { return i >= r.Start && i < r.End }
	return in(v.Slice, s.part.Box.Slices) && in(v.Row, s.part.Box.Rows) && in(v.Column, s.part.Box.Columns)
}

// MeasureBox describes the voxels of the structure in a box; ok is false when
// there are none.
func (s *Structure) MeasureBox(box segment.Box) (m Measured, ok bool) {
	var voxels []int32
	for slice := max(box.Slices.Start, s.part.Box.Slices.Start); slice < min(box.Slices.End, s.part.Box.Slices.End); slice++ {
		for _, run := range s.mask.Slice(slice) {
			if run.Row < box.Rows.Start || run.Row >= box.Rows.End {
				continue
			}
			for column := max(run.Start, box.Columns.Start); column < min(run.End, box.Columns.End); column++ {
				voxels = append(voxels, int32(s.part.Index(slice, run.Row, column))) // #nosec G115 -- as in voxels
			}
		}
	}
	if len(voxels) == 0 {
		return m, false
	}
	return s.measured(voxels, math.Inf(1)), true
}
