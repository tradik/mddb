package segment

import (
	"context"
	"errors"
	"testing"
	"time"
)

// zigzag is a path one voxel wide that runs up and down through all slices
// along every second row; the rows are joined at their ends.
func zigzag(dims Dims) shape {
	return func(v Voxel) bool {
		// Every second column is a way through the slices, joined to the next
		// in the last slice and in the first by turns.
		if v.Row%2 == 0 {
			return v.Column%2 == 0 || v.Column%4 == 1 && v.Slice == dims.Slices-1 || v.Column%4 == 3 && v.Slice == 0
		}
		end := (dims.Columns - 1) / 2 * 2
		return v.Slice == 0 && (v.Row%4 == 1 && v.Column == end || v.Row%4 == 3 && v.Column == 0)
	}
}

// spiral winds from the corner of every slice to its middle.
func spiral(dims Dims) shape {
	path := map[[2]int]bool{}
	at, step := [2]int{0, 0}, [2]int{0, 1}
	free := func(p [2]int) bool {
		return p[0] >= 0 && p[0] < dims.Rows && p[1] >= 0 && p[1] < dims.Columns && !path[p]
	}
	for turns := 0; turns < 2; {
		path[at] = true
		next := [2]int{at[0] + step[0], at[1] + step[1]}
		beyond := [2]int{next[0] + step[0], next[1] + step[1]}
		if free(next) && !path[beyond] {
			at, turns = next, 0
			continue
		}
		step, turns = [2]int{step[1], -step[0]}, turns+1
	}
	return func(v Voxel) bool { return path[[2]int{v.Row, v.Column}] }
}

// comb has a tooth in every second column and one row that joins them.
func comb(v Voxel) bool { return v.Row == 0 || v.Column%2 == 0 }

func serpentine(dims Dims) shape {
	return func(v Voxel) bool {
		return v.Column%2 == 0 || v.Column%4 == 1 && v.Row == dims.Rows-1 || v.Column%4 == 3 && v.Row == 0
	}
}

// Shapes that make a fill come back to the same slice or row again and again
// take no more visits than they have voxels.
func TestFloodVisitsFollowTheVoxels(t *testing.T) {
	deep, flat := Dims{Slices: 9, Rows: 11, Columns: 141}, Dims{Slices: 1, Rows: 61, Columns: 199}
	for name, test := range map[string]struct {
		dims   Dims
		inside shape
	}{
		"zigzag":     {deep, zigzag(deep)},
		"spiral":     {flat, spiral(flat)},
		"spirals":    {deep, spiral(deep)},
		"comb":       {deep, comb},
		"serpentine": {flat, serpentine(flat)},
		"solid":      {deep, func(Voxel) bool { return true }},
		"one column": {Dims{Slices: 5, Rows: 300, Columns: 1}, func(v Voxel) bool { return v.Row != 200 }},
		"one row":    {Dims{Slices: 5, Rows: 1, Columns: 300}, func(v Voxel) bool { return v.Column != 200 }},
	} {
		t.Run(name, func(t *testing.T) {
			set := maskOf(test.dims, test.inside)
			region := newFlood(newPlaneSet(test.dims.Slices, func(_ context.Context, slice int) (plane, error) {
				return set.planes[slice], nil
			}), test.dims, 1<<40, 1<<40)
			if isNew, err := region.add(t.Context(), Voxel{}); err != nil || !isNew {
				t.Fatalf("new %t, error %v", isNew, err)
			}
			sameMask(t, region.mask, maskOf(test.dims, component(test.dims, test.inside, Voxel{})))
			if region.voxels != region.mask.Count() || region.visits > region.voxels {
				t.Errorf("%d visits, %d voxels counted of %d", region.visits, region.voxels, region.mask.Count())
			}
			words := int64(test.dims.Slices * test.dims.Rows * test.dims.layout().words)
			if name == "solid" && region.visits > 2*words {
				t.Errorf("%d visits for %d words", region.visits, words)
			}

			opts := tissueFrom(Voxel{})
			opts.MaxBorderFraction = 1
			mask, _ := mustGrow(t, newScene(test.dims, paint(test.inside)), opts)
			sameMask(t, mask, region.mask)
		})
	}
}

