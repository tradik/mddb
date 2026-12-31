package bowel

import (
	"math"
	"sync"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
)

// The results of the full phantoms, each made once for all tests.
var (
	normalOnce  = once(normal)
	blockedOnce = once(blocked)
	pouchedOnce = once(pouched)
	laterOnce   = once(later)
)

func once(draw func() *phantom) func(*testing.T) *Bowel {
	run := sync.OnceValues(func() (*Bowel, error) { return draw().analysed("HFS", Options{}) })
	return func(t *testing.T) *Bowel {
		t.Helper()
		b, err := run()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

// fine has the smallest voxels, which outpouchings need.
func fine(ph *phantom) *phantom {
	ph.voxel.Slice, ph.voxel.Row, ph.voxel.Column = 1.6, 1.6, 1.6
	return ph
}

// coarse scans a phantom with larger voxels, for tests of what does not depend on
// them.
func coarse(ph *phantom) *phantom {
	ph.voxel.Slice, ph.voxel.Row, ph.voxel.Column = 2.8, 2.8, 2.8
	return ph
}

// rough has still larger voxels, for tests of the steps.
func rough(ph *phantom) *phantom {
	ph.voxel.Slice, ph.voxel.Row, ph.voxel.Column = 3.4, 3.4, 3.4
	return ph
}

// lie turns a phantom, with the level in the stomach at another height.
func (ph *phantom) lie(how bodyphantom.Lying, up Vec, level float64) *phantom {
	ph.lying, ph.up, ph.tubes[1].level = how, up, level
	return ph
}

// lumenMl is the drawn volume of some tubes.
func lumenMl(tubes ...*tube) float64 {
	sum := 0.0
	for _, t := range tubes {
		long := lengths(t.line)
		total := long[len(long)-1]
		for s := 0.5; s < total; s++ {
			sum += math.Pi * t.radius(s) * t.radius(s) / 1000
		}
		for _, r := range []float64{t.radius(0), t.radius(total)} { // round ends
			sum += 2 * math.Pi / 3 * r * r * r / 1000
		}
	}
	return sum
}

func wantValue(t *testing.T, name string, v Value, truth, tolerance float64) {
	t.Helper()
	if math.Abs(v.Value-truth) > tolerance {
		t.Errorf("%s is %.2f, want %.2f within %.2f", name, v.Value, truth, tolerance)
	}
	if !holds(v, truth) {
		t.Errorf("%s: %.2f lies outside %.2f to %.2f", name, truth, v.Uncertainty.Low, v.Uncertainty.High)
	}
}

func wantNoPlaces(t *testing.T, b *Bowel) {
	t.Helper()
	for _, p := range b.PlacesToReview {
		t.Errorf("marked %s %s: %v", p.Kind, p.Quadrant, p.Reasons)
	}
	if len(b.GasOutsideBowel) != 0 {
		t.Errorf("gas outside bowel: %+v", b.GasOutsideBowel)
	}
}

func placeOf(t *testing.T, b *Bowel, kind, location string) PlaceToReview {
	t.Helper()
	for _, p := range b.PlacesToReview {
		if p.Kind == kind && p.Location == location {
			return p
		}
	}
	t.Fatalf("no place %s %s among %v", kind, location, kindsOf(b))
	return PlaceToReview{}
}

func one(t *testing.T, b *Bowel, class string) Segment {
	t.Helper()
	all := classed(b, class)
	if len(all) != 1 {
		t.Fatalf("%d segments %s, want 1", len(all), class)
	}
	return all[0]
}
