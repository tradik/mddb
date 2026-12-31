package bowel

import (
	"math"
	"slices"
)

const (
	// fatFromMm and fatToMm enclose the fat around a lumen that is looked at. Closer
	// lies the wall.
	fatFromMm, fatToMm = 5, 14
	// farFatMm is how far from any lumen the fat to compare with lies.
	farFatMm = 20
	// clearFatLow and clearFatHigh are the values of fat with some fluid in it.
	clearFatLow, clearFatHigh = -160, -20
	// leastFatCells make a median.
	leastFatCells = 300
	// fatRun is the length in sections over which it is taken.
	fatRun = 8
	// densityAccuracyHu is a working assumption for how even the values of a scanner
	// are over the abdomen.
	densityAccuracyHu = 5
)

// surrounding are values of fat. Their median counts, because cells that hold a
// part of a vessel or a wall raise the mean.
type surrounding []float64

func (s surrounding) usual() float64 { return median(slices.Clone(s)) }

// noise is the standard error of the median. Neighbouring cells share their
// noise, so only some count.
func (s surrounding) noise() float64 {
	const shared = 8
	if len(s) == 0 {
		return 0
	}
	all := slices.Clone(s)
	const quartiles = 1.35 // widths of a normal distribution between its quartiles
	width := (quantile(all, 0.75) - quantile(all, 0.25)) / quartiles
	return 1.25 * width / math.Sqrt(math.Max(1, float64(len(s))/shared))
}

// clearFat reports whether a cell and those beside it are fat, with or without
// some fluid, and hold no part of a wall or a vessel.
func (c *scene) clearFat(i int) bool {
	fat := func(j int) bool {
		return c.what[j] == other && c.hu[j] >= clearFatLow && c.hu[j] <= clearFatHigh
	}
	all := fat(i)
	if all {
		c.grid.Neighbours(i, func(j int) { all = all && fat(j) })
	}
	return all
}

// crowded are the sections with other lumen close by. Bubbles there often lie in
// the same stool, which can have about the density of fat, and other loops bring
// fat with a density of its own.
func (c *scene) crowded(all []*traced, owner []int16) [][]bool {
	out := make([][]bool, len(all))
	for n, t := range all {
		out[n] = make([]bool, len(t.sections))
	}
	for i, what := range c.what {
		if !lumen(what) {
			continue
		}
		p := c.place(i)
		for n, t := range all {
			if at := int(owner[i]) - 1; at >= 0 && all[at].part == t.part {
				continue
			}
			for k := range t.sections {
				s := &t.sections[k]
				reach := s.widest/2 + fatToMm
				out[n][k] = out[n][k] || squared(&s.centre, &p) <= reach*reach
			}
		}
	}
	return out
}

// fatAround measures the fat around every section, and that far from any lumen.
func (c *scene) fatAround(all []*traced, owner []int16) (around [][]surrounding, elsewhere surrounding) {
	set := make([]bool, len(c.what))
	for i, what := range c.what {
		set[i] = lumen(what)
	}
	for _, t := range all {
		around = append(around, make([]surrounding, len(t.sections)))
	}
	crowded := c.crowded(all, owner)
	for i, square := range c.grid.Distances(set, false) {
		mm := math.Sqrt(float64(square))
		if mm < fatFromMm || mm > fatToMm && mm < farFatMm || !c.clearFat(i) {
			continue
		}
		p := c.place(i)
		if inner, _, _ := c.ring.depth(p); inner < fatFromMm {
			continue
		}
		if mm >= farFatMm {
			elsewhere = append(elsewhere, float64(c.hu[i]))
		} else if len(all) > 0 {
			of, at := nearest(all, p)
			if !crowded[of][at] {
				around[of][at] = append(around[of][at], float64(c.hu[i]))
			}
		}
	}
	return around, elsewhere
}

// densest is the stretch of a segment with the densest fat around it.
func densest(sections []surrounding) (at int, most surrounding, ok bool) {
	highest := 0.0
	for from := 0; from == 0 || from+fatRun <= len(sections); from++ {
		var sum surrounding
		for i := from; i < min(len(sections), from+fatRun); i++ {
			sum = append(sum, sections[i]...)
		}
		if hu := sum.usual(); len(sum) >= leastFatCells && (!ok || hu > highest) {
			at, most, highest, ok = min(len(sections)-1, from+fatRun/2), sum, hu, true
		}
	}
	return at, most, ok
}
