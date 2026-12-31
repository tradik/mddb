package segment

import (
	"math"
	"testing"
)

func TestGrowFindsExactlyTheShape(t *testing.T) {
	dims := Dims{Slices: 40, Rows: 70, Columns: 150}
	center := Voxel{20, 35, 66}
	for name, test := range map[string]struct {
		inside shape
		volume float64
	}{
		"sphere":    {ball(center, 14), 4.0 / 3 * math.Pi * 14 * 14 * 14},
		"ellipsoid": {ellipsoid(center, 9, 20, 40), 4.0 / 3 * math.Pi * 9 * 20 * 40},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(dims, paint(test.inside))
			mask, report := mustGrow(t, s, tissueFrom(center))
			sameMask(t, mask, maskOf(dims, test.inside))
			if off := math.Abs(float64(report.Voxels)/test.volume - 1); off > 0.02 {
				t.Errorf("%d voxels is %.3f away from the volume %.0f", report.Voxels, off, test.volume)
			}
			if report.BorderVoxels != 0 || report.SurfaceVoxels == 0 || report.LimitReached || report.PaddingExcluded {
				t.Errorf("report %+v", report)
			}
			for slice, times := range s.reads {
				if times != 1 {
					t.Errorf("slice %d read %d times", slice, times)
				}
			}
			box, _ := mask.Bounds()
			if len(s.reads) != box.Slices.End-box.Slices.Start+2 {
				t.Errorf("%d slices read for %v", len(s.reads), box.Slices)
			}
		})
	}
}

func TestGrowMatchesPlainFloodFill(t *testing.T) {
	dims := Dims{Slices: 7, Rows: 9, Columns: 133}
	for seed := range uint64(30) {
		inside := noise(dims, seed, 0.25+float64(seed%5)*0.1)
		start := Voxel{3, 4, 64}
		all := union(inside, func(v Voxel) bool { return v == start })
		opts := tissueFrom(start)
		opts.MaxBorderFraction = 1
		mask, _ := mustGrow(t, newScene(dims, paint(all)), opts)
		sameMask(t, mask, maskOf(dims, component(dims, all, start)))
	}
}

func TestGrowFromSeedsInTwoComponents(t *testing.T) {
	dims := Dims{Slices: 20, Rows: 30, Columns: 60}
	left, right := Voxel{10, 15, 14}, Voxel{10, 15, 44}
	both := union(ball(left, 6), ball(right, 8))
	s := newScene(dims, paint(both))
	mask, _ := mustGrow(t, s, tissueFrom(left, right, left))
	sameMask(t, mask, maskOf(dims, both))
	mask, _ = mustGrow(t, s, tissueFrom(right))
	sameMask(t, mask, maskOf(dims, ball(right, 8)))
}

func TestGrowStaysInTheBox(t *testing.T) {
	dims := Dims{Slices: 20, Rows: 30, Columns: 80}
	center := Voxel{10, 15, 40}
	box := Box{Slices: Range{8, 14}, Columns: Range{30, 50}}
	s := newScene(dims, paint(ball(center, 9)))
	opts := tissueFrom(center)
	opts.Box = box
	opts.MaxBorderFraction = 1
	mask, report := mustGrow(t, s, opts)
	box.Rows = Range{0, 30}
	sameMask(t, mask, maskOf(dims, func(v Voxel) bool { return box.contains(v) && ball(center, 9)(v) }))
	if report.BorderVoxels == 0 {
		t.Error("the box cuts the ball, but no voxel lies on its border")
	}
	if len(s.reads) != 6 {
		t.Errorf("read %d slices, the box has 6", len(s.reads))
	}
}

func TestGrowLeavesPaddingOut(t *testing.T) {
	dims := Dims{Slices: 10, Rows: 20, Columns: 40}
	center := Voxel{5, 10, 20}
	padding := int16(tissue)
	value := func(v Voxel) int16 {
		switch {
		case !ball(center, 4)(v):
			return background
		case v.Column > 22:
			return padding
		}
		return tissue - 1
	}
	opts := tissueFrom(center)
	opts.Padding = &padding
	mask, report := mustGrow(t, newScene(dims, value), opts)
	if box, _ := mask.Bounds(); box.Columns.End != 23 || !report.PaddingExcluded {
		t.Errorf("bounds %+v, report %+v", box, report)
	}

	opts.Max = tissue - 1
	if _, report = mustGrow(t, newScene(dims, value), opts); report.PaddingExcluded {
		t.Error("padding outside the range reported as excluded")
	}

	opts.Seeds, opts.Max = []Voxel{{5, 10, 23}}, 150
	_, _, err := Grow(t.Context(), dims, newScene(dims, value), opts)
	wantError(t, err, ErrSeedOutOfRange)
}

