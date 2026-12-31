package locate

import (
	"fmt"
	"math"
	"slices"
)

// shape describes a region of cells.
type shape struct {
	volumeMl            float64
	side, front, height float64
	// axes are those of the ellipsoid with the same moments, longest first, in
	// mm; fill is the volume over that of the ellipsoid.
	axes [3]float64
	fill float64
	// united: the region has parts of different density.
	united bool
	// leak is the part of the surface that borders on cells of the same values
	// outside the region, cut the part that lies on the end of the scan, liver
	// the part next to the liver.
	leak, cut, liver float64
}

// measure describes the region of a candidate.
func (w *window) measure(c *candidate) shape {
	var s shape
	var mean, m2 [3]float64
	var xy, xz, yz float64
	n := float64(len(c.cells))
	in := w.SetOf(c.cells)
	var surface, leak, cut, liver float64
	for _, cell := range c.cells {
		i := int(cell)
		x, y, z := w.Place(i)
		p := [3]float64{float64(x) * w.Size[0], float64(y) * w.Size[1], float64(z) * w.Size[2]}
		for a := range 3 {
			mean[a] += p[a]
			m2[a] += p[a] * p[a]
		}
		xy, xz, yz = xy+p[0]*p[1], xz+p[0]*p[2], yz+p[1]*p[2]
		w.Neighbours(i, func(j int) {
			if in[j] {
				return
			}
			surface++
			if w.liver != nil && w.liver[j] <= besideLiverMm*besideLiverMm {
				liver++
			}
			if w.soft[j] && math.Abs(float64(w.values[j])-c.middle) <= c.tolerance {
				leak++
			}
		})
		if z+w.z0 == 0 || z+w.z0 == len(w.frame.x)-1 {
			surface++
			cut++
		}
	}
	for a := range 3 {
		mean[a] /= n
		m2[a] = m2[a]/n - mean[a]*mean[a]
	}
	xy, xz, yz = xy/n-mean[0]*mean[1], xz/n-mean[0]*mean[2], yz/n-mean[1]*mean[2]
	s.volumeMl = n * w.CellVolume() / 1000
	s.side, s.front, s.height = w.position(mean[0]/w.Size[0], mean[1]/w.Size[1], mean[2]/w.Size[2])
	s.axes = eigenvalues([3][3]float64{{m2[0], xy, xz}, {xy, m2[1], yz}, {xz, yz, m2[2]}})
	product := 1.0
	for a, v := range s.axes {
		s.axes[a] = 2 * math.Sqrt(5*max(v, 0))
		product *= s.axes[a]
	}
	if product > 0 {
		s.fill = n * w.CellVolume() / (product * math.Pi / 6)
	}
	surface = max(surface, 1)
	s.leak, s.cut, s.liver = leak/surface, cut/surface, liver/surface
	return s
}

// eigenvalues of a symmetric matrix, largest first, in closed form.
func eigenvalues(m [3][3]float64) [3]float64 {
	mean := (m[0][0] + m[1][1] + m[2][2]) / 3
	off := m[0][1]*m[0][1] + m[0][2]*m[0][2] + m[1][2]*m[1][2]
	spread := math.Sqrt(((m[0][0]-mean)*(m[0][0]-mean) + (m[1][1]-mean)*(m[1][1]-mean) + (m[2][2]-mean)*(m[2][2]-mean) + 2*off) / 6)
	if spread < 1e-9 {
		return [3]float64{mean, mean, mean}
	}
	for i := range 3 {
		m[i][i] -= mean
	}
	det := m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	angle := math.Acos(min(1, max(-1, det/(2*spread*spread*spread)))) / 3
	e := []float64{
		mean + 2*spread*math.Cos(angle),
		mean + 2*spread*math.Cos(angle+2*math.Pi/3),
		mean + 2*spread*math.Cos(angle+4*math.Pi/3),
	}
	slices.Sort(e)
	return [3]float64{e[2], e[1], e[0]}
}

// judge compares a region with what the organ looks like, and with the organ
// beside it that it could be taken for. The confidence of a candidate is 0 when
// one of the checks has the score 0.
func (w *window) judge(c *candidate) {
	if c.shape = w.measure(c); c.leak != nil {
		c.shape.leak, c.shape.united = *c.leak, true
	}
	s, spec := &c.shape, &w.spec
	c.confidence = 1
	for i, score := range spec.scores(s, c.middle) {
		c.confidence *= score
		c.checks = append(c.checks, Check{Name: checkNames[i], Passed: score >= passScore})
	}
	c.confidence = math.Cbrt(c.confidence)
	from, height := "the spine", "the lowest part of the lungs"
	if spec.pelvic {
		from, height = "the middle between the hips", "the hips"
	}
	for i, statement := range []string{
		fmt.Sprintf("The region has %.0f ml; %.0f to %.0f ml are usual.", s.volumeMl, spec.volumeMl.b, spec.volumeMl.c),
		fmt.Sprintf("Its centre lies %.0f mm beside and %.0f mm in front of %s, at %+.0f mm from %s.",
			s.side, s.front, from, s.height, height),
		fmt.Sprintf("It measures about %.0f × %.0f × %.0f mm.", s.axes[0], s.axes[1], s.axes[2]),
		fmt.Sprintf("It fills %.0f %% of an ellipsoid of this size.", 100*s.fill),
		fmt.Sprintf("%.0f %% of its surface borders on tissue of the same density.", 100*s.leak),
		fmt.Sprintf("Its density is about %.0f HU.", c.middle),
	} {
		c.checks[i].Statement = statement
	}
	if w.liver != nil {
		w.judgeLiver(c)
	}
	rival := specs[w.rival]
	other := 1.0
	for _, score := range rival.scores(s, c.middle) {
		other *= score
	}
	if math.Cbrt(other) > c.confidence {
		c.confidence = 0
		c.checks = append(c.checks, Check{Name: "neighbour", Statement: "It looks more like the organ beside it."})
	}
}

// checkNames are the names of the checks in the order of spec.scores.
var checkNames = [6]string{"volume", "position", "size", "shape", "boundary", "density"}

// scores says how well a region fits the organ.
func (o *spec) scores(s *shape, middle float64) [6]float64 {
	boundary := boundaryLimits
	if s.united {
		boundary = unitedLimits
	}
	return [6]float64{
		o.volumeMl.score(s.volumeMl),
		o.centreSide.score(s.side) * o.centreFront.score(s.front) * o.centreHeight.score(s.height),
		o.length.score(s.axes[0]) * o.width.score(s.axes[1]) * o.depth.score(s.axes[2]),
		o.fill.score(s.fill),
		boundary.score(s.leak),
		o.values.score(middle),
	}
}

// passScore is the score from which a check counts as passed.
const passScore = 0.5

// boundaryLimits: a surface that mostly borders on tissue of the same density
// is a cut through something larger.
var boundaryLimits = limits{-1, 0, 0.05, 0.6}

// unitedLimits are those of a region of several parts, which border on each other.
var unitedLimits = limits{-1, 0, 0.15, 0.8}

// fits reports whether all checks passed, with enough margin all together.
func (c *candidate) fits() bool {
	return c.confidence >= leastConfidence &&
		!slices.ContainsFunc(c.checks, func(check Check) bool { return !check.Passed })
}

const leastConfidence = 0.7
