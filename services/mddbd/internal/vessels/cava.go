package vessels

import (
	"math"
)

const (
	// cavaRays is the number of directions a round thing is measured in.
	cavaRays = 16
	// The vena cava of an adult has a radius between these, in mm, and lies this
	// far to the right of the middle of the aorta, and in front of or behind it.
	cavaThin, cavaWide   = 4.5, 17
	cavaNear, cavaFar    = 13, 48
	cavaFront, cavaBack  = 26, 16
	cavaTryMm            = 4.0
	cavaPlaneMm          = 2.4 // distance of the cross-sections
	cavaLeastMm          = 40  // the shortest one that is believed
	cavaClear            = 0.6 // part of the outline that has to show
	cavaSkip             = 4   // cross-sections that may be missing in a row
	cavaEdgeHu           = 30  // least step in HU at its edge
	cavaExpectX, expectY = 27, 3
)

// round is a round thing in a cross-section of the patient.
type round struct {
	at     Vec
	radii  [cavaRays]float64
	seen   [cavaRays]bool
	clear  float64
	radius float64 // of the circle with the same area
	rough  float64 // spread of the radii by their mean
	hu     float64
}

// cavaTrack is the vena cava from the head to the feet.
type cavaTrack struct {
	sections []round
	clear    float64
	hu       float64
	// spread is half the distance of the quartiles of the density.
	spread float64
}

var cavaDirections = func() (d [cavaRays][2]float64) {
	for i := range d {
		d[i][1], d[i][0] = math.Sincos(2 * math.Pi * float64(i) / cavaRays)
	}
	return d
}()

// roundAt measures the round thing around a place and moves to its middle.
func (w *work) roundAt(at Vec, step float64) (round, bool) {
	r := round{at: at}
	for range 4 {
		if !w.trace(&r, step) {
			return r, false
		}
		var dx, dy float64
		for i, d := range cavaDirections {
			dx, dy = dx+r.radii[i]*d[0], dy+r.radii[i]*d[1]
		}
		dx, dy = dx*2/cavaRays, dy*2/cavaRays
		r.at[0], r.at[1] = r.at[0]+dx, r.at[1]+dy
		if math.Hypot(dx, dy) < 0.4 {
			break
		}
	}
	return r, w.trace(&r, step)
}

// trace finds the edge in every direction: where the density leaves that of the
// middle by a step.
func (w *work) trace(r *round, step float64) bool {
	l := w.lattice
	middle := l.at(r.at)
	if middle < 0 {
		return false
	}
	r.hu = l.densityAround(r.at, middle)
	if r.hu < 5 { // fat, gas and lung are no blood
		return false
	}
	hits := []float64{}
	for i, d := range cavaDirections {
		var radius float64
		if radius, r.seen[i] = l.edgeToward(r.at, d, r.hu, step); r.seen[i] {
			r.radii[i] = radius
			hits = append(hits, radius)
		}
	}
	if len(hits) < cavaRays/2 {
		return false
	}
	usual, area := quantile(hits, 0.5), 0.0
	r.rough = 0
	for i := range r.radii {
		if !r.seen[i] {
			r.radii[i] = usual
		}
		area += r.radii[i] * r.radii[i] / cavaRays
		r.rough += math.Abs(r.radii[i]-usual) / usual / cavaRays
	}
	r.radius, r.clear = math.Sqrt(area), float64(len(hits))/cavaRays
	return r.radius >= cavaThin && r.radius <= cavaWide
}

// densityAround is the median of the cell in the middle and of those 2 mm around
// the place.
func (l *lattice) densityAround(at Vec, middle int) float64 {
	values := []float64{float64(l.values[middle])}
	for _, d := range cavaDirections {
		if i := l.at(Vec{at[0] + 2*d[0], at[1] + 2*d[1], at[2]}); i >= 0 {
			values = append(values, float64(l.values[i]))
		}
	}
	return quantile(values, 0.5)
}

// edgeToward is how far from a place the density differs from hu by more than a
// step. It is false when it does not before the lattice or the search ends.
func (l *lattice) edgeToward(at Vec, d [2]float64, hu, step float64) (float64, bool) {
	for reach := l.Size[0]; reach <= cavaWide+3; reach += l.Size[0] / 2 {
		c := l.at(Vec{at[0] + reach*d[0], at[1] + reach*d[1], at[2]})
		if c < 0 {
			break
		}
		if math.Abs(float64(l.values[c])-hu) > step {
			return reach - l.Size[0]/4, true
		}
	}
	return 0, false
}