func TestGrowToleranceUsesTheNeighbourhood(t *testing.T) {
	dims := Dims{Slices: 9, Rows: 9, Columns: 9}
	center := Voxel{4, 4, 4}
	inside := ball(center, 2)
	value := func(v Voxel) int16 {
		if inside(v) {
			return int16(100 + v.Column) // #nosec G115 -- small
		}
		return background
	}
	opts := Options{Seeds: []Voxel{center}, Tolerance: 5, Min: 900, Max: 1}
	// All 27 voxels around the centre lie in the ball; their mean is 104.
	mask, report := mustGrow(t, newScene(dims, value), opts)
	if report.Min != 99 || report.Max != 109 {
		t.Errorf("range %d to %d, want 99 to 109", report.Min, report.Max)
	}
	sameMask(t, mask, maskOf(dims, inside))

	// At a corner of the volume the neighbourhood is smaller, and padding does
	// not count.
	padding := int16(-2000)
	corner := newScene(Dims{2, 2, 2}, func(v Voxel) int16 {
		if v.Column == 1 {
			return padding
		}
		return int16(10 + v.Row) // #nosec G115 -- small
	})
	opts = Options{Seeds: []Voxel{{0, 0, 0}}, Tolerance: 1, Padding: &padding, MaxBorderFraction: 1}
	if _, report = mustGrow(t, corner, opts); report.Min != 10 || report.Max != 11 || report.Voxels != 4 {
		t.Errorf("report %+v", report)
	}

	only := newScene(Dims{2, 2, 2}, func(Voxel) int16 { return padding })
	_, _, err := Grow(t.Context(), only.dims, only, opts)
	wantError(t, err, ErrSeedOutOfRange)
}

func TestGrowRefusesWhatIsNotBounded(t *testing.T) {
	dims := Dims{Slices: 30, Rows: 40, Columns: 40}
	center := Voxel{15, 20, 20}
	// The organ leaks into tissue of the same value that fills the volume.
	leak := newScene(dims, func(Voxel) int16 { return tissue })
	opts := tissueFrom(center)
	opts.MaxVoxels = 5000
	mask, report, err := Grow(t.Context(), dims, leak, opts)
	wantError(t, err, ErrUnbounded)
	if mask != nil || !report.LimitReached || report.Voxels < 5000 || report.Voxels > 5040 {
		t.Errorf("mask %v, report %+v", mask, report)
	}
	if len(leak.reads) == dims.Slices {
		t.Error("growing went on after the limit")
	}

	opts.MaxVoxels = 0
	_, report, err = Grow(t.Context(), dims, leak, opts)
	wantError(t, err, ErrUnbounded)
	if report.LimitReached || report.BorderFraction != 1 || report.Voxels != 48000 {
		t.Errorf("report %+v", report)
	}

	opts.MaxBorderFraction = 1
	mustGrow(t, leak, opts)

	// The limit reached at the first seed ends it for the others too.
	opts = tissueFrom(center, Voxel{1, 1, 1})
	opts.MaxVoxels = 1
	_, _, err = Grow(t.Context(), dims, leak, opts)
	wantError(t, err, ErrUnbounded)
}

func TestReportCountsTheBorder(t *testing.T) {
	dims := Dims{Slices: 6, Rows: 6, Columns: 70}
	for name, test := range map[string]struct {
		box             Box
		surface, border int64
	}{
		// 3×3×3 blocks: 26 surface voxels, 9 of them on one side.
		"inside":       {Box{Range{1, 4}, Range{1, 4}, Range{63, 66}}, 26, 0},
		"first slice":  {Box{Range{0, 3}, Range{1, 4}, Range{63, 66}}, 26, 9},
		"last row":     {Box{Range{1, 4}, Range{3, 6}, Range{63, 66}}, 26, 9},
		"first column": {Box{Range{1, 4}, Range{1, 4}, Range{0, 3}}, 26, 9},
		"last column":  {Box{Range{1, 4}, Range{1, 4}, Range{67, 70}}, 26, 9},
		"corner":       {Box{Range{3, 6}, Range{3, 6}, Range{67, 70}}, 26, 19},
		"one voxel":    {Box{Range{2, 3}, Range{2, 3}, Range{69, 70}}, 1, 1},
	} {
		opts := tissueFrom(Voxel{test.box.Slices.Start, test.box.Rows.Start, test.box.Columns.Start})
		opts.MaxBorderFraction = 1
		_, report := mustGrow(t, newScene(dims, paint(block(test.box))), opts)
		if report.SurfaceVoxels != test.surface || report.BorderVoxels != test.border ||
			report.BorderFraction != float64(test.border)/float64(test.surface) {
			t.Errorf("%s: report %+v", name, report)
		}
	}
}
