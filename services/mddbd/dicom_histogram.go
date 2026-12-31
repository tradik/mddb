package main

import (
	"math"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// The histogram of a measurement. Values are counted in one fine bin per
// possible stored value, which makes the percentiles exact for a series with
// one rescale; the answer gets the counts in at most dicomHistogramBins bins.

const (
	// dicomFineBins has a bin for every 16-bit value.
	dicomFineBins = math.MaxUint16 + 1
	// dicomHistogramBins bounds the histogram of an answer, which an AI client
	// reads as text.
	dicomHistogramBins = 256
	// dicomMaxMagnitude bounds rescaled values, so that the sum of their
	// squares stays a finite number.
	dicomMaxMagnitude = 1e100
)

// dicomBins are the fine bins: bin i holds the values around low + i·width.
type dicomBins struct {
	low, width float64
}

// measureBins lays the fine bins over every value the selected slices can
// have. Slices with one slope and intercept get bins as wide as the slope.
func (d *dicomSeries) measureBins(selected dicomRange) dicomBins {
	from, to := 0.0, float64(math.MaxUint16)
	if d.manifest.Signed {
		from, to = math.MinInt16, math.MaxInt16
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, slice := range d.manifest.Slices[selected.Start:selected.End] {
		a, b := from*slice.RescaleSlope+slice.RescaleIntercept, to*slice.RescaleSlope+slice.RescaleIntercept
		low, high = min(low, a, b), max(high, a, b)
	}
	return dicomBins{low: low, width: (high - low) / (dicomFineBins - 1)}
}

// usable reports whether statistics of the values are finite numbers.
func (b dicomBins) usable() bool {
	return math.Abs(b.low) <= dicomMaxMagnitude && b.width <= dicomMaxMagnitude/dicomFineBins
}

// span is the range of the fine bins. It starts half a bin below the first
// value, so that a rounding error does not move a value into another bin.
func (b dicomBins) span() dicom.Interval {
	low := b.low - b.width/2
	return dicom.Interval{Low: low, High: low + dicomFineBins*b.width}
}

// statistics describes a summary that was counted in b, nil for no values.
func (b dicomBins) statistics(s dicom.Summary) *dicomStatistics {
	if s.Count == 0 {
		return nil
	}
	at := func(percent int64) float64 {
		value := b.low + float64(rankedBin(s.Histogram, (s.Count*percent+99)/100))*b.width
		return min(max(value, s.Min), s.Max)
	}
	return &dicomStatistics{
		Statistics: volume.Statistics{Min: s.Min, Max: s.Max, Mean: s.Mean, StdDev: s.StdDev, Histogram: b.coarse(s)},
		Percentiles: dicomPercentiles{
			P1: at(1), P5: at(5), P25: at(25), P50: at(50), P75: at(75), P95: at(95), P99: at(99),
		},
	}
}

// rankedBin is the bin of the value with a rank, counted from 1 for the lowest.
func rankedBin(counts []int64, rank int64) int {
	bin := 0
	for seen := counts[0]; seen < rank; seen += counts[bin] {
		bin++
	}
	return bin
}

// coarse joins the fine bins from the lowest value to the highest into equal
// ones. A bin of the result includes its lower end and not its upper end.
func (b dicomBins) coarse(s dicom.Summary) *volume.Histogram {
	first, last := rankedBin(s.Histogram, 1), rankedBin(s.Histogram, s.Count)
	joined := (last-first)/dicomHistogramBins + 1
	counts := make([]int64, (last-first)/joined+1)
	for i := first; i <= last; i++ {
		counts[(i-first)/joined] += s.Histogram[i]
	}
	width := float64(joined) * b.width
	return &volume.Histogram{Low: s.Min, High: s.Min + float64(len(counts))*width, BinWidth: width, Counts: counts}
}
