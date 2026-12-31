package segment

import (
	"errors"
	"testing"
)

func TestReduceReader(t *testing.T) {
	dims := Dims{Slices: 5, Rows: 5, Columns: 6}
	padding := int16(-900)
	s := newScene(dims, func(v Voxel) int16 {
		switch {
		case v.Column >= 4 && v.Row < 2:
			return -2000 // no image
		case v.Column >= 4 && v.Row < 4 && v.Column == 5:
			return padding
		}
		return int16(100*v.Slice + 10*v.Row + v.Column) // #nosec G115 -- small
	})
	r := Reduce{Slices: 2, InPlane: 2}
	small := r.Dims(dims)
	if small != (Dims{Slices: 2, Rows: 2, Columns: 3}) {
		t.Fatal(small)
	}
	if got := r.Spacing(Spacing{Slice: 1, Row: 0.5, Column: 0.7}); got != (Spacing{Slice: 2, Row: 1, Column: 1.4}) {
		t.Error(got)
	}
	dst := make([]int16, 6)
	reader := r.Reader(s, dims, -1024, &padding)
	if err := reader.ReadSlice(t.Context(), 1, dst); err != nil {
		t.Fatal(err)
	}
	// The means of slices 2 and 3, rows and columns two by two.
	for i, want := range []int16{256, 258, -1024, 276, 278, 279} {
		if off := dst[i] - want; off < -1 || off > 1 {
			t.Errorf("block %d is %d, want %d", i, dst[i], want)
		}
	}
	broken := errors.New("broken")
	s.before = func(int) error { return broken }
	if err := reader.ReadSlice(t.Context(), 0, dst); !errors.Is(err, broken) {
		t.Error(err)
	}
	if got := r.ReaderBytes(dims); got != 2*30+8*6 {
		t.Error(got)
	}
	if got := r.Point(Point{Slice: 1, Row: 1, Column: 2}); got != (Point{Slice: 2.5, Row: 2.5, Column: 4.5}) || r.Centre() != (Point{0.5, 0.5, 0.5}) {
		t.Error(got)
	}
}

func TestReduceMask(t *testing.T) {
	dims := Dims{Slices: 4, Rows: 7, Columns: 9}
	r := Reduce{Slices: 2, InPlane: 3}
	small, err := NewMask(r.Dims(dims))
	if err != nil {
		t.Fatal(err)
	}
	small.Add(1, Run{Row: 1, Start: 1, End: 3})
	whole := r.Enlarge(small, dims)
	box, _ := whole.Bounds()
	if whole.Dims() != dims || whole.Count() != 2*3*6 || box != (Box{Range{2, 4}, Range{3, 6}, Range{3, 9}}) {
		t.Errorf("%d voxels in %v", whole.Count(), box)
	}
	whole.Add(0, Run{Row: 0, Start: 0, End: 2}) // less than half a block
	whole.Add(0, Run{Row: 6, Start: 0, End: 9}) // in no block
	back := r.Mask(whole)
	if back.Dims() != small.Dims() || back.Count() != 2 || !back.At(1, 1, 1) || !back.At(1, 1, 2) {
		t.Errorf("%d blocks", back.Count())
	}
}
