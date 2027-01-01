package bowel

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/segment"
)

// cellSets keep the cells of what was found, from which masks are made when they
// are asked for: a mask of every segment at once would need much memory.
type cellSets struct {
	geometry *trunk.Geometry
	grid     cells.Grid
	first    Vec
	gas      []int32
	loose    []int32
	pouches  []int32
	segments [][]int32
}

// GasMask holds the voxels of gas in bowel.
func (b *Bowel) GasMask() *segment.Mask { return b.cells.mask(b.cells.gas) }

// OutsideGasMask holds the voxels of the gas outside bowel.
func (b *Bowel) OutsideGasMask() *segment.Mask { return b.cells.mask(b.cells.loose) }

// OutpouchingMask holds the voxels of the outpouchings.
func (b *Bowel) OutpouchingMask() *segment.Mask { return b.cells.mask(b.cells.pouches) }

// SegmentMask holds the voxels of the lumen of a segment, nil for an unknown one.
func (b *Bowel) SegmentMask(id int) *segment.Mask {
	if id < 1 || id > len(b.cells.segments) {
		return nil
	}
	return b.cells.mask(b.cells.segments[id-1])
}

// mask holds the voxels whose middle lies in the cells.
func (s *cellSets) mask(all []int32) *segment.Mask {
	mask, _ := segment.NewMask(s.geometry.Dims) // the dimensions were checked before
	if len(all) == 0 {
		return mask
	}
	c := &scene{grid: s.grid, first: s.first}
	set := make([]bool, s.grid.Count())
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for _, i := range all {
		set[i] = true
		p := c.place(int(i))
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]-s.grid.Size[axis]/2), max(high[axis], p[axis]+s.grid.Size[axis]/2)
		}
	}
	box := s.geometry.Box(low, high)
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			drawRow(mask, slice, row, box.Columns, func(column int) bool {
				i, ok := c.at(s.geometry.Place(float64(slice), float64(row), float64(column)))
				return ok && set[i]
			})
		}
	}
	return mask
}

// drawRow adds the runs of columns of a row that lie inside to a mask.
func drawRow(mask *segment.Mask, slice, row int, columns segment.Range, inside func(column int) bool) {
	start := -1
	for column := columns.Start; column <= columns.End; column++ {
		in := column < columns.End && inside(column)
		switch {
		case in && start < 0:
			start = column
		case !in && start >= 0:
			mask.Add(slice, segment.Run{Row: row, Start: start, End: column})
			start = -1
		}
	}
}
