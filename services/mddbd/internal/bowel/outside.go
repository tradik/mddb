package bowel

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

const (
	// leastPocketMl is the least volume of gas that is looked at.
	leastPocketMl = 0.05
	// wallNearMm is how close to the wall of the abdomen, and liverNearMm how close
	// to the liver, gas lies against it.
	wallNearMm  = 6
	liverNearMm = 4
	// againstShare is the part of the surface that does.
	againstShare = 0.25
	// rimMm is the largest thickness of gas in a wall, rimLongMm its least length,
	// rimNearMm its largest distance from the lumen and rimEvenMm by how much that
	// distance changes along it.
	rimMm, rimLongMm = 5, 20
	rimNearMm        = 8
	rimEvenMm        = 1.5
	// aloneMm is how far around a pocket other gas is looked for, and otherGas how
	// much of it there may be, as a part of its own.
	aloneMm, otherGas = 12, 0.1
	// diaphragmMm is how far below the lung gas lies under the diaphragm.
	diaphragmMm = 20
)

// pocket is gas outside bowel.
type pocket struct {
	cells    []int32
	shape    shape
	location string
	lining   lining
	reason   string
}

// against is the part of the edge of a pocket that lies against something in a
// direction.
func (c *scene) against(edge []int32, d Vec, reach float64, holds func(Vec) bool) float64 {
	n := 0
	for _, i := range edge {
		p := c.place(int(i))
		for mm := c.grid.Size[0]; mm <= reach; mm += c.grid.Size[0] {
			if holds(trunk.Along(p, d, mm)) {
				n++
				break
			}
		}
	}
	return float64(n) / float64(max(1, len(edge)))
}

// looseGas finds the pockets of gas outside bowel, and counts the gas for which
// that cannot be said.
func (c *scene) looseGas(ctx context.Context) (out []pocket, unclear []pocket, err error) {
	set := make([]bool, len(c.what))
	for i, what := range c.what {
		set[i] = what == gas
	}
	for _, part := range c.grid.Components(set, int(math.Ceil(leastPocketMl*1000/c.grid.CellVolume()))) {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		p := pocket{cells: part}
		if c.withContent(part) {
			continue
		}
		edge := c.edgeCells(part)
		var profiles []profile
		for _, i := range edge {
			if one, ok := c.profileAt(i); ok {
				profiles = append(profiles, one)
			}
		}
		p.lining = newLining(len(edge), profiles)
		p.shape = c.shapeOf(part)
		if p.location, p.reason = c.locationOf(&p, edge); p.reason != "" {
			c.mark(part, loose)
			out = append(out, p)
		} else if p.lining.bare() && c.ml(len(part)) >= leastTraceMl/10 && !p.shape.flat() {
			unclear = append(unclear, p)
		}
	}
	return out, unclear, nil
}

// withContent reports whether fluid, stool or contrast agent lies beside gas.
func (c *scene) withContent(part []int32) bool {
	n := 0
	for _, i := range part {
		beside := false
		c.grid.Neighbours(int(i), func(j int) { beside = beside || c.what[j] > gas })
		if beside {
			n++
		}
	}
	return n >= 3
}

// locationOf says where a pocket outside bowel lies and why it is taken for one.
// The reason is empty for gas that may be in bowel.
func (c *scene) locationOf(p *pocket, edge []int32) (location, reason string) {
	bare := p.lining.bare()
	walled := !bare && p.lining.judged >= leastJudged
	flat := p.shape.flat()
	up := trunk.Along(Vec{}, c.down, -1)
	head := Vec{0, 0, 1}
	at, _ := c.spotOf(p.shape.centre)
	switch {
	case c.rim(p):
		return LocationBowelWall, "A thin layer of gas follows a lumen at an even distance, as gas inside its wall does."
	case bare && at.retroperitoneal() && c.alone(p):
		return LocationRetroperitoneal, "Gas lies behind the abdominal cavity, beside the vertebrae or behind the kidneys, without a wall around it."
	case walled || !flat:
		return "", ""
	case c.against(edge, head, diaphragmMm, func(q Vec) bool { return c.is(q) == lung }) >= againstShare:
		return LocationDiaphragm, "A flat pocket of gas without a visible wall lies under the diaphragm."
	case c.against(edge, up, liverNearMm, func(q Vec) bool { return c.isLiver(q) })+
		c.against(edge, c.down, liverNearMm, func(q Vec) bool { return c.isLiver(q) }) >= againstShare:
		return LocationLiver, "A flat pocket of gas without a visible wall lies against the liver."
	case c.against(edge, up, wallNearMm, func(q Vec) bool { inner, _, ok := c.ring.depth(q); return ok && inner <= 0 }) >= againstShare:
		return LocationWall, "A flat pocket of gas without a visible wall lies against the highest part of the wall of the abdomen, where free gas collects."
	case bare && c.alone(p):
		return LocationBetween, "A flat pocket of gas lies in the fat of the abdomen without a visible wall around it."
	}
	return "", ""
}

// alone reports whether there is hardly any other gas around a pocket. Bubbles in
// one stool lie close together, and stool can have the density of fat.
func (c *scene) alone(p *pocket) bool {
	around := c.patchOf(p.cells, int(aloneMm/c.grid.Size[0])+1)
	near := around.grid.Near(around.set, aloneMm)
	own := around.grid.Near(around.set, 2*c.grid.Size[0])
	n := 0
	for i, in := range near {
		if in && !own[i] && c.hu[around.outer(int32(i))] < bubbleHu { // #nosec G115 -- a cell of the patch
			n++
		}
	}
	return float64(n) <= otherGas*float64(len(p.cells))
}

func (c *scene) isLiver(p Vec) bool {
	i, ok := c.at(p)
	return ok && c.what[i] == organ && c.liver != nil && c.liver[i]
}

// rim reports whether gas is a thin layer along a lumen.
func (c *scene) rim(p *pocket) bool {
	if p.shape.deep > rimMm || p.shape.long < rimLongMm || p.shape.broad < rimMm*2 {
		return false
	}
	margin := int(rimNearMm/c.grid.Size[0]) + 2
	around := c.patchOf(p.cells, margin)
	inside := make([]bool, len(around.set))
	for i := range inside {
		inside[i] = !around.set[i] && (c.what[around.outer(int32(i))] >= gas || c.contentLike(int(around.outer(int32(i))))) // #nosec G115 -- a cell of the patch
	}
	inside = trunk.Open(&around.grid, inside, leastRadiusMm)
	from := around.grid.Distances(inside, false)
	var all []float64
	for _, i := range p.cells {
		all = append(all, math.Sqrt(float64(from[around.inner(i)])))
	}
	slices.Sort(all)
	low, high := quantile(all, 0.1), quantile(all, 0.9)
	return low > c.grid.Size[0] && high <= rimNearMm && high-low <= 2*rimEvenMm
}

// contentLike reports whether a cell and those beside it have in the mean the
// density of water, which is below that of a wall.
func (c *scene) contentLike(i int) bool {
	if c.what[i] != other {
		return false
	}
	sum, n := float64(c.hu[i]), 1.0
	c.grid.Neighbours(i, func(j int) { sum, n = sum+float64(c.hu[j]), n+1 })
	return sum/n >= -15 && sum/n <= contentPartHu*c.tones.soft
}

// contentPartHu is the part of the value of soft tissue up to which content
// reaches.
const contentPartHu = 0.6
