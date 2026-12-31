package segment

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestMeasureMatchesDirectValues(t *testing.T) {
	dims := Dims{Slices: 9, Rows: 20, Columns: 80}
	inside := ellipsoid(Voxel{4, 9, 60}, 3, 7, 12)
	value := func(v Voxel) int16 { return int16(v.Slice*31 - v.Row*17 + v.Column*5) } // #nosec G115 -- small
	var values []float64
	var sum, squares float64
	var center Point
	counts := map[int]int64{}
	each(dims, func(v Voxel) {
		if inside(v) {
			x := float64(value(v))
			values = append(values, x)
			sum += x
			counts[int(x)]++
			center.Slice += float64(v.Slice)
			center.Row += float64(v.Row)
			center.Column += float64(v.Column)
		}
	})
	n := float64(len(values))
	low, high := math.Inf(1), math.Inf(-1)
	for _, x := range values {
		squares += (x - sum/n) * (x - sum/n)
		low, high = min(low, x), max(high, x)
	}

	s := newScene(dims, value)
	stats, err := Measure(t.Context(), maskOf(dims, inside), s, &Spacing{Slice: 2, Row: 0.5, Column: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Voxels != int64(len(values)) || stats.Min != int(low) || stats.Max != int(high) {
		t.Errorf("stats %+v", stats)
	}
	for name, pair := range map[string][2]float64{
		"mean":   {stats.Mean, sum / n},
		"stdDev": {stats.StdDev, math.Sqrt(squares / n)},
		"volume": {*stats.VolumeMm3, n * 0.25},
		"slice":  {stats.Centroid.Slice, center.Slice / n},
		"row":    {stats.Centroid.Row, center.Row / n},
		"column": {stats.Centroid.Column, center.Column / n},
	} {
		if math.Abs(pair[0]-pair[1]) > 1e-9 {
			t.Errorf("%s %v, want %v", name, pair[0], pair[1])
		}
	}
	if len(stats.Histogram.Counts) != stats.Max-stats.Min+1 || stats.Histogram.Low != stats.Min {
		t.Errorf("histogram from %d with %d bins", stats.Histogram.Low, len(stats.Histogram.Counts))
	}
	for i, count := range stats.Histogram.Counts {
		if count != counts[stats.Histogram.Low+i] {
			t.Errorf("%d voxels of value %d, want %d", count, stats.Histogram.Low+i, counts[stats.Histogram.Low+i])
		}
	}
	if len(s.reads) != 7 {
		t.Errorf("%d slices read, the mask has 7", len(s.reads))
	}
}

func TestMeasureExtremesAndEmpty(t *testing.T) {
	dims := Dims{1, 1, 2}
	s := newScene(dims, func(v Voxel) int16 { return int16(v.Column*math.MaxUint16 + math.MinInt16) }) // #nosec G115 -- the two ends
	stats, err := Measure(t.Context(), maskOf(dims, func(Voxel) bool { return true }), s, nil)
	if err != nil || stats.Min != math.MinInt16 || stats.Max != math.MaxInt16 || stats.Mean != -0.5 || stats.VolumeMm3 != nil {
		t.Errorf("stats %+v, error %v", stats, err)
	}
	stats, err = Measure(t.Context(), newMask(dims), s, &Spacing{1, 1, 1})
	if err != nil || stats.Voxels != 0 || stats.Histogram.Counts != nil || *stats.VolumeMm3 != 0 {
		t.Errorf("empty: stats %+v, error %v", stats, err)
	}
}

func TestMeasureErrors(t *testing.T) {
	dims := Dims{1, 1, 2}
	s := newScene(dims, func(Voxel) int16 { return 0 })
	mask := maskOf(dims, func(Voxel) bool { return true })
	for _, spacing := range []Spacing{{0, 1, 1}, {1, -1, 1}, {1, 1, math.NaN()}, {math.Inf(1), 1, 1}} {
		_, err := Measure(t.Context(), mask, s, &spacing)
		wantError(t, err, ErrOptions)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Measure(ctx, mask, s, nil)
	wantError(t, err, context.Canceled)
	broken := errors.New("broken")
	s.before = func(int) error { return broken }
	_, err = Measure(t.Context(), mask, s, nil)
	wantError(t, err, broken)
}
