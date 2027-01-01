package wall

import (
	"math"
	"slices"
)

const (
	// waves is the number of waves around the patient the smooth course has: it
	// follows the shape of a trunk and no bulge.
	waves     = 4
	unknowns  = 2*waves + 1
	fitRounds = 10
	// The first rounds use the waves of an ellipse alone, because more waves follow
	// a large protrusion in part and then do not let go of it.
	roundRounds, roundUnknowns = 5, 5
	// leastScale and mostScale enclose the scatter in mm the fit works with.
	leastScale, mostScale = 2, 5
	// startFront and startSide are how far outside the first course a radius may
	// lie. At the front, something farther out is a protrusion rather than a place
	// with less fat.
	startFront, startSide = 10, 24
	// hollowFront and hollowSide are how far inside the smooth course a ray has
	// missed the layer and met something in the abdomen. That happens at the front,
	// where the wall is thin. At the sides the muscles and the iliac bone are thick,
	// and the fat over them differs more.
	hollowFront, hollowSide = 14, 34
	// frontRays is how far to each side the front reaches: 70 degrees.
	frontRays = 140
)

// hollow is the limit for a direction.
func hollow(ray int) float64 {
	if ray <= frontRays || ray >= rays-frontRays {
		return hollowFront
	}
	return hollowSide
}

// startOut is the limit outside the first course for a direction.
func startOut(ray int) float64 {
	if hollow(ray) == hollowFront {
		return startFront
	}
	return startSide
}

// fitted is a smooth closed course through the radii that leaves out those far
// from it. Radii of 0 were not seen. A ray that misses the layer meets something
// deep in the abdomen, so the first course is that of the skin, moved inwards by
// the usual thickness of the fat.
func fitted(radii, skin *circle) circle {
	weight, seen := firstWeights(radii, skin)
	if !seen {
		return *skin
	}
	var table [rays][unknowns]float64
	for ray := range rays {
		table[ray] = terms(ray)
	}
	var out circle
	for round := range fitRounds {
		n := unknowns
		if round < roundRounds {
			n = roundUnknowns
		}
		course := solve(&table, radii, &weight, n)
		for ray := range out {
			out[ray] = valueOf(&course, table[ray])
		}
		weight = weightsAround(radii, &out)
	}
	return out
}

// firstWeights takes the radii close to the skin moved inwards by the usual
// thickness of the fat. It is false when no radius was seen.
func firstWeights(radii, skin *circle) (weight circle, seen bool) {
	var fat []float64
	for ray, r := range radii {
		if r > 0 {
			fat = append(fat, skin[ray]-r)
		}
	}
	if len(fat) == 0 {
		return weight, false
	}
	slices.Sort(fat)
	usual := fat[len(fat)/2]
	for ray, r := range radii {
		if off := r - skin[ray] + usual; r > 0 && off > -hollow(ray) && off < startOut(ray) {
			weight[ray] = 1
		}
	}
	return weight, true
}

// weightsAround are less the farther a radius is from the course, for a scale
// taken from the usual distance.
func weightsAround(radii, course *circle) (weight circle) {
	var away []float64
	for ray, r := range radii {
		if r > 0 {
			away = append(away, math.Abs(r-course[ray]))
		}
	}
	slices.Sort(away)
	scale := max(leastScale, min(mostScale, 1.5*away[len(away)/2]))
	for ray, r := range radii {
		u := (r - course[ray]) / (4 * scale)
		if r > 0 && math.Abs(u) < 1 {
			weight[ray] = (1 - u*u) * (1 - u*u)
		}
	}
	return weight
}

func terms(ray int) (t [unknowns]float64) {
	t[0] = 1
	for k := 1; k <= waves; k++ {
		t[2*k-1], t[2*k] = math.Sincos(2 * math.Pi * float64(k*ray%rays) / rays)
	}
	return t
}

func valueOf(waves *[unknowns]float64, terms [unknowns]float64) (v float64) {
	for i, t := range terms {
		v += waves[i] * t
	}
	return v
}

// equations are those of a least squares fit, with the right side in the last
// column.
type equations [unknowns][unknowns + 1]float64

// solve is the weighted least squares fit of the first n terms, by elimination.
func solve(table *[rays][unknowns]float64, radii, weight *circle, n int) (out [unknowns]float64) {
	var m equations
	for ray := range rays {
		if weight[ray] != 0 {
			m.add(&table[ray], weight[ray], radii[ray], n)
		}
	}
	for i := range n { // the matrix is symmetric
		for j := range i {
			m[i][j] = m[j][i]
		}
	}
	m.eliminate(n)
	for i := n - 1; i >= 0; i-- {
		v := m[i][unknowns]
		for k := i + 1; k < n; k++ {
			v -= m[i][k] * out[k]
		}
		out[i] = v / m[i][i]
	}
	return out
}

// add takes a ray with the terms t, the weight w and the radius r into the upper
// half of the matrix.
func (m *equations) add(t *[unknowns]float64, w, r float64, n int) {
	for i := range n {
		part := w * t[i]
		for j := i; j < n; j++ {
			m[i][j] += part * t[j]
		}
		m[i][unknowns] += part * r
	}
}

// eliminate brings the equations into the form of a triangle.
func (m *equations) eliminate(n int) {
	for i := range n {
		m[i][i] += 1e-3 // keeps a wave that few rays show close to nothing
		for j := i + 1; j < n; j++ {
			f := m[j][i] / m[i][i]
			for k := i; k <= unknowns; k++ {
				m[j][k] -= f * m[i][k]
			}
		}
	}
}
