package bowel

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/wall"
)

// rays is the number of directions around the patient. Ray 0 runs to the front,
// and the numbers rise to the left side of the patient.
const rays = 180

func rayOf(dx, dy float64) int {
	turn := math.Atan2(dx, -dy) / (2 * math.Pi) * rays
	return (int(math.Round(turn)) + rays) % rays
}

type circle [rays]float64

// ring is the layer of muscle and bone around the abdomen, in every plane of the
// survey.
type ring struct {
	*trunk.Planes
	centre [][2]float64
	// outer and inner are the distances from the centre to both sides of the
	// layer.
	outer, inner []circle
	skin         []circle
	valid        []bool
}

const (
	// skinDeep is how deep the skin and its blurred edge reach.
	skinDeep = 4
	// leastLayerMm is the least thickness that is no vessel or membrane.
	leastLayerMm = 4.5
	// mostLayerMm is the largest thickness of the wall at the front and sides.
	mostLayerMm = 30
	// smoothRays and smoothPlanes are how far a radius takes part in the smoothing
	// of its neighbours.
	smoothRays, smoothPlanes = 10, 2
	// centreMm is how far around the centre no border is looked for.
	centreMm = 25
	// frontRays is how far the front reaches to each side.
	frontRays = 24
	// wallReachMm is how far a contour of package wall serves above and below.
	wallReachMm = 12
)

// newRing finds the layer, or takes its outer side from the result of package
// wall.
func newRing(p *trunk.Planes, t tones, w *wall.Wall) *ring {
	n := p.Grid.NZ
	r := &ring{Planes: p, centre: make([][2]float64, n), outer: make([]circle, n), inner: make([]circle, n), skin: make([]circle, n), valid: make([]bool, n)}
	r.centres()
	for z := range n {
		if r.valid[z] {
			r.measure(z, t.middle())
		}
	}
	r.steady()
	if w != nil {
		r.take(w.Contour)
	}
	bony := r.bony()
	for z := range n {
		if r.valid[z] {
			r.thickness(z, t.middle(), bony)
		}
	}
	thick := r.smooth(r.inner)
	for z := range n {
		for ray := range rays {
			r.inner[z][ray] = max(1, r.outer[z][ray]-thick[z][ray])
		}
	}
	return r
}

// steady smooths the outer side as a part of the distance to the skin, which
// changes less from ray to ray than the distance itself.
func (r *ring) steady() {
	part := make([]circle, len(r.outer))
	for z := range part {
		for ray := range rays {
			part[z][ray] = r.outer[z][ray] / max(1, r.skin[z][ray])
		}
	}
	for z, smooth := range r.smooth(part) {
		for ray := range rays {
			r.outer[z][ray] = smooth[ray] * r.skin[z][ray]
		}
		r.bridge(z)
	}
}

// bridge draws the front of the layer at least as far out as the straight line
// between its parts on both sides. Between the rectus muscles it is often too
// thin to be seen.
func (r *ring) bridge(z int) {
	from := r.outer[z]
	for ray := -frontRays; ray <= frontRays; ray++ {
		at := (ray + rays) % rays
		for _, k := range [...]int{8, 14, 20} {
			a, b := from[(ray-k+rays)%rays], from[(ray+k+rays)%rays]
			line := 0.0
			if a > 0 && b > 0 {
				line = 2 * a * b * math.Cos(2*math.Pi*float64(k)/rays) / (a + b)
			}
			r.outer[z][at] = max(r.outer[z][at], min(line, r.skin[z][at]-skinDeep))
		}
	}
}

// smooth takes the median over the rays and planes around. A ray without a layer
// has 0 and does not count.
func (r *ring) smooth(all []circle) []circle {
	out := make([]circle, len(all))
	var near []float64
	for z := range all {
		if !r.valid[z] {
			continue
		}
		for ray := range rays {
			near = r.near(near[:0], all, z, ray)
			if len(near) > 0 {
				out[z][ray] = median(near)
			}
		}
	}
	return out
}

// near adds the values of the rays and planes around a ray to out.
func (r *ring) near(out []float64, all []circle, z, ray int) []float64 {
	for at := max(0, z-smoothPlanes); at < min(len(all), z+smoothPlanes+1); at++ {
		if !r.valid[at] {
			continue
		}
		for off := -smoothRays; off <= smoothRays; off++ {
			if v := all[at][(ray+off+rays)%rays]; v > 0 {
				out = append(out, v)
			}
		}
	}
	return out
}

// take replaces the outer side by the contours of package wall, plane by plane
// where one lies close.
func (r *ring) take(contour []wall.Ring) {
	for z := range r.outer {
		best, off := -1, float64(wallReachMm)
		for i := range contour {
			if d := math.Abs(contour[i].ZMm - r.Height(z)); d <= off {
				best, off = i, d
			}
		}
		if best < 0 || !r.valid[z] {
			continue
		}
		for _, point := range contour[best].Points {
			p := r.Place(point.Slice, point.Row, point.Column)
			dx, dy := p[0]-r.centre[z][0], p[1]-r.centre[z][1]
			r.outer[z][rayOf(dx, dy)] = math.Hypot(dx, dy)
		}
	}
}
