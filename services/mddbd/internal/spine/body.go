package spine

import "math"

// body is a vertebral body. The origin of its frame is the middle, up points to
// the head at right angles to the mean of its endplates.
type body struct {
	frame frame
	// upper is the endplate towards the head and lower that towards the feet.
	upper, lower *endplate
	// top and bottom are the endplates over the frame.
	top, bottom *surface
	// waist is the outline halfway between the endplates.
	waist outline
	// outlines are those from the lower to the upper endplate, outlineMm apart,
	// from height base on.
	outlines []outline
	base     float64
	// depth is that of the waist from front to back, width from side to side.
	depth, width float64
}

const outlineMm = 1

// newBody places the frame of the body between two discs and measures its
// outline.
func (f *field) newBody(above, below *disc) *body {
	b := &body{upper: &above.below, lower: &below.above}
	forward := above.frame.front.plus(below.frame.front)
	middle := above.frame.place(0, 0, above.below.flat.a).plus(below.frame.place(0, 0, below.above.flat.a)).times(0.5)
	normal := func(d *disc, p plane) Vec { return d.frame.tilted(p).up }
	b.frame = newFrame(middle, normal(above, above.below.flat).plus(normal(below, below.above.flat)), forward)
	b.waist = ellipse((above.width+below.width)/4, (above.depth+below.depth)/4)
	reach := [2]float64{7, 9}
	for range 3 {
		b.waist = f.trace(b.frame, -4, 4, b.waist, reach[0], reach[1])
		b.recentre()
		reach = [2]float64{4, 4}
	}
	b.depth, b.width = b.waist[front]+b.waist[back], b.waist[left]+b.waist[right]
	b.top, b.bottom = newSurface(b.upper.local(b.frame), b.width/2, b.depth/2), newSurface(b.lower.local(b.frame), b.width/2, b.depth/2)
	b.base = b.bottom.flat.a
	for h := b.base; h <= b.top.flat.a; h += outlineMm {
		o := f.trace(b.frame, h-0.75, h+0.75, b.waist, waistInner, waistOuter)
		// Pedicles and rib heads join the body at the back, and the arch follows
		// behind the canal. None of them belongs to the body.
		for ray := range o {
			if ray <= pedicleRays || ray >= rays-pedicleRays {
				o[ray] = min(o[ray], b.waist[ray]+waistInner)
			}
		}
		b.outlines = append(b.outlines, o)
	}
	return b
}

// How far in mm the outline near the endplates may lie inside and outside the
// waist.
const (
	waistInner = 4
	waistOuter = 10
	// pedicleRays is how far to both sides of the back pedicles leave the body.
	pedicleRays = 9
)

// recentre moves the frame to the middle of the waist and turns the outline
// into one around the new origin.
func (b *body) recentre() {
	u, v := (b.waist[left]-b.waist[right])/2, (b.waist[front]-b.waist[back])/2
	b.frame.origin = b.frame.place(u, v, 0)
	old := b.waist
	for ray := range b.waist {
		du, dv := direction(ray)
		// The new ray meets the old outline where both distances agree.
		r := old[ray]
		for range 8 {
			x, y := u+r*du, v+r*dv
			r += old.at(x, y) - math.Hypot(x, y)
		}
		b.waist[ray] = max(r, 1)
	}
}

// outlineAt is the outline closest to a height.
func (b *body) outlineAt(h float64) *outline {
	i := int(math.Round((h - b.base) / outlineMm))
	return &b.outlines[max(0, min(len(b.outlines)-1, i))]
}

// The least height and depth of a vertebral body in mm. A body that lost most of
// its height still has more.
const (
	bodyLowest     = 4
	bodyShallowest = 15
)

// plausible reports whether the endplates lie apart at the front, the middle and
// the back, so that heights and their ratios mean something.
func (b *body) plausible() bool {
	h := heights(b.top, b.bottom, b.waist[back], b.waist[front], b.width)
	return min(h.AnteriorMm, h.MiddleMm, h.PosteriorMm) >= bodyLowest && b.depth >= bodyShallowest
}
