package main

import (
	"math"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

// Counting from the histogram stored with a series, which saves reading its
// slices. It answers only when its bins give the exact count.

// countsFromHistogram counts the ranges from the stored histogram, nil unless
// every count is exact.
func countsFromHistogram(m *volume.Manifest, ranges []imgcompare.Interval) []int64 {
	if m.Statistics == nil || m.Statistics.Histogram == nil {
		return nil
	}
	first := m.Slices[0]
	if !sameRescale(m.Slices) {
		return nil // the bins are laid over rounded values
	}
	h := comparedHistogram{Statistics: m.Statistics, whole: isWhole(first.RescaleSlope) && isWhole(first.RescaleIntercept)}
	for _, n := range h.Histogram.Counts {
		h.total += n
	}
	if h.Min < h.Histogram.Low || h.Max > h.Histogram.High {
		return nil // values outside the bins are not counted
	}
	voxels := int64(m.Rows) * int64(m.Cols) * int64(len(m.Slices))
	if h.total != voxels && (m.PaddingValue == nil || h.total > voxels) {
		return nil // only padding may be missing
	}
	counts := make([]int64, len(ranges))
	for i, r := range ranges {
		below, okMin := h.below(r.Min)
		upTo, okMax := h.below(r.Max)
		if !okMin || !okMax {
			return nil
		}
		counts[i] = upTo - below
	}
	return counts
}

// sameRescale reports whether all slices turn stored values into HU the same way.
func sameRescale(slices []volume.Slice) bool {
	for _, slice := range slices[1:] {
		if slice.RescaleSlope != slices[0].RescaleSlope || slice.RescaleIntercept != slices[0].RescaleIntercept {
			return false
		}
	}
	return true
}

func isWhole(v float64) bool { return v == math.Trunc(v) }

// comparedHistogram answers how many values lie below a bound.
type comparedHistogram struct {
	*volume.Statistics

	total int64
	// whole is set when all values are whole numbers.
	whole bool
}

// below counts the values below bound, false when the bins do not tell.
func (h comparedHistogram) below(bound float64) (int64, bool) {
	if h.whole {
		bound = math.Ceil(bound) // no value lies between
	}
	if bound <= h.Min {
		return 0, true
	}
	if bound > h.Max {
		return h.total, true
	}
	bin := math.Floor((bound - h.Histogram.Low) / h.Histogram.BinWidth)
	if !h.startsBin(bound, bin) {
		return 0, false
	}
	var n int64
	for _, count := range h.Histogram.Counts[:int(bin)] {
		n += count
	}
	return n, true
}

// startsBin reports whether bin starts exactly at bound, also in the rounded
// arithmetic a value was put into its bin with, or just below it, where no
// whole number lies between. The last bin includes the end of the range, so
// that end starts none.
func (h comparedHistogram) startsBin(bound, bin float64) bool {
	const rounding = 1e-6
	g := h.Histogram
	bins := float64(len(g.Counts))
	edge := g.Low + bin*g.BinWidth
	if h.whole && bin < bins && edge > bound-1+rounding && edge < bound-rounding {
		return true
	}
	return bin < bins && edge == bound && math.Floor((bound-g.Low)/(g.High-g.Low)*bins) == bin
}
