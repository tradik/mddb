package segment

import (
	"runtime"
	"testing"
)

// allocated returns the bytes fn allocates in all, freed ones included.
func allocated(fn func()) int64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return int64(after.TotalAlloc - before.TotalAlloc) // #nosec G115 -- a test does not allocate that much
}

func TestMemoryBounds(t *testing.T) {
	for _, test := range []struct {
		dims       Dims
		mask       int64
		grow, open int64
	}{
		{Dims{300, 512, 512}, 9830400, 3*9830400 + 524288, 8*9830400 + 524288},
		{Dims{150, 16384, 1}, 150 * 16384 * 8, 3*150*16384*8 + 32768, 8*150*16384*8 + 32768},
		{Dims{2, 3, 65}, 2 * 3 * 2 * 8, 3*96 + 390, 8*96 + 390},
		{Dims{0, 3, 65}, 0, 0, 0},
	} {
		if got := MaskBytes(test.dims); got != test.mask {
			t.Errorf("%v: mask %d, want %d", test.dims, got, test.mask)
		}
		if plain, opened := GrowBytes(test.dims, 0), GrowBytes(test.dims, 3); plain != test.grow || opened != test.open {
			t.Errorf("%v: grow %d and %d, want %d and %d", test.dims, plain, opened, test.grow, test.open)
		}
	}
}

// A volume one column wide takes a word for every voxel. What may need too much
// is refused before memory is taken; what is allowed stays within the bound.
func TestGrowNarrowVolumeMemory(t *testing.T) {
	dims := Dims{Slices: 1000, Rows: MaxDimension, Columns: 1}
	s := newScene(dims, func(Voxel) int16 { return tissue })
	opts := tissueFrom(Voxel{500, 7, 0})
	opts.MaxBorderFraction = 1
	if used := allocated(func() {
		_, _, err := Grow(t.Context(), dims, s, opts)
		wantError(t, err, ErrTooLarge)
	}); used > 1<<20 || len(s.reads) != 0 {
		t.Errorf("%d bytes allocated and %d slices read for a refused request", used, len(s.reads))
	}

	// Only the slices in the box count.
	opts.Box.Slices = Range{495, 505}
	dims.Slices = 10
	bound := GrowBytes(dims, 0)
	opts.MaxBytes = bound - 1
	_, _, err := Grow(t.Context(), s.dims, s, opts)
	wantError(t, err, ErrTooLarge)
	opts.MaxBytes = bound
	if used := allocated(func() { mustGrow(t, s, opts) }); used > bound+bound/2 {
		t.Errorf("%d bytes allocated in all, the bound is %d", used, bound)
	}
}

// Whatever counts or stores a mask does so without a list of all its runs,
// which here would take 24 MB.
func TestMaskPassesKeepNoRunList(t *testing.T) {
	dims := Dims{Slices: 1, Rows: 1024, Columns: 2048}
	mask := maskOf(dims, func(v Voxel) bool { return (v.Row+v.Column)%2 == 0 })
	s := newScene(dims, func(Voxel) int16 { return tissue })
	const half = 1024 * 1024
	for name, pass := range map[string]func(){
		"measure border": func() {
			var report Report
			if err := report.measure(t.Context(), mask, dims.box()); err != nil || report.Voxels != half || report.SurfaceVoxels != half || report.BorderVoxels != half {
				t.Errorf("report %+v, error %v", report, err)
			}
		},
		"bounds": func() {
			if box, ok := mask.Bounds(); !ok || box != dims.box() {
				t.Errorf("bounds %+v", box)
			}
		},
		"measure": func() {
			if stats, err := Measure(t.Context(), mask, s, nil); err != nil || stats.Voxels != half {
				t.Errorf("stats %+v, error %v", stats, err)
			}
		},
		"encode": func() {
			if len(mask.EncodeSlice(0)) == 0 {
				t.Error("nothing encoded")
			}
		},
	} {
		// The first call also builds the encoder that all others share.
		pass()
		if used := allocated(pass); used > 12<<20 {
			t.Errorf("%s: %d bytes allocated", name, used)
		}
	}
}
