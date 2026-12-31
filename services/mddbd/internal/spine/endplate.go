package spine

import "math"

// endplate is the surface of a vertebral body towards a disc.
type endplate struct {
	points []Vec
	// flat is the plane through the points in the frame of the disc, spread the
	// median distance of the points from it in mm.
	flat   plane
	spread float64
	// found is the part of the places looked at that show an edge.
	found float64
}

// disc is the space between two vertebral bodies. The origin of its frame is
// the middle, up points to the head.
type disc struct {
	frame frame
	// above is the endplate at the upper end of the disc, below that at the
	// lower end.
	above, below endplate
	// base is the density of the disc, edge that of the surface of an endplate.
	base  float64
	edges [2]float64
	depth float64
	width float64
	// upper and lower are the outlines of the bodies beside the disc, around the
	// axis of its frame.
	upper, lower outline
	// ok: both endplates are clear.
	ok bool
}

const (
	plateGrid   = 2.0 // mm between the places looked at
	plateReach  = 16  // mm from the middle of the disc
	plateStep   = 0.25
	plateMargin = 0.86 // of the outline: the rim itself is round
	minContrast = 60   // HU between a disc and its endplates
	minFound    = 0.5
)

// ellipseGrid lists places inside an ellipse of the given half axes.
func ellipseGrid(a, b, step float64) [][2]float64 {
	var out [][2]float64
	for u := -math.Floor(a/step) * step; u <= a; u += step {
		for v := -math.Floor(b/step) * step; v <= b; v += step {
			if u*u/(a*a)+v*v/(b*b) <= 1 {
				out = append(out, [2]float64{u, v})
			}
		}
	}
	return out
}

// findPlates finds the edges of both endplates of a disc and turns the frame of
// the disc to lie halfway between them.
func (f *field) findPlates(d *disc, bone float64) {
	for range 3 {
		d.ok = false
		places := ellipseGrid(d.width/2*plateMargin, d.depth/2*plateMargin, plateGrid)
		d.above, d.below = endplate{}, endplate{}
		if f.plateValues(d, places); d.base >= bone {
			return // bone goes on through the disc space
		}
		d.above = f.edges(d, places, 1)
		d.below = f.edges(d, places, -1)
		d.ok = d.above.found >= minFound && d.below.found >= minFound
		if !d.ok {
			return
		}
		up, down := d.above.flat, d.below.flat
		d.frame = d.frame.tilted(plane{(up.a + down.a) / 2, (up.b + down.b) / 2, (up.c + down.c) / 2})
	}
	// The planes belong to the frame before the last turn.
	d.flatten()
}

// flatten puts the planes of both endplates into the present frame.
func (d *disc) flatten() {
	d.above.flat, d.above.spread, _ = fitRim(d.above.local(d.frame), d.width/2, d.depth/2)
	d.below.flat, d.below.spread, _ = fitRim(d.below.local(d.frame), d.width/2, d.depth/2)
}

// local gives the points of the surface in another frame.
func (e *endplate) local(f frame) []point {
	out := make([]point, len(e.points))
	for i, p := range e.points {
		out[i].u, out[i].v, out[i].h = f.within(p)
	}
	return out
}

// plateValues takes the density of the disc and of its endplates from the scan,
// so that a surface lies halfway between them whatever the density of the bone.
func (f *field) plateValues(d *disc, places [][2]float64) {
	var bases []float64
	peaks := [2][]float64{}
	for _, at := range places {
		low := math.Inf(1)
		for h := -1.0; h <= 1; h += 2 * plateStep {
			low = min(low, f.at(d.frame.place(at[0], at[1], h)))
		}
		bases = append(bases, max(low, 0))
		for side, sign := range [2]float64{1, -1} {
			high := math.Inf(-1)
			for h := 0.0; h <= plateReach; h += 2 * plateStep {
				high = max(high, f.at(d.frame.place(at[0], at[1], sign*h)))
			}
			peaks[side] = append(peaks[side], high)
		}
	}
	d.base = median(bases)
	for side := range peaks {
		contrast := median(peaks[side]) - d.base
		d.edges[side] = d.base + min(contrast/2*max(1, f.slice/plateThick), plateHighest*contrast)
	}
}

const (
	// plateThick is about the thickness in mm with which an endplate shows in
	// thin slices. A thicker slice shows it with less density, by this part.
	plateThick = 2.0
	// plateHighest keeps the threshold below the values that are there.
	plateHighest = 0.8
)

// edges follows every place from the middle of the disc up (sign 1) or down to
// the surface of the endplate.
func (f *field) edges(d *disc, places [][2]float64, sign float64) endplate {
	var e endplate
	threshold := d.edges[0]
	if sign < 0 {
		threshold = d.edges[1]
	}
	if threshold-d.base < minContrast/2 {
		return e
	}
	var local []point
	for _, at := range places {
		before := f.at(d.frame.place(at[0], at[1], 0))
		if before >= threshold {
			continue // bone or calcium in the disc: its edge is not the endplate
		}
		for h := plateStep; h <= plateReach; h += plateStep {
			v := f.at(d.frame.place(at[0], at[1], sign*h))
			if v >= threshold {
				h -= plateStep * (v - threshold) / (v - before)
				local = append(local, point{at[0], at[1], sign * h})
				break
			}
			before = v
		}
	}
	e.found = float64(len(local)) / float64(len(places))
	var ok bool
	if e.flat, e.spread, ok = fitRim(local, d.width/2, d.depth/2); !ok {
		e.found = 0
	}
	for _, p := range local {
		// Farther from the plane than an endplate is hollow is a gap in it.
		if math.Abs(p.h-e.flat.at(p.u, p.v)) <= maxHollow {
			e.points = append(e.points, d.frame.place(p.u, p.v, p.h))
		}
	}
	return e
}

// maxHollow is in mm.
const maxHollow = 12
