package closeup

import "math"

// NoiseHu is the spread of the values in even tissue between two values: that of
// the differences of neighbouring voxels in a slice, by their median so that
// borders do not count. It is 0 without such tissue.
func (v *View) NoiseHu(low, high float64) float64 {
	const most = 400
	var counts [most + 1]int
	total := 0
	columns := v.Part.Box.Columns.End - v.Part.Box.Columns.Start
	for i := 1; i < len(v.Part.Values); i++ {
		a, b := float64(v.Part.Values[i-1]), float64(v.Part.Values[i])
		if i%columns != 0 && min(a, b) >= low && max(a, b) <= high {
			counts[int(min(most, math.Abs(a-b)))]++
			total++
		}
	}
	seen := 0
	for difference, n := range counts {
		if seen += n; 2*seen > total {
			const medianOfNormal = 0.6745
			return (float64(difference) + 0.5) / medianOfNormal / math.Sqrt2
		}
	}
	return 0
}
