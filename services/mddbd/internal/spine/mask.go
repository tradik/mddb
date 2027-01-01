package spine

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

func boxOf(b segment.Box) Box { return Box{Range(b.Slices), Range(b.Rows), Range(b.Columns)} }

// holds reports whether a place lies in the body: between its endplates and
// inside its outline.
func (b *body) holds(p Vec) bool {
	u, v, h := b.frame.within(p)
	return h >= b.bottom.at(u, v) && h <= b.top.at(u, v) && math.Hypot(u, v) <= b.outlineAt(h).at(u, v)
}

// mask holds the voxels whose middle lies in the body.
func (a *affine) mask(b *body, dims segment.Dims) *segment.Mask {
	reach := newBounds()
	const hollow = maxHollow
	side := max(b.width, b.depth)/2 + waistOuter
	for corner := range 8 {
		sign := func(bit int) float64 { return float64(corner>>bit&1*2 - 1) }
		h := b.top.flat.a + hollow
		if corner&4 == 0 {
			h = b.bottom.flat.a - hollow
		}
		reach.add(a.voxel(b.frame.place(side*sign(0), side*sign(1), h)))
	}
	box := reach.box(dims)
	mask, _ := segment.NewMask(dims) // the dimensions were checked before
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			drawRow(mask, slice, row, box.Columns, func(column int) bool {
				return b.holds(a.place(float64(slice), float64(row), float64(column)))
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
