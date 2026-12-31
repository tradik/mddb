package segment

import "testing"

func TestGrowStaysWithinAMask(t *testing.T) {
	dims := Dims{Slices: 9, Rows: 9, Columns: 70}
	s := newScene(dims, paint(func(Voxel) bool { return true }))
	limit := newMask(dims)
	limit.Add(4, Run{Row: 3, Start: 2, End: 66})
	limit.Add(4, Run{Row: 4, Start: 60, End: 68})
	limit.Add(5, Run{Row: 4, Start: 61, End: 62})
	limit.Add(7, Run{Row: 4, Start: 61, End: 62}) // not connected
	opts := tissueFrom(Voxel{4, 3, 10})
	opts.Within = limit
	mask, _ := mustGrow(t, s, opts)
	if mask.Count() != 64+8+1 || mask.At(7, 4, 61) || !mask.At(5, 4, 61) {
		t.Errorf("%d voxels", mask.Count())
	}

	opts.Seeds = []Voxel{{0, 0, 0}} // outside of the limit
	_, _, err := Grow(t.Context(), dims, s, opts)
	if err == nil {
		t.Error("grown from a seed outside of the mask")
	}
	opts.Within = newMask(Dims{Slices: 1, Rows: 9, Columns: 70})
	_, _, err = Grow(t.Context(), dims, s, opts)
	wantError(t, err, ErrOptions)
}
