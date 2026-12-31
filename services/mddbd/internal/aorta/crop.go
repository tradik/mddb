package aorta

import (
	"math"

	"mddb/internal/segment"
)

// bounds collects places into the smallest box around them.
type bounds struct{ low, high segment.Point }

func newBounds() *bounds {
	inf := math.Inf(1)
	return &bounds{segment.Point{Slice: inf, Row: inf, Column: inf}, segment.Point{Slice: -inf, Row: -inf, Column: -inf}}
}

func (b *bounds) add(p segment.Point) {
	b.low.Slice, b.high.Slice = min(b.low.Slice, p.Slice), max(b.high.Slice, p.Slice)
	b.low.Row, b.high.Row = min(b.low.Row, p.Row), max(b.high.Row, p.Row)
	b.low.Column, b.high.Column = min(b.low.Column, p.Column), max(b.high.Column, p.Column)
}

// around adds the corners of a cube with sides of twice reach mm.
func (b *bounds) around(a *affine, p vec, reach float64) {
	for corner := range 8 {
		sign := func(bit int) float64 { return reach * float64(corner>>bit&1*2-1) }
		b.add(a.voxel(p.plus(vec{sign(0), sign(1), sign(2)})))
	}
}

// box holds the voxels around the places, inside the series.
func (b *bounds) box(dims segment.Dims) segment.Box {
	limit := func(low, high float64, n int) segment.Range {
		start := int(clamped(math.Floor(low), 0, float64(n-1)))
		return segment.Range{Start: start, End: max(start+1, int(clamped(math.Ceil(high)+1, 1, float64(n))))}
	}
	return segment.Box{
		Slices:  limit(b.low.Slice, b.high.Slice, dims.Slices),
		Rows:    limit(b.low.Row, b.high.Row, dims.Rows),
		Columns: limit(b.low.Column, b.high.Column, dims.Columns),
	}
}

func boxOf(b segment.Box) Box {
	return Box{Slices: Range(b.Slices), Rows: Range(b.Rows), Columns: Range(b.Columns)}
}

// cropMm is how much beyond the radius of the vessel is kept in memory.
const cropMm = 30

// reach is the part of the series around a line.
func (a *affine) reach(line []node) *bounds {
	b := newBounds()
	for _, n := range line {
		b.around(a, n.at, 1.8*n.prior+cropMm)
	}
	return b
}
