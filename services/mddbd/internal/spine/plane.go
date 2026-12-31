package spine

import (
	"math"
	"slices"
)

// plane is the plane h = a + b·u + c·v of a frame.
type plane struct{ a, b, c float64 }

func (p plane) at(u, v float64) float64 { return p.a + p.b*u + p.c*v }

// point is a place on a surface over a frame.
type point struct{ u, v, h float64 }

// fitRim fits the plane through the edge of an endplate, from corner to corner:
// the middle is hollow, deepest off centre, and would tilt the plane. Points
// count from rimFrom of the half axes a and b on, or all when there are few.
func fitRim(points []point, a, b float64) (plane, float64, bool) {
	edge := slices.DeleteFunc(slices.Clone(points), func(p point) bool { return math.Hypot(p.u/a, p.v/b) < rimFrom })
	if fit, spread, ok := fitPlane(edge); ok && len(edge) >= len(points)/4 {
		return fit, spread, true
	}
	return fitPlane(points)
}

const rimFrom = 0.62

// fitPlane fits a plane to the points by least squares and repeats it without
// the points far from it, so that outgrowths and gaps do not tilt it. spread is
// the median distance in mm of the points from the plane. ok is false for
// points that do not span a plane.
func fitPlane(points []point) (fit plane, spread float64, ok bool) {
	used := points
	for range 4 {
		if fit, ok = leastSquares(used); !ok {
			return fit, 0, false
		}
		off := make([]float64, len(points))
		for i, p := range points {
			off[i] = math.Abs(p.h - fit.at(p.u, p.v))
		}
		spread = median(off)
		limit := max(1.5, 3*spread)
		used = slices.DeleteFunc(slices.Clone(points), func(p point) bool { return math.Abs(p.h-fit.at(p.u, p.v)) > limit })
	}
	return fit, spread, true
}

func leastSquares(points []point) (plane, bool) {
	n := float64(len(points))
	if n < 3 {
		return plane{}, false
	}
	var u, v, h float64
	for _, p := range points {
		u, v, h = u+p.u/n, v+p.v/n, h+p.h/n
	}
	var uu, uv, vv, uh, vh float64
	for _, p := range points {
		du, dv, dh := p.u-u, p.v-v, p.h-h
		uu, uv, vv, uh, vh = uu+du*du, uv+du*dv, vv+dv*dv, uh+du*dh, vh+dv*dh
	}
	det := uu*vv - uv*uv
	if det < 1e-6*(uu+vv)*(uu+vv) || det == 0 {
		return plane{}, false
	}
	b, c := (uh*vv-vh*uv)/det, (vh*uu-uh*uv)/det
	return plane{h - b*u - c*v, b, c}, true
}
