package bowel

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

const (
	// mostPouchMl and mostPouchMm are the largest size of an outpouching,
	// leastPouchMl the least.
	mostPouchMl, leastPouchMl = 1.5, 0.03
	mostPouchMm               = 18
	// neckMm is the largest width of the way into an outpouching that hangs
	// together with the lumen, and tallMm how far it reaches out at least. The
	// folds of the large bowel make wider and lower bulges.
	neckMm, tallMm = 5.0, 4.0
	// besideLumenMm is the largest distance from the lumen of one that does not.
	besideLumenMm = 6
	// roundPart is how much longer than thick an outpouching is at most.
	roundPart = 3.0
	// fatBeyondMm is how close outside it fat lies.
	fatBeyondMm = 5
	// gasFilled is the part of the lumen that must be gas there: a bubble in stool
	// looks like an outpouching.
	gasFilled = 0.7
	// denseInside is the value of dense content.
	denseInside = 200
)

// pouch is a small outpouching of a segment.
type pouch struct {
	cells []int32
	shape shape
	// segment and at are the segment and the section it lies at.
	segment, at int
	dense       bool
}

// findPouches looks for outpouchings on segments like large bowel. assessed is
// the part of their length where that is possible.
func (c *scene) findPouches(all []*traced) (out []pouch, assessed float64) {
	large, numbers := largeOf(all)
	if len(large) == 0 {
		return nil, 0
	}
	try := func(cells []int32) bool {
		p := pouch{cells: cells, shape: c.shapeOf(cells)}
		of, at := nearest(large, p.shape.centre)
		if large[of].sections[at].gasShare < gasFilled || !c.pouchLike(&p, large[of].sections[at].centre) {
			return false
		}
		p.segment, p.at = numbers[of], at
		out = append(out, p)
		return true
	}
	for _, t := range large {
		for _, bulge := range c.bulges(t) {
			try(bulge)
		}
	}
	for _, part := range c.islands(large) {
		if try(part) {
			c.mark(part, gas)
		}
	}
	return out, filledShare(large)
}

// largeOf are the segments like large bowel, and their numbers among all.
func largeOf(all []*traced) (large []*traced, numbers []int) {
	for n, t := range all {
		if t.class == ClassLarge {
			large, numbers = append(large, t), append(numbers, n)
		}
	}
	return large, numbers
}

// filledShare is the part of the sections of some segments that is mostly gas.
func filledShare(all []*traced) float64 {
	seen, total := 0, 0
	for _, t := range all {
		total += len(t.sections)
		for i := range t.sections {
			if t.sections[i].gasShare >= gasFilled {
				seen++
			}
		}
	}
	return float64(seen) / float64(max(1, total))
}

// pouchLike checks the size and the form of a candidate, and that it reaches from
// the lumen into fat.
func (c *scene) pouchLike(p *pouch, lumenAt Vec) bool {
	ml := c.ml(len(p.cells))
	s := &p.shape
	if ml < leastPouchMl || ml > mostPouchMl || s.long > mostPouchMm || s.long > roundPart*(s.deep+c.grid.Size[0]) {
		return false
	}
	bright := 0
	for _, i := range p.cells {
		if c.hu[i] >= denseInside {
			bright++
		}
	}
	p.dense = 3*bright >= len(p.cells)
	away := unit(trunk.Minus(s.centre, lumenAt))
	for mm := 0.0; mm <= s.long/2+fatBeyondMm; mm += c.grid.Size[0] {
		if i, ok := c.at(trunk.Along(s.centre, away, s.thin/4+mm)); ok && math.Abs(float64(c.hu[i])-c.tones.fat) <= fatSpreadHu {
			return true
		}
	}
	return false
}

// bulges are the parts of a segment behind a narrow neck.
func (c *scene) bulges(t *traced) [][]int32 {
	p := c.patchOf(t.cells, 2)
	wide := trunk.Open(&p.grid, p.set, neckMm)
	from := p.grid.Distances(wide, false)
	rest := make([]bool, len(p.set))
	for i, in := range p.set {
		rest[i] = in && !wide[i]
	}
	var out [][]int32
	for _, part := range p.grid.Components(rest, 2) {
		tall := float32(0)
		for k, i := range part {
			tall = max(tall, from[i])
			part[k] = p.outer(i)
		}
		if tall >= tallMm*tallMm && tall < farAwayMm*farAwayMm {
			out = append(out, part)
		}
	}
	return out
}

// farAwayMm is more than any distance inside a segment; without a wide part the
// distance to it is larger.
const farAwayMm = 1000

// islands are the small parts of gas or dense content near the segments, each
// with a wall of its own.
func (c *scene) islands(large []*traced) [][]int32 {
	set, body := make([]bool, len(c.what)), make([]bool, len(c.what))
	for i, what := range c.what {
		set[i] = what == gas || what == other && c.hu[i] >= denseInside
	}
	for _, t := range large {
		for _, i := range t.cells {
			body[i], set[i] = true, false
		}
	}
	near := c.grid.Near(body, besideLumenMm)
	var out [][]int32
	for _, part := range c.grid.Components(set, int(math.Ceil(leastPouchMl*1000/c.grid.CellVolume()))) {
		if slices.ContainsFunc(part, func(i int32) bool { return near[i] }) && c.ml(len(part)) <= mostPouchMl {
			out = append(out, part)
		}
	}
	return out
}
