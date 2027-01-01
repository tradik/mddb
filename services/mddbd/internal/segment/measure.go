package segment

import (
	"context"
	"fmt"
	"math"
)

// Spacing is the distance between the centres of neighbouring voxels in mm.
type Spacing struct {
	// Slice is the distance between slices, not the slice thickness.
	Slice, Row, Column float64
}

func (s Spacing) validate() error {
	for _, distance := range []float64{s.Slice, s.Row, s.Column} {
		if math.IsNaN(distance) || distance <= 0 || math.IsInf(distance, 0) {
			return fmt.Errorf("%w: spacing of %g × %g × %g mm", ErrOptions, s.Slice, s.Row, s.Column)
		}
	}
	return nil
}

// Point is a place between voxels, in index coordinates.
type Point struct {
	Slice  float64 `json:"slice"`
	Row    float64 `json:"row"`
	Column float64 `json:"column"`
}

// Histogram counts every value on its own: Counts[i] is the number of voxels
// with the value Low+i. The first and the last count are not zero.
type Histogram struct {
	Low    int     `json:"low"`
	Counts []int64 `json:"counts"`
}

// Stats describes the voxels inside a mask. For an empty mask all of it is
// zero.
type Stats struct {
	Voxels int64   `json:"voxels"`
	Mean   float64 `json:"mean"`
	// StdDev is that of the voxels themselves (divided by their number).
	StdDev    float64   `json:"stdDev"`
	Min       int       `json:"min"`
	Max       int       `json:"max"`
	Histogram Histogram `json:"histogram"`
	// Centroid is the mean position. It can lie outside a curved structure.
	Centroid Point `json:"centroid"`
	// VolumeMm3 is nil without a spacing.
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
}

const valueCount = 1 << 16

// Measure describes the values of reader inside the mask. Only slices with
// mask voxels are read. Without spacing there is no volume in mm³.
func Measure(ctx context.Context, mask *Mask, reader SliceReader, spacing *Spacing) (Stats, error) {
	if spacing != nil {
		if err := spacing.validate(); err != nil {
			return Stats{}, err
		}
	}
	counts := make([]int64, valueCount)
	raw := make([]int16, mask.rows*mask.columns)
	var stats Stats
	var runs []Run
	for slice, p := range mask.planes {
		if p.orNil() == nil {
			continue
		}
		if err := readSlice(ctx, reader, slice, raw); err != nil {
			return Stats{}, err
		}
		for row := range mask.rows {
			runs = mask.appendRuns(runs[:0], p, row)
			values := raw[row*mask.columns : (row+1)*mask.columns]
			for _, run := range runs {
				stats.add(slice, run, values, counts)
			}
		}
	}
	stats.summarize(counts)
	if spacing != nil {
		volume := float64(stats.Voxels) * spacing.Slice * spacing.Row * spacing.Column
		stats.VolumeMm3 = &volume
	}
	return stats, nil
}

// add counts the values of one run, given the values of its row, and adds its
// voxels to the position sums.
func (s *Stats) add(slice int, run Run, values []int16, counts []int64) {
	for _, value := range values[run.Start:run.End] {
		counts[int(value)-math.MinInt16]++
	}
	size := float64(run.End - run.Start)
	s.Voxels += int64(run.End - run.Start)
	s.Centroid.Slice += size * float64(slice)
	s.Centroid.Row += size * float64(run.Row)
	s.Centroid.Column += size * float64(run.Start+run.End-1) / 2
}

// summarize derives the statistics from the count of every value and turns the
// position sums into means.
func (s *Stats) summarize(counts []int64) {
	if s.Voxels == 0 {
		return
	}
	first, last := 0, len(counts)-1
	for counts[first] == 0 {
		first++
	}
	for counts[last] == 0 {
		last--
	}
	s.Min, s.Max = first+math.MinInt16, last+math.MinInt16
	s.Histogram = Histogram{Low: s.Min, Counts: append([]int64(nil), counts[first:last+1]...)}

	total := float64(s.Voxels)
	var sum int64
	for i, count := range s.Histogram.Counts {
		sum += count * int64(s.Min+i)
	}
	s.Mean = float64(sum) / total
	var squares float64
	for i, count := range s.Histogram.Counts {
		distance := float64(s.Min+i) - s.Mean
		squares += float64(count) * distance * distance
	}
	s.StdDev = math.Sqrt(squares / total)
	s.Centroid.Slice /= total
	s.Centroid.Row /= total
	s.Centroid.Column /= total
}