// These took minutes when every visit looked at a whole slice or row; they
// take seconds, and the limit leaves room for a loaded machine under -race.
func TestGrowAdversarialShapesInTime(t *testing.T) {
	zig, snake := Dims{Slices: 32, Rows: 512, Columns: 1024}, Dims{Slices: 1, Rows: 4096, Columns: 4096}
	for name, test := range map[string]struct {
		dims   Dims
		inside shape
	}{"zigzag": {zig, zigzag(zig)}, "serpentine": {snake, serpentine(snake)}} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			opts := tissueFrom(Voxel{})
			opts.MaxBorderFraction = 1
			mask, report, err := Grow(ctx, test.dims, newScene(test.dims, paint(test.inside)), opts)
			if err != nil || mask.Count() < 1<<20 {
				t.Errorf("report %+v, error %v", report, err)
			}
		})
	}
}

func TestGrowStopsAtMaxWork(t *testing.T) {
	dims := Dims{Slices: 8, Rows: 16, Columns: 200}
	s := newScene(dims, paint(comb))
	opts := tissueFrom(Voxel{}, Voxel{7, 15, 198})
	opts.MaxBorderFraction, opts.MaxWork = 1, 100*visitWords
	mask, report, err := Grow(t.Context(), dims, s, opts)
	wantError(t, err, ErrUnbounded)
	if mask != nil || !report.WorkLimitReached || report.LimitReached || report.Voxels == 0 || report.SurfaceVoxels == 0 {
		t.Errorf("report %+v", report)
	}

	// The default is enough for a path that needs a visit for every voxel.
	narrow := Dims{Slices: 40, Rows: 50, Columns: 1}
	opts = tissueFrom(Voxel{})
	opts.MaxBorderFraction = 1
	if _, report := mustGrow(t, newScene(narrow, func(Voxel) int16 { return tissue }), opts); report.Voxels != 2000 || report.WorkLimitReached {
		t.Errorf("report %+v", report)
	}

	// Pieces that opening cut off are counted as far as the work goes.
	blob := Box{Range{2, 6}, Range{4, 12}, Range{4, 12}}
	arm := block(Box{Range{3, 4}, Range{8, 9}, Range{12, 200}})
	opts = tissueFrom(Voxel{4, 8, 8})
	opts.MaxBorderFraction, opts.OpeningRadius, opts.MaxWork = 1, 1, 40*visitWords
	grown := newScene(dims, paint(union(block(blob), arm, block(Box{Range{3, 4}, Range{0, 16}, Range{60, 200}}))))
	if _, report := mustGrow(t, grown, opts); !report.RemovedLimited || report.WorkLimitReached {
		t.Errorf("report %+v", report)
	}
}

// A fill inside one slice ends with the context too.
func TestFloodStopsInsideASlice(t *testing.T) {
	dims := Dims{Slices: 1, Rows: 512, Columns: 512}
	set := maskOf(dims, serpentine(dims))
	ctx, cancel := context.WithCancel(t.Context())
	region := newFlood(newPlaneSet(1, func(context.Context, int) (plane, error) {
		cancel()
		return set.planes[0], nil
	}), dims, 1<<40, 1<<40)
	_, err := region.add(ctx, Voxel{})
	wantError(t, err, context.Canceled)
	if region.visits > visitsPerCheck {
		t.Errorf("%d visits after the end", region.visits)
	}
}

// The passes over whole slices end with the context, and a slice next to the
// region that cannot be read ends the fill.
func TestPassesReportErrors(t *testing.T) {
	dims := Dims{Slices: 3, Rows: 2, Columns: 2}
	mask := maskOf(dims, func(v Voxel) bool { return v.Slice == 1 })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := mask.dilated(ctx)
	wantError(t, err, context.Canceled)
	wantError(t, new(Report).measure(ctx, mask, dims.box()), context.Canceled)

	broken := errors.New("broken")
	_, err = newFlood(newPlaneSet(3, func(_ context.Context, slice int) (plane, error) {
		if slice == 2 {
			return nil, broken
		}
		return mask.planes[slice], nil
	}), dims, 100, 1000).add(t.Context(), Voxel{Slice: 1})
	wantError(t, err, broken)
}
