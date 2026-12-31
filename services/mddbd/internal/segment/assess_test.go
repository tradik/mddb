package segment

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"testing"
)

// noisyBall is a ball of 30 HU in fat with a soft edge and noise, as a scan with
// cubes of 1 mm shows it.
func noisyBall(size int, radius, noise float64) *scene {
	random := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- numbers of a test
	c := float64(size) / 2
	kept := map[Voxel]int16{}
	return newScene(Dims{size, size, size}, func(v Voxel) int16 {
		if value, ok := kept[v]; ok {
			return value
		}
		r := math.Sqrt(math.Pow(float64(v.Slice)-c, 2) + math.Pow(float64(v.Row)-c, 2) + math.Pow(float64(v.Column)-c, 2))
		part := min(1, max(0, radius+0.5-r))
		kept[v] = int16(math.Round(-100 + 130*part + noise*random.NormFloat64())) // #nosec G115 -- small numbers
		return kept[v]
	})
}

func TestAssessHoldsTheTruth(t *testing.T) {
	const radius = 14
	s := noisyBall(40, radius, 8)
	mask, _, err := Grow(t.Context(), s.dims, s, Options{Seeds: []Voxel{{20, 20, 20}}, Min: -35, Max: 120})
	if err != nil {
		t.Fatal(err)
	}
	a, err := Assess(t.Context(), mask, s, Spacing{1, 1, 1}, &Edge{-35, 120})
	if err != nil {
		t.Fatal(err)
	}
	truth := 4 * math.Pi / 3 * radius * radius * radius
	if e := a.VolumeError(1, 0); math.Abs(float64(a.Voxels)-truth) > e.PlusMinus || e.PlusMinus > truth/5 || len(e.Basis) != 2 {
		t.Errorf("volume %d ± %+v, true %g", a.Voxels, e, truth)
	}
	if a.Voxels != mask.Count() || a.Lost.Voxels == 0 || a.Gained.Voxels == 0 {
		t.Errorf("%+v", a)
	}
	if n := a.Noise(); n == nil || math.Abs(*n-8) > 1.5 {
		t.Errorf("noise %v of 8", n)
	}
	if e := a.MeanError(); e.PlusMinus <= 0 || e.PlusMinus > 10 {
		t.Errorf("%+v", e)
	}
	again, _ := Assess(t.Context(), mask, s, Spacing{1, 1, 1}, &Edge{-35, 120})
	if again.MeanError().PlusMinus != a.MeanError().PlusMinus {
		t.Error("not the same twice")
	}
}

func TestAssessOfAnImportedAndASmallMask(t *testing.T) {
	s := noisyBall(12, 4, 5)
	mask, _ := NewMask(s.dims)
	mask.Add(5, Run{Row: 5, Start: 5, End: 7})
	a, err := Assess(t.Context(), mask, s, Spacing{1, 1, 1}, nil)
	if err != nil || a.Noise() != nil || a.Voxels != 2 || a.SurfaceVoxels != 2 || len(s.reads) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	if e := a.VolumeError(1, 1); e.PlusMinus != 1 || len(e.Basis) != 1 {
		t.Errorf("%+v", e)
	}
	if e := a.MeanError(); e.PlusMinus <= 0 || len(e.Basis) != 1 {
		t.Errorf("%+v", e)
	}
	// A range that a small change empties.
	if a, _ := Assess(t.Context(), mask, s, Spacing{1, 1, 1}, &Edge{25, 35}); a.MeanError() == nil || a.Lost.Voxels != 2 {
		t.Errorf("%+v", a)
	}
}

func TestAssessStops(t *testing.T) {
	s := noisyBall(12, 4, 0)
	mask, _ := NewMask(s.dims)
	mask.Add(5, Run{Row: 5, Start: 5, End: 7})
	failure := errors.New("no slice")
	s.before = func(int) error { return failure }
	if _, err := Assess(context.Background(), mask, s, Spacing{1, 1, 1}, nil); !errors.Is(err, failure) {
		t.Error(err)
	}
}
