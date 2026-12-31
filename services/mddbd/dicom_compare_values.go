package main

import (
	"context"
	"math"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

// The values a comparison is made of: how many voxels of a series lie in each
// interval. The stored histogram answers when its bins give the exact count;
// otherwise the slices are read.

// dicomMaxComparedVoxels bounds what one comparison decodes: 4 GiB of stored
// values, a few seconds of work. Series counted from their histogram are free.
const dicomMaxComparedVoxels int64 = 2 << 30

// dicomCountRanges are the ranges to count, each min <= value < max.
type dicomCountRanges struct {
	// intervals are the bounds as the answer names them.
	intervals []imgcompare.Interval
	// ranges holds one per interval and, last, the reference that fractions
	// are taken of.
	ranges []imgcompare.Interval
}

// newDicomCountRanges prepares the requested intervals, or the default ones,
// of which the last includes its max. See dicomSeries.measureIntervals for the
// opposite rule of package dicom.
func newDicomCountRanges(requested []imgcompare.Interval) dicomCountRanges {
	r := dicomCountRanges{intervals: requested}
	if len(requested) == 0 {
		r.intervals = imgcompare.DefaultIntervals()
	}
	r.ranges = append(r.ranges, r.intervals...)
	if last := len(r.ranges) - 1; len(requested) == 0 {
		r.ranges[last].Max = math.Nextafter(r.ranges[last].Max, math.Inf(1))
	}
	r.ranges = append(r.ranges, imgcompare.Interval{Min: imgcompare.DefaultReferenceMin, Max: math.Inf(1)})
	return r
}

// comparedVolume is a series opened for counting.
type comparedVolume struct {
	*dicomCompared

	reader *volumeReader
	part   dicomSeriesPart
	// counts is nil while the slices have to be read.
	counts []int64
}

// measureDicomSeries fills in the measurements of the series whose values can
// be compared. The amount of work is checked before any slice is read.
func (s *Server) measureDicomSeries(ctx context.Context, collection string, series []*dicomCompared, ranges dicomCountRanges) error {
	var measured []*comparedVolume
	var voxels int64
	for _, c := range series {
		if !c.hasValues() {
			continue
		}
		m, err := s.openMeasured(collection, c)
		if err != nil {
			return err
		}
		if !c.hasValues() {
			continue
		}
		if c.region == nil {
			m.counts = countsFromHistogram(&m.reader.manifest, ranges.ranges)
		}
		if m.counts == nil {
			// A slice is decoded as a whole, whatever the box.
			voxels += int64(m.part.slices.End-m.part.slices.Start) * int64(m.reader.manifest.Rows) * int64(m.reader.manifest.Cols)
		}
		measured = append(measured, m)
	}
	if err := checkComparedVoxels(voxels); err != nil {
		return err
	}
	for _, m := range measured {
		if m.counts == nil {
			counted, err := s.countCompared(ctx, m, ranges.ranges)
			if err != nil {
				return err
			}
			m.counts = counted.ranges
		}
		m.point.Measurements = ranges.measurements(m.counts, derefFloat64(dicomVoxelVolume(&m.reader.manifest), -1))
	}
	return nil
}

// checkComparedVoxels refuses a comparison that decodes too much.
func checkComparedVoxels(voxels int64) error {
	if voxels > dicomMaxComparedVoxels {
		return dicomInvalid("this comparison reads %d voxels, more than the limit of %d: compare fewer series, or fewer slices with regions",
			voxels, dicomMaxComparedVoxels)
	}
	return nil
}

// countCompared counts the values of an opened series and makes sure that they
// all come from the same import.
func (s *Server) countCompared(ctx context.Context, m *comparedVolume, ranges []imgcompare.Interval) (*dicomCounted, error) {
	counted, err := m.countSlices(ctx, ranges)
	if err == nil {
		err = s.checkUnchanged(m.reader)
	}
	if err != nil {
		return nil, dicomPixelError(m.entry, err)
	}
	return counted, nil
}

// openMeasured opens the pixels of a series and brings its technical data in
// line with them and with the region.
func (s *Server) openMeasured(collection string, c *dicomCompared) (*comparedVolume, error) {
	reader, err := s.openVolume(collection, c.doc.ID)
	if err != nil {
		return nil, dicomPixelError(c.entry, err)
	}
	var region dicomRegion
	if c.region != nil {
		region = *c.region
	}
	part, err := newDicomSeriesPart(&reader.manifest, region.Slices, region.Box)
	if err != nil {
		return nil, dicomEntryError(c.entry, err)
	}
	// The metadata may have been written by a caller; the manifest knows which
	// slices are there and whether their values are HU.
	c.point.Calibrated = calibratedVolume(&reader.manifest)
	c.point.GeometryIssues = append(c.point.GeometryIssues, reader.manifest.GeometryIssues...)
	c.point.CoverageMm *= float64(part.slices.End-part.slices.Start) / float64(len(reader.manifest.Slices))
	return &comparedVolume{dicomCompared: c, reader: reader, part: part}, nil
}

// checkUnchanged returns errVolumeChanged when an import has replaced slices
// since reader was opened. Unlike readDicomSeries it looks at the pixels only,
// and the comparison is refused, not repeated.
func (s *Server) checkUnchanged(reader *volumeReader) error {
	now, err := s.openVolume(reader.ref.collection, reader.ref.docID)
	if err != nil {
		return err
	}
	return checkSameSlices(&reader.manifest, &now.manifest)
}

// measurements pairs the counts with the intervals. A negative volume means
// "not measured" to package imgcompare.
func (r dicomCountRanges) measurements(counts []int64, voxelMm3 float64) imgcompare.Measurements {
	m := imgcompare.Measurements{ReferenceVoxels: counts[len(r.intervals)]}
	for i, interval := range r.intervals {
		mm3 := voxelMm3
		if voxelMm3 > 0 {
			mm3 *= float64(counts[i])
		}
		m.Intervals = append(m.Intervals, imgcompare.IntervalMeasurement{Interval: interval, Voxels: counts[i], VolumeMm3: mm3})
	}
	return m
}

// dicomCounted is what the slices of a series hold: the values per range, and
// the number and the sum of all of them, padding left out.
type dicomCounted struct {
	ranges []int64
	voxels int64
	sum    float64
}

// dicomStoredCounts counts stored 16-bit patterns that share a rescale.
type dicomStoredCounts struct {
	patterns         [1 << 16]int64
	slope, intercept float64
}

// countSlices reads the part of the series and counts its values.
func (m *comparedVolume) countSlices(ctx context.Context, ranges []imgcompare.Interval) (*dicomCounted, error) {
	manifest := &m.reader.manifest
	counts := &dicomCounted{ranges: make([]int64, len(ranges))}
	stored := &dicomStoredCounts{}
	var values []uint16
	read := m.part.readSlices()
	for i := read.Start; i < read.End; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var err error
		if values, err = m.reader.readSlice(i, values); err != nil {
			return nil, err
		}
		slice := &manifest.Slices[i]
		if slice.RescaleSlope != stored.slope || slice.RescaleIntercept != stored.intercept {
			stored.addTo(counts, ranges, manifest)
			clear(stored.patterns[:])
			stored.slope, stored.intercept = slice.RescaleSlope, slice.RescaleIntercept
		}
		for _, run := range m.part.runs(i) {
			line := values[run.Row*manifest.Cols:]
			for _, v := range line[run.Start:run.End] {
				stored.patterns[v]++
			}
		}
	}
	stored.addTo(counts, ranges, manifest)
	return counts, nil
}

// addTo adds the counted values to the ranges they lie in. Pixels marked as
// lying outside the image are left out.
func (c *dicomStoredCounts) addTo(counts *dicomCounted, ranges []imgcompare.Interval, m *volume.Manifest) {
	for pattern, n := range c.patterns {
		stored := dicomStoredValue(uint16(pattern), m.Signed) // #nosec G115 -- there is one count per uint16
		if n == 0 || m.PaddingValue != nil && stored == float64(*m.PaddingValue) {
			continue
		}
		value := stored*c.slope + c.intercept
		counts.voxels += n
		counts.sum += value * float64(n)
		for i, r := range ranges {
			if value >= r.Min && value < r.Max {
				counts.ranges[i] += n
			}
		}
	}
}
