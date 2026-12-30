package imgcompare

import (
	"math"
	"slices"
)

const (
	// maxMagnitude and minMagnitude bound the numbers used. Inside them no
	// difference, ratio or score built here can overflow, so no result is ever
	// infinite or NaN.
	maxMagnitude = 1e150
	minMagnitude = 1e-150

	// zScale makes the median absolute deviation comparable to a standard
	// deviation (Iglewicz and Hoaglin).
	zScale = 0.6745
)

// usable returns v for calculation. NaN, infinities and magnitudes above 1e150
// are refused; magnitudes below 1e-150 become 0.
func usable(v float64) (float64, bool) {
	switch size := math.Abs(v); {
	case math.IsNaN(v) || size > maxMagnitude:
		return 0, false
	case size < minMagnitude:
		return 0, true
	}
	return v, true
}

// sortedUsable returns the usable values in ascending order, leaving the input
// untouched.
func sortedUsable(values []float64) []float64 {
	out := make([]float64, 0, len(values))
	for _, v := range values {
		if clean, ok := usable(v); ok {
			out = append(out, clean)
		}
	}
	slices.Sort(out)
	return out
}

// Percentile returns the p-th percentile (0 to 100, clamped) by linear
// interpolation between the two closest ranks: position p/100·(n−1) in the
// sorted values, the default rule of R (type 7) and NumPy. Unusable values are
// skipped. It reports false when no value is left or p is NaN.
func Percentile(values []float64, p float64) (float64, bool) {
	sorted := sortedUsable(values)
	if len(sorted) == 0 || math.IsNaN(p) {
		return 0, false
	}
	position := min(max(p, 0), 100) / 100 * float64(len(sorted)-1)
	low := int(position)
	high := min(low+1, len(sorted)-1)
	return sorted[low] + (position-float64(low))*(sorted[high]-sorted[low]), true
}

// Median returns the middle value, or the mean of the two middle values.
// Unusable values are skipped. It reports false when no value is left.
func Median(values []float64) (float64, bool) {
	return Percentile(values, 50)
}

// MAD returns the median absolute deviation from the median, unscaled.
// Unusable values are skipped. It reports false when no value is left.
func MAD(values []float64) (float64, bool) {
	sorted := sortedUsable(values)
	median, ok := Median(sorted)
	if !ok {
		return 0, false
	}
	for i, v := range sorted {
		sorted[i] = math.Abs(v - median)
	}
	return Median(sorted)
}

// ModifiedZ returns 0.6745·(x − median)/mad. It reports false when an input is
// unusable or mad is not above 0; apply a floor to mad first.
func ModifiedZ(x, median, mad float64) (float64, bool) {
	value, valueOK := usable(x)
	middle, middleOK := usable(median)
	spread, spreadOK := usable(mad)
	if !valueOK || !middleOK || !spreadOK || spread <= 0 {
		return 0, false
	}
	return zScale * (value - middle) / spread, true
}

// percentChange returns the change from reference to value in percent of
// |reference|. It reports false for a zero reference.
func percentChange(reference, value float64) (float64, bool) {
	if reference == 0 {
		return 0, false
	}
	return 100 * (value - reference) / math.Abs(reference), true
}

// exceeds reports value > limit, ignoring binary rounding: 0.7 to 0.77 is
// 10 %, not more than 10 %.
func exceeds(value, limit float64) bool {
	return value > limit*(1+1e-9)
}
