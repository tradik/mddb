package bowel

import "math"

// plane is the plane of the survey next to a height; ok is false where that has
// no layer.
func (r *ring) plane(z float64) (i int, ok bool) {
	i = int(math.Round((z - r.First[2]) / r.Grid.Size[2]))
	return i, i >= 0 && i < r.Grid.NZ && r.valid[i]
}

// depth is how far a place lies inside the inner and the outer side of the
// layer, below 0 beyond it.
func (r *ring) depth(p Vec) (inner, outer float64, ok bool) {
	z, ok := r.plane(p[2])
	if !ok {
		return -1, -1, false
	}
	dx, dy := p[0]-r.centre[z][0], p[1]-r.centre[z][1]
	ray, d := rayOf(dx, dy), math.Hypot(dx, dy)
	return r.inner[z][ray] - d, r.outer[z][ray] - d, true
}

// areaCm2 is what the inner side of the layer encloses in a plane.
func (r *ring) areaCm2(z int) float64 {
	sum := 0.0
	for ray := range rays {
		sum += r.inner[z][ray] * r.inner[z][(ray+1)%rays]
	}
	return sum * math.Sin(2*math.Pi/rays) / 2 / 100
}

// corners are the ends of what lies inside the layer.
func (r *ring) corners() (low, high Vec) {
	inf := math.Inf(1)
	low, high = Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for z, ok := range r.valid {
		if !ok {
			continue
		}
		for ray, radius := range r.outer[z] {
			sin, cos := math.Sincos(2 * math.Pi * float64(ray) / rays)
			p := Vec{r.centre[z][0] + (radius+marginMm)*sin, r.centre[z][1] - (radius+marginMm)*cos, r.Height(z)}
			for axis := range p {
				low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
			}
		}
	}
	return low, high
}

// mostlyLung reports whether a plane shows the chest.
func (r *ring) mostlyLung(z int) bool {
	n := 0
	body := r.Grid.Layer(r.Body, z)
	for i, v := range r.LayerOf(z) {
		if body[i] && v < gasHu {
			n++
		}
	}
	return float64(n)*r.Grid.Size[0]*r.Grid.Size[1]/100 >= chestShare*r.areaCm2(z)
}

// cutOff reports whether the scanned field ends inside the layer in a plane, and
// whether it does so over a broad part of its course.
func (r *ring) cutOff(z int) (cut, broad bool) {
	n, near, all := 0, map[int]bool{}, map[int]bool{}
	for _, i := range r.CutCells(z) {
		x, y := r.Cell(i)
		ray := rayOf(x-r.centre[z][0], y-r.centre[z][1]) / cutBin
		all[ray] = true
		if _, outer, ok := r.depth(Vec{x, y, r.Height(z)}); ok && outer > -skinDeep {
			n++
			near[ray] = true
		}
	}
	return n >= leastCutCells, len(near) >= broadCutRays || len(all) >= allCutRays
}

const (
	// leastCutCells at the border of the field show that the layer is cut off.
	leastCutCells = 6
	// cutBin is how many rays are taken together, so that large cells leave no gaps.
	cutBin = 4
	// broadCutRays is a fifth of the way around, where the cavity is cut, too. In a
	// field cut in allCutRays the layer does not show at all.
	broadCutRays = rays / 5 / cutBin
	allCutRays   = 9 * rays / 10 / cutBin
)
