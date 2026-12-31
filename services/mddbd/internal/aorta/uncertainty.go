package aorta

import (
	"math"

	"mddb/internal/stats"
)

// Uncertainty and Term are those of the whole imaging module.
type (
	Uncertainty = stats.Uncertainty
	Term        = stats.Term
)

// The values of Term.Source.
const (
	// SourceVoxel: the size of a voxel in the direction of the measurement.
	SourceVoxel = stats.SourceVoxel
	// SourceObliquity: the measurement repeated with the cross-section turned by
	// the error of the centreline's direction.
	SourceObliquity = "obliquity"
	// SourceSharpness: the outline repeated at a higher and a lower value of the
	// edge.
	SourceSharpness = "boundarySharpness"
	// SourceHidden: the part of the outline where no edge shows.
	SourceHidden = "hiddenBoundary"
	// SourceNoise: the noise of the scan.
	SourceNoise = stats.SourceNoise
	// SourceThreshold: the volume repeated with a higher and a lower threshold.
	SourceThreshold = stats.SourceThreshold
	// SourceCentreline: how much the smoothing of the centreline changes.
	SourceCentreline = "centreline"
	// SourceSpread: the scatter of the stations around a straight line.
	SourceSpread = "spread"
	// SourceEnds: how exactly the place of an end is known.
	SourceEnds = "ends"
	// SourceReference: the error of the value it is compared with.
	SourceReference = "reference"
	// SourceMatching: the place along the vessel in the other series.
	SourceMatching = "matching"
	// SourceBefore and SourceAfter: the errors in the two series.
	SourceBefore = stats.SourceBefore
	SourceAfter  = stats.SourceAfter
)

// uncertain puts independent terms together.
func uncertain(digits int, terms ...Term) Uncertainty {
	u := *stats.Combine(digits, terms...)
	u.PlusMinus += 0 // a sum of nothing comes as -0, which JSON shows
	return u
}

const (
	// leastTilt is the least error in degrees of a direction of the centreline.
	leastTilt = 1.5
	// tiltReach is over how many cross-sections on each side that is estimated.
	tiltReach = 4
	// hiddenError is the error of a radius that comes from the vessel above and
	// below, as a part of it.
	hiddenError = 0.12
)

// errors are the parts of the error of a diameter in mm.
type diameterErrors struct {
	voxel, tilted, sharp, hidden float64
	// tilt is the error of the direction in degrees.
	tilt float64
}

func (e *diameterErrors) diameter() Uncertainty {
	return uncertain(1, Term{Source: SourceVoxel, PlusMinus: e.voxel}, Term{Source: SourceObliquity, PlusMinus: e.tilted}, Term{Source: SourceSharpness, PlusMinus: e.sharp}, Term{Source: SourceHidden, PlusMinus: e.hidden})
}

// errorsOf repeats the outline of a cross-section in the ways it could have come
// out otherwise.
func (v *vessel) errorsOf(f *field, i int) diameterErrors {
	s := &v.sections[i]
	e := diameterErrors{voxel: max(f.extent(s.left), f.extent(s.front)), tilt: v.tiltAt(i)}
	n := node{prior: s.shape.equivalent() / 2, trusted: s.limit == 0}
	reach := 1.8*n.prior + 15
	p := f.patchAt(&s.frame, reach)
	t := v.tissueAt(p, n)
	if !n.trusted && !v.contrast {
		t.priorCost = priorCostUnclear
	}
	size := func(p *patch, t tissue) float64 {
		o := t.trace(p, !v.contrast || n.trusted)
		o.smooth()
		sh := o.shape()
		return sh.equivalent()
	}
	usual := size(p, t)
	sin, cos := math.Sincos(e.tilt * math.Pi / 180)
	for _, side := range [2]vec{s.left, s.front} {
		at := s.turned(s.origin, s.along.times(cos).plus(side.times(sin)))
		e.tilted = max(e.tilted, math.Abs(size(f.patchAt(&at, reach), t)-usual))
	}
	inner, outer := t, t
	inner.level, outer.level = 1, -1
	e.sharp = math.Abs(size(p, outer)-size(p, inner)) / 2
	e.hidden = (1 - s.clear()) * hiddenError * 2 * n.prior
	if s.limit > 0 && !v.contrast { // with it the blood shows where the wall is
		e.hidden = max(e.hidden, s.limit-2*n.prior)
	}
	return e
}

// extent is the size of a voxel in a direction.
func (a *affine) extent(direction vec) float64 {
	var sum float64
	for _, step := range a.steps {
		d := step.dot(direction)
		sum += d * d
	}
	return math.Sqrt(sum)
}

// tiltAt is the error in degrees of the direction of the centreline, from how
// far the middles of the outlines lie beside the line.
func (v *vessel) tiltAt(i int) float64 {
	var beside, n, lever float64
	for k := max(0, i-tiltReach); k <= min(len(v.sections)-1, i+tiltReach); k++ {
		s := &v.sections[k]
		beside += s.shape.x*s.shape.x + s.shape.y*s.shape.y
		lever += float64((k - i) * (k - i))
		n++
	}
	// The error of a slope through n places is their scatter by the root of the
	// sum of the squared distances.
	slope := math.Sqrt(beside/n) / (sectionMm * math.Sqrt(max(1, lever)))
	return max(leastTilt, 2*math.Atan(slope)*180/math.Pi)
}

// meanError is the error of a mean over an area in mm² of a cross-section: twice
// the standard error.
func (a *analysis) meanError(area float64) Uncertainty {
	voxel := a.series.Spacing.Slice * a.series.Spacing.Row * a.series.Spacing.Column
	return uncertain(1, Term{Source: SourceNoise, PlusMinus: 2 * a.tube.noise / math.Sqrt(max(1, area*(2*thick+1)/voxel))})
}

// pixel is the largest size of a voxel across the patient.
func (a *analysis) pixel() float64 { return max(a.extent(upright.left), a.extent(upright.front)) }

// areaError is that of an area seen in a cross-section whose edge may lie half a
// voxel off.
func areaError(area, voxel float64) Uncertainty {
	return uncertain(1, Term{Source: SourceVoxel, PlusMinus: min(area, math.Sqrt(math.Pi*area)*voxel)})
}
