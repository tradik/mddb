package register

import (
	"context"
	"math"
	"slices"
)

// Fit is how an organ of one scan lies on that of another.
type Fit struct {
	// ToReference takes a point of the scan to where the same place of the
	// organ is in the reference.
	ToReference Rigid
	// MeanMm and P95Mm are the mean and the 95th percentile of the distances
	// between the two surfaces, taken both ways.
	MeanMm, P95Mm float64
	// Reliable: the outlines match well enough to compare places.
	Reliable bool
}

// Limits of a fit that is relied on. An organ that has grown on one side still
// has a mean distance below them.
const (
	reliableMeanMm = 3
	reliableP95Mm  = 8
	// reliablePart is the least part of the surface that both scans show.
	reliablePart = 0.4
	// maxDegrees is the largest turn; a person is not scanned upside down.
	maxDegrees = 60
)

const (
	// startDegrees is how far the starts are turned about each axis.
	startDegrees = 25
	// roughSteps are tried from every start, on roughPoints points; the best
	// one gets fineSteps on all.
	roughSteps, fineSteps = 25, 40
	roughPoints           = 600
	// softMm is the distance from which a point counts less: it may be where
	// the organ has changed.
	softMm = 4.0
)

// NewFit lays an organ on that of a reference.
func NewFit(ctx context.Context, reference, moving *Shape) (Fit, error) {
	rough := moving.surface
	if step := len(rough) / roughPoints; step > 1 {
		rough = nil
		for i := 0; i < len(moving.surface); i += step {
			rough = append(rough, moving.surface[i])
		}
	}
	best, least := Identity(), math.Inf(1)
	for _, start := range starts(reference, moving) {
		if err := ctx.Err(); err != nil {
			return Fit{}, err
		}
		r, cost := refine(reference, rough, start, moving.centre, roughSteps)
		if cost < least && r.Degrees() <= maxDegrees {
			best, least = r, cost
		}
	}
	best, _ = refine(reference, moving.surface, best, moving.centre, fineSteps)
	fit := Fit{ToReference: best}
	there, partThere := surfaceDistances(reference, moving.surface, best)
	back, partBack := surfaceDistances(moving, reference.surface, best.Inverse())
	both := slices.Concat(there, back)
	if len(both) == 0 {
		return fit, ctx.Err()
	}
	slices.Sort(both)
	for _, d := range both {
		fit.MeanMm += d / float64(len(both))
	}
	fit.P95Mm = both[(len(both)-1)*95/100]
	fit.Reliable = fit.MeanMm <= reliableMeanMm && fit.P95Mm <= reliableP95Mm && min(partThere, partBack) >= reliablePart
	return fit, ctx.Err()
}

// starts are the movements a fit is tried from.
func starts(reference, moving *Shape) []Rigid {
	centres := Identity()
	centres.Move = sub(reference.centre, moving.centre)
	// When a scan ends inside the organ, the lower ends match and the centres
	// do not.
	ends := centres
	ends.Move[2] = lowest(reference) - lowest(moving)
	var out []Rigid
	for _, moved := range []Rigid{centres, ends} {
		out = append(out, moved)
		for axis := range 3 {
			for _, degrees := range []float64{-startDegrees, startDegrees} {
				turn := Vec{}
				turn[axis] = degrees * math.Pi / 180
				out = append(out, Turning(turn, moving.centre).Then(moved))
			}
		}
	}
	return out
}

func lowest(s *Shape) float64 {
	low := math.Inf(1)
	for _, p := range s.surface {
		low = min(low, p[2])
	}
	return min(low, s.centre[2])
}

// visible reports whether a scan shows the height of a point.
func (s *Shape) visible(p Vec) bool { return p[2] > s.floor+endMm && p[2] < s.ceiling-endMm }

// refine moves points towards the surface of a shape, by damped steps of
// Gauss and Newton, and returns the movement and its mean cost.
func refine(s *Shape, points []Vec, r Rigid, centre Vec, steps int) (Rigid, float64) {
	cost := costOf(s, points, r)
	damping := 1e-3
	for range steps {
		pivot := r.Apply(centre)
		h, g := equations(s, points, r, pivot)
		for a := range 6 {
			h[a][a] += damping*h[a][a] + 1e-9
		}
		step := solve(h, g)
		next := r.Then(Turning(Vec{-step[0], -step[1], -step[2]}, pivot))
		next.Move = sub(next.Move, Vec{step[3], step[4], step[5]})
		after := costOf(s, points, next)
		switch {
		case after >= cost && damping > 1e3:
			return r, cost
		case after >= cost:
			damping *= 10
		default:
			done := cost-after < 1e-6*cost
			r, cost, damping = next, after, max(damping/10, 1e-6)
			if done {
				return r, cost
			}
		}
	}
	return r, cost
}

// equations are those of a step of Gauss and Newton for a turn around pivot and a
// shift: the matrix and the right side.
func equations(s *Shape, points []Vec, r Rigid, pivot Vec) (h [6][6]float64, g [6]float64) {
	for _, p := range points {
		q := r.Apply(p)
		if !s.visible(q) {
			continue
		}
		d, n := s.at(q)
		weight := 1.0
		if off := math.Abs(d); off > softMm {
			weight = softMm / off
		}
		turned := cross(sub(q, pivot), n)
		j := [6]float64{turned[0], turned[1], turned[2], n[0], n[1], n[2]}
		for a := range 6 {
			g[a] += weight * j[a] * d
			for b := range 6 {
				h[a][b] += weight * j[a] * j[b]
			}
		}
	}
	return h, g
}

// costOf is the mean of the squared distances, those above softMm counted
// linearly. A point the reference does not show costs a little, so that no
// organ is moved out of sight.
func costOf(s *Shape, points []Vec, r Rigid) float64 {
	sum := 0.0
	for _, p := range points {
		q := r.Apply(p)
		d := softMm
		if s.visible(q) {
			d, _ = s.at(q)
			d = math.Abs(d)
		}
		if d > softMm {
			d = math.Sqrt(softMm * (2*d - softMm))
		}
		sum += d * d
	}
	return sum / float64(max(1, len(points)))
}

// surfaceDistances are those of the points the shape's scan shows, and which
// part of all that is.
func surfaceDistances(s *Shape, points []Vec, r Rigid) (distances []float64, part float64) {
	for _, p := range points {
		if q := r.Apply(p); s.visible(q) {
			d, _ := s.at(q)
			distances = append(distances, math.Abs(d))
		}
	}
	return distances, float64(len(distances)) / float64(max(1, len(points)))
}

// solve finds x with h·x = g by elimination; h is symmetric and positive.
func solve(h [6][6]float64, g [6]float64) [6]float64 {
	for i := range 6 {
		for row := i + 1; row < 6; row++ {
			factor := h[row][i] / h[i][i]
			for column := i; column < 6; column++ {
				h[row][column] -= factor * h[i][column]
			}
			g[row] -= factor * g[i]
		}
	}
	for i := 5; i >= 0; i-- {
		for column := i + 1; column < 6; column++ {
			g[i] -= h[i][column] * g[column]
		}
		g[i] /= h[i][i]
	}
	return g
}
