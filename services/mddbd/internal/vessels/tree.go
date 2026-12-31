package vessels

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
)

// tree is a system while it is being followed.
type tree struct {
	work     *work
	system   string
	scale    scale
	trunkSet []bool
	blocked  []uint8
	set      []bool // the cells of blood, filling defects included
	defects  [][]int32
	inDefect []bool
	forest   *forest
	courses  []course
	rejected int
	segments []seg
	nodes    []Node
	// offset is 1 when the answer has the trunk as segment 0, else 0.
	offset int
	// touching: a vessel of another system touches one of this.
	touching bool
}

// grow follows a system from its trunk.
func (w *work) grow(ctx context.Context, p *plan) (*tree, error) {
	system, blood, level, trunkSet := p.system, p.blood, p.level, p.trunk
	t := &tree{
		work: w, system: system, trunkSet: trunkSet,
		scale:   scale{blood: blood, level: level, calcium: w.calciumFrom(blood), soft: w.soft},
		blocked: w.obstacles(blood, level, trunkSet),
	}
	var err error
	if t.set, err = w.candidates(ctx, blood, level, t.blocked, trunkSet); err != nil {
		return nil, err
	}
	if p.others != nil {
		if err := t.separate(ctx, p.others); err != nil {
			return nil, err
		}
	}
	t.fillDefects(level)
	t.forest = newForest(w.lattice, t.set)
	if err := t.forest.follow(ctx, t.forest.contacts(trunkSet), -1, 0, 0); err != nil {
		return nil, err
	}
	if err := t.measure(ctx, 0); err != nil {
		return nil, err
	}
	return t, t.bridge(ctx)
}

const (
	// bridgeRounds is how many gaps in a row are bridged.
	bridgeRounds = 3
	// A vessel behind a gap lies within this angle (cosine) of the direction of
	// the one before it, and is this part as wide or more.
	bridgeAhead, bridgeWide = 0.8, 0.5
)

// bridge looks beyond ends at full calibre for a vessel that goes on after a part
// without contrast agent.
func (t *tree) bridge(ctx context.Context) error {
	first := 0
	for range bridgeRounds {
		count := len(t.courses)
		for i := first; i < count; i++ {
			c := &t.courses[i]
			if c.dead || c.tail() < t.work.smallest || t.beside(c) != "" {
				continue
			}
			root, gap := t.ahead(c)
			if root < 0 {
				continue
			}
			if err := t.forest.follow(ctx, []int32{root}, i, 0, gap); err != nil {
				return err
			}
			if err := t.measure(ctx, len(t.courses)); err != nil {
				return err
			}
		}
		if first = count; len(t.courses) == count {
			break
		}
	}
	return nil
}

// ahead is the nearest cell of blood beyond an end that no course has reached,
// -1 without one.
func (t *tree) ahead(c *course) (root int32, gap float64) {
	l := t.work.lattice
	last := &c.stations[len(c.stations)-1]
	from := &c.stations[max(0, len(c.stations)-5)]
	way := unit(trunk.Minus(last.at, from.at))
	root, gap = -1, math.Inf(1)
	l.ball(last.at, t.work.opts.MaxGapMm, func(i int, d2 float64) {
		if d := math.Sqrt(d2); t.set[i] && !t.forest.covered[i] && d < gap && d > 0 {
			if trunk.Dot(unit(trunk.Minus(l.middle(i), last.at)), way) >= bridgeAhead {
				root, gap = int32(i), d // #nosec G115 -- far fewer cells than 2^31
			}
		}
	})
	if root < 0 {
		return -1, 0
	}
	// The surface has a radius of one cell everywhere. The vessel is as wide as it
	// is a little farther in.
	widest := 0.0
	l.ball(l.middle(int(root)), 6, func(i int, _ float64) {
		if t.set[i] && !t.forest.covered[i] {
			widest = max(widest, t.forest.radius(int32(i))) // #nosec G115 -- as above
		}
	})
	if 2*widest < bridgeWide*c.tail() {
		return -1, 0
	}
	return root, max(0, gap-l.Size[0])
}

// tail is the usual diameter of the last 12 mm of a course, its very end left
// out.
func (c *course) tail() float64 {
	var values []float64
	n := len(c.stations)
	for i := max(0, n-6); i < max(1, n-1); i++ {
		values = append(values, c.stations[i].equivalent)
	}
	return quantile(values, 0.5)
}

// beside names what lies at the end of a course and can hide where it goes on:
// one of the End constants, or empty.
func (t *tree) beside(c *course) string {
	l, last := t.work.lattice, c.stations[len(c.stations)-1].at
	first, end := l.first, l.last()
	for axis := range last {
		if last[axis]-first[axis] < 3*l.Size[axis] || end[axis]-last[axis] < 3*l.Size[axis] {
			return EndLeftScan
		}
	}
	for _, organ := range t.work.organSets() {
		if l.touches(organ.set, last, organMm) {
			return EndOrgan
		}
	}
	counts := map[uint8]int{}
	l.ball(last, 5, func(i int, _ float64) { counts[t.blocked[i]]++ })
	switch {
	case counts[isBone] == 0 && counts[isDense] == 0:
		return ""
	case counts[isBone] >= counts[isDense]:
		return EndBone
	}
	return EndOther
}

// organMm is how near to the mask of an organ a vessel has to come to reach it.
const organMm = 6

// finish says how a course ends.
func (t *tree) finish(c *course) string {
	if why := t.beside(c); why != "" {
		return why
	}
	tail := c.tail()
	var before []float64
	for i := range c.stations {
		if back := c.stations[len(c.stations)-1].dist - c.stations[i].dist; back > 10 && back < 40 {
			before = append(before, c.stations[i].equivalent)
		}
	}
	if tail < t.work.smallest || tail < 0.75*quantile(before, 0.5) {
		return EndTapered
	}
	last := &c.stations[len(c.stations)-1]
	way := unit(trunk.Minus(last.at, c.stations[max(0, len(c.stations)-4)].at))
	if t.bloodAhead(last, way) {
		return EndUnclear
	}
	if t.inTissue(last.at, last.grid) {
		return EndUnclear
	}
	return EndStop
}

// bloodAhead reports whether there is something with contrast agent beyond an end,
// straight on or to the side.
func (t *tree) bloodAhead(last *station, way Vec) bool {
	least := min(t.scale.level, (t.scale.blood+t.scale.soft)/2)
	for _, d := range append([]Vec{way}, sphere...) {
		if trunk.Dot(d, way) < 0 {
			continue
		}
		for mm := last.grid + 3.0; mm <= last.grid+8; mm++ {
			if t.work.lattice.mean(trunk.Along(last.at, d, mm), max(last.grid/2, stopMeanMm)) >= least {
				return true
			}
		}
	}
	return false
}

// stopMeanMm is the least radius over which the density beyond an end is averaged,
// so that noise neither hides a vessel nor makes one.
const stopMeanMm = 2.0

const (
	// A vessel that ends with tissue in more than this part of its surroundings, so
	// many mm beyond its wall, has entered an organ without a mask.
	tissuePart, tissueMm = 0.7, 7
)

func (t *tree) inTissue(p Vec, radius float64) bool {
	tissue, all := 0, 0
	t.work.lattice.ball(p, radius+tissueMm, func(i int, d2 float64) {
		if d2 > (radius+2)*(radius+2) {
			if all++; float64(t.work.lattice.values[i]) > t.work.soft-60 {
				tissue++
			}
		}
	})
	return float64(tissue) > tissuePart*float64(all)
}
