package aorta

import "math"

// vec is a place or a direction in the axes of the patient, in mm: x to the
// left, y to the back, z to the head.
type vec [3]float64

func (a vec) plus(b vec) vec { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a vec) minus(b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a vec) times(f float64) vec { return vec{a[0] * f, a[1] * f, a[2] * f} }

func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a vec) length() float64 { return math.Sqrt(a.dot(a)) }

func (a vec) unit() vec { return a.times(1 / a.length()) }

// frame is a cross-section: a place on the centreline with axes of its own, at
// right angles and of length 1. along points downstream.
type frame struct {
	origin, left, front, along vec
}

// turned is the frame at another place with another direction. Its axes stay as
// close as possible to those of f, so that an angle means the same side of the
// vessel from one cross-section to the next, also where the vessel arches over.
func (f frame) turned(origin, along vec) frame {
	along = along.unit()
	front := f.front.minus(along.times(f.front.dot(along))).unit()
	return frame{origin: origin, left: front.cross(along), front: front, along: along}
}

// upright is the frame every line starts from: seen from the feet.
var upright = frame{left: vec{1, 0, 0}, front: vec{0, -1, 0}, along: vec{0, 0, -1}}

// place is the point u to the left, v to the front and h downstream.
func (f *frame) place(u, v, h float64) vec {
	return vec{
		f.origin[0] + u*f.left[0] + v*f.front[0] + h*f.along[0],
		f.origin[1] + u*f.left[1] + v*f.front[1] + h*f.along[1],
		f.origin[2] + u*f.left[2] + v*f.front[2] + h*f.along[2],
	}
}

// within is the inverse of place.
func (f *frame) within(p vec) (u, v, h float64) {
	d := p.minus(f.origin)
	return d.dot(f.left), d.dot(f.front), d.dot(f.along)
}

func clamped(v, low, high float64) float64 { return max(low, min(high, v)) }

func rounded(v float64, digits int) float64 {
	f := math.Pow10(digits)
	return math.Round(v*f)/f + 0 // no negative zero
}

func pointer(v float64, digits int) *float64 {
	v = rounded(v, digits)
	return &v
}
