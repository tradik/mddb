package segment

import (
	"context"
	"errors"
	"testing"
)

// twoBlobs are balls joined by a bridge one voxel thick.
func twoBlobs() (dims Dims, left, right Voxel, all shape) {
	dims = Dims{Slices: 24, Rows: 30, Columns: 90}
	left, right = Voxel{12, 15, 20}, Voxel{12, 15, 64}
	bridge := block(Box{Range{12, 13}, Range{15, 16}, Range{20, 65}})
	return dims, left, right, union(ball(left, 9), ball(right, 10), bridge)
}

func TestOpeningCutsABridge(t *testing.T) {
	dims, left, right, all := twoBlobs()
	s := newScene(dims, paint(all))
	merged, report := mustGrow(t, s, tissueFrom(left))
	sameMask(t, merged, maskOf(dims, all))
	if report.RemovedComponents != 0 {
		t.Errorf("report %+v without opening", report)
	}
	for radius := 1; radius <= MaxOpeningRadius; radius++ {
		opts := tissueFrom(left)
		opts.OpeningRadius = radius
		mask, report := mustGrow(t, s, opts)
		if mask.At(right.Slice, right.Row, right.Column) {
			t.Fatalf("radius %d: the other blob is still in the region", radius)
		}
		want := maskOf(dims, opened(dims, all, radius, left))
		sameMask(t, mask, want)
		whole := maskOf(dims, ball(left, 9)).Count()
		if diff := whole - mask.Count(); diff < -int64(radius) || diff > whole/10 {
			t.Errorf("radius %d: %d voxels, the ball has %d", radius, mask.Count(), whole)
		}
		if report.RemovedComponents < 1 || report.RemovedVoxels != merged.Count()-mask.Count() || report.RemovedLimited {
			t.Errorf("radius %d: report %+v", radius, report)
		}
	}
}

// opened is erosion, component and dilation done voxel by voxel.
func opened(dims Dims, inside shape, radius int, seed Voxel) shape {
	core := maskOf(dims, inside)
	for range radius {
		previous := core
		core = maskOf(dims, func(v Voxel) bool {
			for _, n := range append(neighbours(v), v) {
				if !previous.At(n.Slice, n.Row, n.Column) {
					return false
				}
			}
			return true
		})
	}
	at := func(m *Mask) shape { return func(v Voxel) bool { return m.At(v.Slice, v.Row, v.Column) } }
	region := maskOf(dims, component(dims, at(core), seed))
	for range radius {
		previous := region
		region = maskOf(dims, func(v Voxel) bool {
			for _, n := range append(neighbours(v), v) {
				if previous.At(n.Slice, n.Row, n.Column) {
					return true
				}
			}
			return false
		})
	}
	return at(region)
}

func TestOpeningMatchesPlainMorphology(t *testing.T) {
	dims := Dims{Slices: 9, Rows: 12, Columns: 70}
	seed := Voxel{4, 6, 63}
	for random := range uint64(20) {
		all := union(noise(dims, random, 0.9), ball(seed, 2))
		opts := tissueFrom(seed)
		opts.OpeningRadius, opts.MaxBorderFraction = 1, 1
		mask, report := mustGrow(t, newScene(dims, paint(all)), opts)
		sameMask(t, mask, maskOf(dims, opened(dims, all, 1, seed)))

		whole := maskOf(dims, component(dims, all, seed))
		if got := whole.Count() - mask.Count(); got != report.RemovedVoxels {
			t.Errorf("%d voxels removed, report says %d", got, report.RemovedVoxels)
		}
	}
}

func TestOpeningCountsSeparatePieces(t *testing.T) {
	dims := Dims{Slices: 12, Rows: 20, Columns: 80}
	middle := Box{Range{3, 9}, Range{5, 15}, Range{30, 50}}
	arm := func(columns Range) shape { return block(Box{Range{5, 6}, Range{9, 10}, columns}) }
	all := union(block(middle), arm(Range{20, 30}), arm(Range{50, 60}))
	opts := tissueFrom(Voxel{6, 10, 40})
	opts.OpeningRadius = 1
	_, report := mustGrow(t, newScene(dims, paint(all)), opts)
	// Opening with an octahedron also takes the 12 edges of the block, which
	// meet at its corners and form one frame. Two arms make three pieces.
	if report.RemovedComponents != 3 {
		t.Errorf("report %+v", report)
	}
	opts.MaxVoxels = 1300
	big := union(all, block(Box{Range{1, 11}, Range{1, 19}, Range{57, 79}}))
	_, report = mustGrow(t, newScene(dims, paint(big)), opts)
	if !report.RemovedLimited || report.RemovedVoxels < 1300 {
		t.Errorf("report %+v", report)
	}
}

func TestOpeningKeepsAStructureApartFromALeak(t *testing.T) {
	dims := Dims{Slices: 30, Rows: 40, Columns: 90}
	center := Voxel{15, 20, 20}
	outside := block(Box{Range{0, 30}, Range{0, 40}, Range{40, 90}})
	bridge := block(Box{Range{15, 16}, Range{20, 21}, Range{20, 41}})
	s := newScene(dims, paint(union(ball(center, 8), outside, bridge)))
	opts := tissueFrom(center)
	opts.MaxVoxels = 5000
	_, _, err := Grow(t.Context(), dims, s, opts)
	wantError(t, err, ErrUnbounded)
	opts.OpeningRadius = 1
	mustGrow(t, s, opts)
}

func TestOpeningTooLargeForTheSeed(t *testing.T) {
	dims, left, _, all := twoBlobs()
	opts := tissueFrom(left, Voxel{12, 15, 42}) // the second is on the bridge
	opts.OpeningRadius = 1
	_, _, err := Grow(t.Context(), dims, newScene(dims, paint(all)), opts)
	wantError(t, err, ErrSeedRemoved)
}

// Grow has read every slice these two ask for; they report an error all the
// same should that change.
func TestSetErrorsAreReported(t *testing.T) {
	broken := errors.New("broken")
	dims := Dims{Slices: 1, Rows: 1, Columns: 2}
	failing := newPlaneSet(1, func(context.Context, int) (plane, error) { return nil, broken })
	_, err := newFlood(failing, dims, 1, 8).add(t.Context(), Voxel{})
	wantError(t, err, broken)
	mask := maskOf(dims, func(v Voxel) bool { return v.Column == 0 })
	wantError(t, new(Report).countRemoved(t.Context(), failing, mask, Options{MaxVoxels: 1, MaxWork: 8}), broken)
}
