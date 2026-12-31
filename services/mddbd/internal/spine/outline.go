package spine

import (
	"math"
	"slices"
)

// rays is the number of directions an outline has. Ray 0 points to the back,
// ray rays/4 to the right, rays/2 to the front.
const rays = 48

// outline is the distance from the axis of a vertebral body to its surface.
type outline [rays]float64

// directions are those of the rays in a frame: to the left and to the front.
var directions = func() (all [rays][2]float64) {
	for ray := range all {
		angle := 2 * math.Pi * float64(ray) / rays
		all[ray] = [2]float64{-math.Sin(angle), -math.Cos(angle)}
	}
	return all
}()

func direction(ray int) (u, v float64) { return directions[ray][0], directions[ray][1] }

const (
	back  = 0
	right = rays / 4
	front = rays / 2
	left  = 3 * rays / 4
)

// at is the distance to the surface towards a place.
func (o *outline) at(u, v float64) float64 {
	turn := math.Atan2(-u, -v) / (2 * math.Pi) * rays
	if turn < 0 {
		turn += rays
	}
	i := int(turn)
	t := turn - float64(i)
	return o[i%rays]*(1-t) + o[(i+1)%rays]*t
}

func ellipse(a, b float64) outline {
	var o outline
	for ray := range o {
		u, v := direction(ray)
		o[ray] = 1 / math.Hypot(u/a, v/b)
	}
	return o
}

const (
	outlineStep = 0.5 // mm
	// outlineBend is the most steps the distance may change from ray to ray
	// beside that of the expected outline.
	outlineBend = 3
	// outlineDrift is what every mm away from the expected outline costs, as a
	// part of a drop of 100 HU.
	outlineDrift = 0.04
)

// Where the density is read to judge a place on the outline, in steps.
const (
	innerSteps   = 5 // to the inside, for the surface
	cortexSteps  = 2 // the cortex begins here
	outsideSteps = 3
	outerSteps   = 5  // to the outside, for the surface
	surfaceDrop  = 60 // HU, the least drop that has a middle
)

// trace finds the outline between heights low and high of a frame, at most
// inner mm inside and outer mm outside the expected one: the closed line with
// the largest drop of density from the inside to the outside.
func (f *field) trace(at frame, low, high float64, expected outline, inner, outer float64) outline {
	states := int((inner+outer)/outlineStep) + 1
	scores := make([][]float32, rays+1)
	profiles := make([][]float64, rays)
	for ray := range rays {
		start := expected[ray] - inner
		profiles[ray] = f.profile(at, ray, start-innerSteps*outlineStep, states+innerSteps+outerSteps, low, high)
		scores[ray] = make([]float32, states)
		for state := range scores[ray] {
			line := profiles[ray][state:]
			inside := max(line[innerSteps-cortexSteps], line[innerSteps-2*cortexSteps])
			drop := inside - line[innerSteps+outsideSteps]
			scores[ray][state] = float32(drop/100 - outlineDrift*math.Abs(start+float64(state)*outlineStep-expected[ray]))
		}
	}
	scores[rays] = scores[0] // around the axis and back to the start
	path := bestPath(scores, func(state int, from func(int, float32)) {
		for d := -outlineBend; d <= outlineBend; d++ {
			if p := state + d; p >= 0 && p < states {
				from(p, 0.05*float32(d*d))
			}
		}
	})
	var o outline
	for ray := range o {
		line := profiles[ray][path[ray] : path[ray]+innerSteps+outerSteps+1]
		o[ray] = max(expected[ray]-inner+(float64(path[ray])+surfaceIn(line)-innerSteps)*outlineStep, 1)
	}
	return o
}

// profile is the mean density over the heights along a ray, n values from r on.
func (f *field) profile(at frame, ray int, r float64, n int, low, high float64) []float64 {
	const between = 1.5 // mm from height to height
	heights := int((high-low)/between) + 1
	u, v := direction(ray)
	out := make([]float64, n)
	for i := range out {
		d := max(r+float64(i)*outlineStep, 0)
		var sum float64
		for h := range heights {
			sum += clamped(f.at(at.place(u*d, v*d, low+float64(h)*between)), -50, 500)
		}
		out[i] = sum / float64(heights)
	}
	return out
}

// surfaceIn is the place in a profile around the outline at which the density is
// halfway from that of the cortex to that outside. The largest drop alone is a
// stretch of more than a millimetre.
func surfaceIn(line []float64) float64 {
	peak := 0
	for i := range innerSteps + 1 {
		if line[i] >= line[peak] {
			peak = i
		}
	}
	low := slices.Min(line[peak:])
	if line[peak]-low < surfaceDrop {
		return innerSteps
	}
	half, i := (line[peak]+low)/2, peak
	for line[i] > half {
		i++
	}
	return float64(i) - (half-line[i])/(line[i-1]-line[i])
}
