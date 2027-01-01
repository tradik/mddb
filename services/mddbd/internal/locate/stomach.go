package locate

import (
	"math"
	"slices"
)

// The stomach holds gas, fluid and food in any mixture. Its gas gets the value of
// what lies around it, so that the search sees one filled sac.

const (
	gasMax = -150
	// gasRimMm is how thick the layer between gas and content is in averaged
	// cells, contentMm how far from the gas the content is looked at.
	gasRimMm, contentMm = 3, 8
	// partConfidence is the least confidence of a part of the organ.
	partConfidence = 0.5
)

// fillGas gives the gas in the window, other than that of the lungs, the value of
// the soft tissue and content next to it.
func (w *window) fillGas() {
	gas := make([]bool, len(w.values))
	w.filled = make([]bool, len(w.values))
	for i, v := range w.values {
		x, y, z := w.placeInGrid(i)
		at := w.whole.Index(x, y, z)
		gas[i] = v < gasMax && w.marks.body[at] && !w.marks.lung[at]
	}
	for _, part := range w.Components(gas, 1) {
		near := map[int]bool{}
		for _, cell := range part {
			w.around(int(cell), gasRimMm, func(i int) { near[i] = true })
		}
		beside := w.contentBeside(near)
		if len(beside) == 0 {
			continue
		}
		slices.Sort(beside)
		for i := range near {
			if x, y, z := w.placeInGrid(i); !w.marks.lung[w.whole.Index(x, y, z)] && !w.soft[i] {
				w.values[i], w.soft[i], w.filled[i] = beside[len(beside)/2], true, true
			}
		}
	}
}

// contentBeside are the values of the soft cells around some gas and its rim, in no
// order.
func (w *window) contentBeside(near map[int]bool) []int16 {
	var beside []int16
	for i := range near {
		w.around(i, contentMm-gasRimMm, func(j int) {
			if w.soft[j] && !near[j] {
				beside = append(beside, w.values[j])
			}
		})
	}
	return beside
}

// unite makes one candidate of those that are like the organ and touch or overlap each other.
func (w *window) unite(candidates []*candidate) []*candidate {
	if len(candidates) == 0 || candidates[0].confidence < partConfidence {
		return candidates
	}
	whole, rest := candidates[0], []*candidate{}
	set := w.SetOf(whole.cells)
	// Each part has its own density, so the mean of how much each of them borders
	// on the same tissue stands for the whole.
	all := float64(len(whole.cells))
	leak := all * whole.shape.leak
	for _, c := range candidates[1:] {
		if c.confidence < partConfidence || !w.touches(set, c) {
			rest = append(rest, c)
			continue
		}
		for _, i := range c.cells {
			set[i] = true
		}
		n := float64(len(c.cells))
		leak, all = leak+n*c.shape.leak, all+n
	}
	low, high := math.Inf(1), math.Inf(-1)
	for i, in := range set {
		if in {
			low, high = min(low, float64(w.values[i])), max(high, float64(w.values[i]))
		}
	}
	united := &candidate{seed: whole.seed, core: whole.core, middle: (low + high) / 2, tolerance: (high - low) / 2, leak: new(leak / all), cells: w.Component(set, whole.seed)}
	w.judge(united)
	return append([]*candidate{united}, rest...)
}

func (w *window) touches(set []bool, c *candidate) bool {
	for _, i := range c.cells {
		found := set[i]
		w.Neighbours(int(i), func(j int) { found = found || set[j] })
		if found {
			return true
		}
	}
	return false
}
