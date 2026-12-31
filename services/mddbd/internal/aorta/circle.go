package aorta

import (
	"math"
	"sort"
)

// circle is a round thing in a cross-section at one height of the survey.
type circle struct {
	x, y, r float64
	// hu is the mean value in its middle.
	hu float64
	// round is the part of the directions in which the edge lies on the circle.
	round float64
	score float64
}

const (
	circleRays = 24
	// circleMin and circleMax are the radii in mm of an adult's aorta, also a
	// very wide one.
	circleMin, circleMax = 5, 45
	// bloodLow and bloodHigh are the values blood can have, with contrast agent
	// or without.
	bloodLow, bloodHigh = 10, 800
	// contrastAboveSoft is from which difference to soft tissue on blood holds
	// contrast agent.
	contrastAboveSoft = 60
	circleTries       = 4
	// circleStill is the move in mm up to which the middle counts as found.
	circleStill = 0.15
)

// directions are those of the rays of a circle.
var directions = func() (out [circleRays][2]float64) {
	for i := range out {
		out[i][1], out[i][0] = math.Sincos(2 * math.Pi * float64(i) / circleRays)
	}
	return out
}()

// edges are the values at which a vessel with the value hu ends: the lower one
// halfway to what lies around it, the upper one towards bone and calcium.
func (s *survey) edges(hu float64) (low, high float64) {
	if hu > s.soft+contrastAboveSoft {
		return (hu + s.soft) / 2, hu + 150
	}
	return (hu + fatValue) / 2, hu + 90
}

// circleAt looks from a place in all directions for the edge and moves to the
// middle of the circle through it. ok is false where there is nothing round.
func (s *survey) circleAt(plane []int16, x, y, least, most float64) (c circle, ok bool) {
	var ends [circleRays]float64
	c = circle{x: x, y: y}
	for try := range circleTries {
		c.hu = 0
		for _, d := range [5][2]float64{{0, 0}, {2, 0}, {-2, 0}, {0, 2}, {0, -2}} {
			c.hu += s.at(plane, c.x+d[0], c.y+d[1]) / 5
		}
		if c.hu < bloodLow || c.hu > bloodHigh {
			return c, false
		}
		low, high := s.edges(c.hu)
		found := 0
		for i, d := range directions {
			if ends[i] = s.ray(plane, c.x, c.y, d, c.hu, low, high, most*1.4); !math.IsNaN(ends[i]) {
				found++
			}
		}
		if found < circleRays/3 {
			return c, false
		}
		before := c
		s.fit(&c, &ends, try == 0)
		if c.r < least || c.r > most {
			return c, false
		}
		if math.Abs(c.x-before.x)+math.Abs(c.y-before.y) < circleStill {
			break
		}
	}
	return c, c.round >= circleEnough
}

// circleEnough is the least part of the edge that lies on the circle.
const circleEnough = 0.45

// fit moves c to the circle through the ends of its rays, leaving out those far
// from it: there the vessel touches something.
func (s *survey) fit(c *circle, ends *[circleRays]float64, first bool) {
	if first {
		found := make([]float64, 0, circleRays)
		for _, r := range ends {
			if !math.IsNaN(r) {
				found = append(found, r)
			}
		}
		sort.Float64s(found)
		c.r = found[len(found)/2]
	}
	cx, cy, wide := 0.0, 0.0, 3.0
	for range 3 {
		points := make([][2]float64, 0, circleRays)
		for i, r := range ends {
			if px, py := r*directions[i][0], r*directions[i][1]; math.Abs(math.Hypot(px-cx, py-cy)-c.r) < max(wide, 0.25*c.r) {
				points = append(points, [2]float64{px, py})
			}
		}
		x, y, r, ok := circleThrough(points)
		if !ok || math.Hypot(x, y) > c.r {
			break
		}
		cx, cy, c.r, wide = x, y, r, max(1.5, wide-1)
	}
	on := 0
	for i, r := range ends {
		if px, py := r*directions[i][0], r*directions[i][1]; math.Abs(math.Hypot(px-cx, py-cy)-c.r) < max(1.2, 0.12*c.r) {
			on++
		}
	}
	c.round = float64(on) / circleRays
	c.x, c.y = c.x+cx, c.y+cy
}

// circleThrough is the circle with the least squares of x²+y²-2ax-2by-c.
func circleThrough(points [][2]float64) (x, y, r float64, ok bool) {
	n := float64(len(points))
	if n < circleRays/4 {
		return 0, 0, 0, false
	}
	var mx, my float64
	for _, p := range points {
		mx, my = mx+p[0]/n, my+p[1]/n
	}
	var xx, xy, yy, xz, yz, zz float64
	for _, p := range points {
		u, v := p[0]-mx, p[1]-my
		w := u*u + v*v
		xx, xy, yy, xz, yz, zz = xx+u*u, xy+u*v, yy+v*v, xz+u*w, yz+v*w, zz+w
	}
	det := xx*yy - xy*xy
	if det < 1e-3*zz*zz { // the points lie on a line or a short arc
		return 0, 0, 0, false
	}
	a, b := (xz*yy-yz*xy)/(2*det), (yz*xx-xz*xy)/(2*det)
	return mx + a, my + b, math.Sqrt(a*a + b*b + zz/n), true
}
