package locate

import (
	"cmp"
	"context"
	"slices"
)

// candidate is a region that may be the organ.
type candidate struct {
	// cells are those of the region in the window, seed the one it was grown
	// from.
	cells []int32
	seed  int
	// middle is its value in HU, tolerance how far its cells are from it at
	// most, core the radius in mm it was cut off its neighbours with.
	middle, tolerance, core float64
	shape                   shape
	checks                  []Check
	confidence              float64
	// leak stands for the one that is measured when it is not nil.
	leak *float64
}

const (
	// maxPlaces bounds the places a search begins at.
	maxPlaces = 40
	// After a candidate with clearConfidence only morePlaces are looked at, for
	// one that fits as well.
	clearConfidence = 0.8
	morePlaces      = 4
	// placeMm is how far from a place that was looked at the next one lies.
	placeMm = 10
)

// search begins at the places deepest inside soft tissue, one after the other,
// and returns the best candidate of each, best first. The candidates have no
// cell in common.
func (w *window) search(ctx context.Context) ([]*candidate, error) {
	depth := w.Distances(w.soft, true)
	open := slices.Clone(w.start)
	var found []*candidate
	for left := maxPlaces; left > 0; left-- {
		seed, deepest := -1, float32(w.spec.cores[0]*w.spec.cores[0])
		for i, in := range open {
			if in && depth[i] > deepest {
				seed, deepest = i, depth[i]
			}
		}
		if seed < 0 {
			break
		}
		c, err := w.bestAt(ctx, seed)
		if err != nil {
			return nil, err
		}
		w.around(seed, placeMm, func(i int) { open[i] = false })
		if c == nil {
			continue
		}
		for i, d := range w.Distances(w.SetOf(c.cells), false) {
			open[i] = open[i] && d > placeMm*placeMm
		}
		found = append(found, c)
		if c.confidence >= clearConfidence {
			left = min(left, morePlaces+1)
		}
	}
	slices.SortStableFunc(found, func(a, b *candidate) int { return cmp.Compare(b.confidence, a.confidence) })
	return found, nil
}

// bestAt grows regions from a place with every tolerance and radius and returns
// the one most like the organ, or the smallest when none is like it, nil when
// there is no region at all.
func (w *window) bestAt(ctx context.Context, seed int) (*candidate, error) {
	middle := w.meanAround(seed)
	if w.spec.values.score(middle) == 0 {
		return nil, nil
	}
	var best *candidate
	for _, tolerance := range w.spec.tolerances {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		band := w.band(middle, tolerance)
		inner := w.Distances(band, true)
		for _, core := range w.spec.cores {
			if !band[seed] || float64(inner[seed]) <= core*core {
				break // nor does a larger radius fit
			}
			c := w.cutOff(band, inner, seed, core)
			c.middle, c.tolerance = middle, tolerance
			if !w.tooLarge(c) {
				w.judge(c)
			}
			if best == nil || c.confidence > best.confidence ||
				best.confidence == 0 && c.confidence == 0 && len(c.cells) < len(best.cells) {
				best = c
			}
		}
	}
	return best, nil
}

func (w *window) tooLarge(c *candidate) bool {
	return float64(len(c.cells))*w.CellVolume()/1000 > w.spec.volumeMl.d
}

// cutOff keeps of the band what a ball with the radius core reaches from the
// seed without leaving it. inner is the distance to the border of the band.
func (w *window) cutOff(band []bool, inner []float32, seed int, core float64) *candidate {
	deep := make([]bool, len(band))
	for i, d := range inner {
		deep[i] = float64(d) > core*core
	}
	c := &candidate{seed: seed, core: core, cells: w.Component(deep, seed)}
	if w.tooLarge(c) {
		return c
	}
	region, reach := make([]bool, len(band)), (core+1)*(core+1)
	for i, d := range w.Distances(w.SetOf(c.cells), false) {
		region[i] = band[i] && float64(d) <= reach
	}
	c.cells = w.Component(region, seed)
	return c
}
