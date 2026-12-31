package spine

import "mddb/internal/segment"

// axis is the direction to the head along the walls of a body: along the back
// wall seen from the side, and halfway between the side walls seen from the
// front. In a wedged body it is not at right angles to the endplates.
func (b *body) axis() Vec {
	var backs, sides []point
	for h := b.bottom.flat.a + besideFrom; h <= b.top.flat.a-besideFrom; h++ {
		o := b.outlineAt(h)
		backs = append(backs, point{h: -o.wall(back), u: h})
		sides = append(sides, point{h: (o.wall(left) - o.wall(right)) / 2, u: h})
	}
	return b.frame.up.plus(b.frame.front.times(slope(backs))).plus(b.frame.left.times(slope(sides))).unit()
}

// slope is that of the line through points of height h over u.
func slope(points []point) float64 {
	n := float64(len(points))
	var u, h, uu, uh float64
	for _, p := range points {
		u, h, uu, uh = u+p.u, h+p.h, uu+p.u*p.u, uh+p.u*p.h
	}
	if det := n*uu - u*u; det > 0 {
		return (n*uh - u*h) / det
	}
	return 0
}

// Heights in mm from the endplate between which the outline of a body at the end
// of the column is taken once more, to see how its walls run.
const (
	deeperFrom = 9
	deeperTo   = 13
	// deeperMore is how much more of the body has to be in the scan.
	deeperMore = 3
)

// partAxis is the axis of the body beside disc d that the scan shows in part, on
// the upper side (sign 1) or the lower one.
func (f *field) partAxis(d *disc, sign float64) Vec {
	near, plate := d.upper, d.above.flat.a
	if sign < 0 {
		near, plate = d.lower, d.below.flat.a
	}
	low, high := plate+sign*deeperFrom, plate+sign*deeperTo
	deep := f.trace(d.frame, min(low, high), max(low, high), near, 6, 6)
	run := sign * ((deeperFrom+deeperTo)/2.0 - (besideFrom+besideTo)/2.0)
	toFront := (near.wall(back) - deep.wall(back)) / run
	toLeft := ((deep.wall(left) - deep.wall(right)) - (near.wall(left) - near.wall(right))) / 2 / run
	return d.frame.up.plus(d.frame.front.times(toFront)).plus(d.frame.left.times(toLeft)).unit()
}

// shows reports whether the scan shows enough of both bodies beside disc i for
// their walls.
func (l *levels) shows(f *field, dims segment.Dims, i int) bool {
	d := l.discs[i]
	whole := func(plate, sign float64) bool {
		for _, v := range [2]float64{-d.depth / 2, d.depth / 2} {
			p := f.voxel(d.frame.place(0, v, plate+sign*(deeperTo+deeperMore)))
			if p.Slice < 0 || p.Row < 0 || p.Column < 0 || p.Slice > float64(dims.Slices-1) ||
				p.Row > float64(dims.Rows-1) || p.Column > float64(dims.Columns-1) {
				return false
			}
		}
		return true
	}
	return whole(d.above.flat.a, 1) && whole(d.below.flat.a, -1)
}

// offset is how far the body above disc i lies to the front and to the left of
// the one below, at right angles to the walls of both.
func (f *field) offset(l *levels, i int) (sagittal, coronal float64) {
	d := l.discs[i]
	var axis Vec
	if i > 0 && i < len(l.bodies) && l.bodies[i-1] != nil && l.bodies[i] != nil {
		axis = l.bodies[i-1].axis().plus(l.bodies[i].axis())
	} else {
		// A back wall is hollow, which leans the axis of a part. Taken for both
		// bodies the two errors cancel.
		axis = f.partAxis(d, 1).plus(f.partAxis(d, -1))
	}
	across := newFrame(d.frame.origin, axis, d.frame.front)
	middle := (besideFrom + besideTo) / 2
	corner := func(o *outline, h float64) (u, v float64) {
		u, _, _ = across.within(d.frame.place((o.wall(left)-o.wall(right))/2, 0, h))
		_, v, _ = across.within(d.frame.place(0, -o.wall(back), h))
		return u, v
	}
	upperU, upperV := corner(&d.upper, d.above.flat.a+middle)
	lowerU, lowerV := corner(&d.lower, d.below.flat.a-middle)
	return upperV - lowerV, upperU - lowerU
}
