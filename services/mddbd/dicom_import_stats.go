package main

import (
	"context"
	"math"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// The statistics stored with a series. The histogram has bins one rescaled
// unit wide, with whole numbers as their edges, whenever the values fit
// dicomStoredBins of them: the count of an interval with whole bounds can then
// be read from it without the pixels.

const (
	// dicomStoredBins is the most bins the manifest takes.
	dicomStoredBins = 4096
	// dicomMaxExact bounds the values for which counting in units is exact.
	dicomMaxExact = 1 << 40
)

// dicomVolumeStatistics computes the statistics of the rescaled values of a
// whole stored series, reading one slice at a time. Padding is left out; a
// series of nothing else has no statistics.
func dicomVolumeStatistics(ctx context.Context, r *volumeReader) (*volume.Statistics, error) {
	m := &r.manifest
	series := &dicomSeries{manifest: m, reader: r}
	bins := series.measureBins(dicomRange{End: len(m.Slices)})
	// Unit bins over every value the slices can hold, if there are enough.
	fine := dicomBins{low: math.Floor(bins.low), width: 1}
	exact := math.Abs(fine.low) <= dicomMaxExact && bins.low+(dicomFineBins-1)*bins.width < fine.low+dicomFineBins
	first := &fine
	if !exact {
		first = nil // only the lowest and the highest value are needed
	}
	summary, err := series.summarizeAll(ctx, first)
	if err != nil || summary.Count == 0 {
		return nil, err
	}
	st := &volume.Statistics{Min: summary.Min, Max: summary.Max, Mean: summary.Mean, StdDev: summary.StdDev}
	if max(math.Abs(st.Min), math.Abs(st.Max)) > dicomMaxExact {
		return st, nil
	}
	stored := storedBins(st.Min, st.Max)
	if !exact {
		if summary, err = series.summarizeAll(ctx, &stored); err != nil {
			return nil, err
		}
		fine = stored
	}
	st.Histogram = stored.join(summary.Histogram, fine, st.Max)
	return st, nil
}

// summarizeAll measures every slice, counting the values in bins; nil counts
// none, which works for values of any size and any closeness. A bin starts
// at its value, not half a bin below it as in dicomBins.span: in bins of one
// unit a value belongs to the unit it lies in.
func (d *dicomSeries) summarizeAll(ctx context.Context, bins *dicomBins) (dicom.Summary, error) {
	var opts dicom.SummaryOptions
	if bins != nil {
		opts.Bins = dicomFineBins
		opts.HistogramRange = dicom.Interval{Low: bins.low, High: bins.low + dicomFineBins*bins.width}
	}
	summarizer, err := dicom.NewSummarizer(opts, dicom.Measure{})
	if err != nil {
		return dicom.Summary{}, err
	}
	return d.summarizePart(ctx, summarizer, dicomSeriesPart{
		slices: dicomRange{End: len(d.manifest.Slices)}, rows: dicomRange{End: d.manifest.Rows}, columns: dicomRange{End: d.manifest.Cols},
	})
}

// storedBins are the bins of the stored histogram for values from lowest to
// highest: one unit wide, or, when those are too many, as many whole units as
// it takes, starting at a multiple of the width.
func storedBins(lowest, highest float64) dicomBins {
	units, width := math.Floor(highest)-math.Floor(lowest)+1, 1.0
	if units > dicomStoredBins {
		// One bin is spared for the units added by starting at a multiple.
		width = math.Ceil(units / (dicomStoredBins - 1))
	}
	return dicomBins{low: math.Floor(lowest/width) * width, width: width}
}

// join adds up counts made in fine, whose bins lie within those of b, up to
// the bin that holds highest. Their edges are whole numbers, which counting
// from the stored histogram needs; coarse, for an answer, starts at the lowest
// value instead. A value within a rounding error of an edge may have been
// counted on its other side, for the highest one bin too far: it stays in the
// last bin.
func (b dicomBins) join(counts []int64, fine dicomBins, highest float64) *volume.Histogram {
	h := &volume.Histogram{Low: b.low, BinWidth: b.width, Counts: make([]int64, int((highest-b.low)/b.width)+1)}
	for i, n := range counts {
		if n > 0 {
			bin := int((fine.low + float64(i)*fine.width - b.low) / b.width)
			h.Counts[min(max(bin, 0), len(h.Counts)-1)] += n
		}
	}
	h.High = h.Low + h.BinWidth*float64(len(h.Counts))
	return h
}
