package appendix

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// leastDenseCells is the least size of a dense object.
	leastDenseCells = 4
	// compact is how much longer than a ball of its volume a compact object is at most.
	compact = 1.9
	// filledShare is the part of the length with dense content from which that is
	// taken for contrast agent.
	filledShare = 0.25
	// mostConfidence is that of an object that meets every rule.
	mostConfidence = 0.9
)

// tubeCells is the set of the cells that belong to the tube.
func (s *scene) tubeCells(c *candidate) []bool {
	set := make([]bool, s.Grid.Count())
	for _, f := range c.fronts {
		for _, i := range f.cells {
			set[i] = true
		}
	}
	return set
}

// along is the place on the middle line next to another place.
func (out *Appendix) along(p Vec) (mm float64) {
	best := math.Inf(1)
	for i := range out.Centreline {
		st := &out.Centreline[i]
		if d := trunk.Length(trunk.Minus(p, st.Place.Mm)); d < best {
			best, mm = d, st.AlongMm
		}
	}
	return mm
}

// denseObjects measures what is as dense as calcium or contrast agent in the tube.
func (s *scene) denseObjects(tube []bool, out *Appendix) {
	set := make([]bool, len(tube))
	for i, in := range tube {
		set[i] = in && float64(s.Hu[i]) >= s.denseHu
	}
	for _, part := range closeup.Parts(&s.Grid, set) {
		if len(part) < leastDenseCells {
			continue
		}
		d := DenseContent{Focus: s.Measure(part, s.soft, s.noise), Kind: KindAppendicolith}
		d.AlongMm = out.along(d.Centre.Mm)
		certain := 1.0
		say := func(factor float64, format string, args ...any) {
			certain, d.Reasons = certain*factor, append(d.Reasons, fmt.Sprintf(format, args...))
		}
		say(1, "it lies in the tube, %.0f mm from the caecum", d.AlongMm)
		long := d.DiametersMm[0].Value / (2 * math.Cbrt(3*d.VolumeMm3.Value/(4*math.Pi)))
		if long < compact {
			say(1, "it is compact, with values up to %.0f HU", d.MaxHu.Value)
		} else {
			d.Kind = KindDense
			say(0.7, "it is elongated, as contrast agent in the lumen is")
		}
		if out.Content.DenseShare > filledShare {
			d.Kind = KindDense
			say(0.6, "much of the lumen holds dense content, as after contrast agent in the bowel")
		}
		if d.DiametersMm[0].Value < 2*s.SliceMm {
			say(0.7, "it is less than two slices long")
		}
		if out.Status == StatusUncertain {
			say(0.6, "it is not certain that the tube is the appendix")
		}
		d.Confidence = round2(mostConfidence * certain)
		out.DenseContent = append(out.DenseContent, d)
	}
}
