package spine

import "math"

// Vec is a place or a direction in the axes of the patient, in mm: x to the
// left, y to the back, z to the head.
type Vec [3]float64

func (a Vec) plus(b Vec) Vec { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a Vec) minus(b Vec) Vec { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a Vec) times(f float64) Vec { return Vec{a[0] * f, a[1] * f, a[2] * f} }

func (a Vec) dot(b Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a Vec) cross(b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a Vec) length() float64 { return math.Sqrt(a.dot(a)) }

func (a Vec) unit() Vec { return a.times(1 / a.length()) }

// frame is a place with axes of its own: left, front and up are at right angles
// and of length 1.
type frame struct {
	origin, left, front, up Vec
}

// newFrame turns the axes so that up is one of them and front stays as close as
// possible to the given direction.
func newFrame(origin, up, front Vec) frame {
	up = up.unit()
	front = front.minus(up.times(front.dot(up))).unit()
	return frame{origin: origin, left: up.cross(front), front: front, up: up}
}

// place is the point u to the left, v to the front and h up from the origin.
func (f frame) place(u, v, h float64) Vec {
	return Vec{
		f.origin[0] + u*f.left[0] + v*f.front[0] + h*f.up[0],
		f.origin[1] + u*f.left[1] + v*f.front[1] + h*f.up[1],
		f.origin[2] + u*f.left[2] + v*f.front[2] + h*f.up[2],
	}
}

// within is the inverse of place.
func (f frame) within(p Vec) (u, v, h float64) {
	d := p.minus(f.origin)
	return d.dot(f.left), d.dot(f.front), d.dot(f.up)
}

// tilted is the frame with up leaning to the plane h = a + b·u + c·v.
func (f frame) tilted(p plane) frame {
	up := f.up.minus(f.left.times(p.b)).minus(f.front.times(p.c))
	return newFrame(f.place(0, 0, p.a), up, f.front)
}

// degrees is the angle whose tangent is slope.
func degrees(slope float64) float64 { return math.Atan(slope) * 180 / math.Pi }

// lean are the angles in degrees by which a direction leans to the back and to
// the left of the direction to the head.
func lean(up Vec) (toBack, toLeft float64) {
	return math.Atan2(up[1], up[2]) * 180 / math.Pi, math.Atan2(up[0], up[2]) * 180 / math.Pi
}
