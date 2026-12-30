package mesh

import (
	"context"
	"errors"
	"testing"
)

func TestLargeSlicesAreAveraged(t *testing.T) {
	const radius = 80.0
	s := &scene{geometry: axial(512, 40, 0.5, 5), value: ball(Vec3{128, 128, 100}, radius, 3)}
	m, report := build(t, s, interval(testMin, testMax))
	if report.InPlaneFactor != 2 || report.SliceFactor != 1 || report.TriangleLimitActed {
		t.Errorf("report = %+v", report)
	}
	within(t, "volume", report.MeshVolumeMm3, sphereVolume(radius), 0.005)
	near(t, "low corner", m.BoundsMin, Vec3{48, 48, 20}, 1)
}

func TestIncompleteBlocksKeepTheEdgeInPlace(t *testing.T) {
	// 21 samples in blocks of 2 leave a block of one.
	s := &scene{geometry: axial(21, 4, 1, 1), value: func(_, _, _ float64) int16 { return insideValue }}
	opts := interval(testMin, testMax)
	opts.MaxInPlane = 11
	m, report := build(t, s, opts)
	near(t, "high corner", m.BoundsMax, Vec3{20.5, 20.5, 3.5}, anyTolerance)
	if report.InPlaneFactor != 2 {
		t.Errorf("factor = %d", report.InPlaneFactor)
	}
}

func TestTriangleLimitCoarsensTheSampling(t *testing.T) {
	const radius = 40.0
	s := &scene{geometry: axial(100, 100, 1, 1), value: ball(Vec3{50, 50, 50}, radius, 2)}
	opts := interval(testMin, testMax)
	opts.MaxTriangles = 12_000
	_, report := build(t, s, opts)
	if !report.TriangleLimitActed || report.Triangles > opts.MaxTriangles || report.InPlaneFactor < 2 || report.SliceFactor < 2 {
		t.Errorf("report = %+v", report)
	}
	if report.SlicesUsed != 100 {
		t.Errorf("slices used = %d: counts of an abandoned pass leaked", report.SlicesUsed)
	}
	t.Logf("%d triangles at %d×%d", report.Triangles, report.InPlaneFactor, report.SliceFactor)
	within(t, "volume", report.MeshVolumeMm3, sphereVolume(radius), 0.01)
	within(t, "voxel volume", report.VoxelVolumeMm3, sphereVolume(radius), 0.005)

	// A flat region runs out of rows and columns first, then averages slices.
	thin := &scene{geometry: axial(8, 1000, 0.5, 1), value: func(_, _, _ float64) int16 { return insideValue }}
	opts.MaxTriangles = MinMaxTriangles
	if _, report := build(t, thin, opts); report.InPlaneFactor != 8 || report.SliceFactor < 8 {
		t.Errorf("report = %+v", report)
	}
}

func TestTriangleLimitThatCannotBeMet(t *testing.T) {
	// Every slice is a part of its own, which no averaging can join.
	g := axial(8, 0, 1, 1)
	z := 0.0
	for k := range 600 {
		g.Positions = append(g.Positions, z)
		z += []float64{1, 1, 8}[k%3]
	}
	s := &scene{geometry: g, value: func(_, _, _ float64) int16 { return insideValue }}
	opts := interval(testMin, testMax)
	opts.MaxTriangles = MinMaxTriangles
	_, _, err := Build(t.Context(), s.volume(), opts)
	if !errors.Is(err, ErrTooManyTriangles) {
		t.Errorf("err = %v", err)
	}
}

func TestCancellationStopsBetweenSlices(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	s := &scene{geometry: axial(20, 50, 1, 1), value: ball(Vec3{10, 10, 25}, 8, 1)}
	s.before = func(index int) error {
		if index == 7 {
			cancel()
		}
		return nil
	}
	_, _, err := Build(ctx, s.volume(), interval(testMin, testMax))
	if !errors.Is(err, context.Canceled) || len(s.reads) != 8 {
		t.Errorf("err = %v after %d slices", err, len(s.reads))
	}
}

func TestReadErrorIsReturned(t *testing.T) {
	broken := errors.New("broken")
	s := &scene{geometry: axial(20, 50, 1, 1), value: ball(Vec3{10, 10, 25}, 8, 1)}
	s.before = func(index int) error {
		if index == 30 {
			return broken
		}
		return nil
	}
	m, _, err := Build(t.Context(), s.volume(), interval(testMin, testMax))
	if !errors.Is(err, broken) || err.Error() != "mesh: read slice 30: broken" || m.Indices != nil {
		t.Errorf("err = %v", err)
	}
}

func BenchmarkBuild(b *testing.B) {
	const side, depth = 256, 200
	s := &scene{geometry: axial(side, depth, 0.7, 1), value: ball(Vec3{90, 90, 100}, 80, 2)}
	stored := make([][]int16, depth)
	for k := range stored {
		stored[k] = make([]int16, side*side)
		if err := s.ReadSlice(b.Context(), k, stored[k]); err != nil {
			b.Fatal(err)
		}
	}
	volume := Volume{Geometry: s.geometry, Slices: preloaded(stored)}
	b.ReportAllocs()
	var report Report
	for b.Loop() {
		var err error
		if _, report, err = Build(b.Context(), volume, interval(testMin, testMax)); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(report.Triangles), "triangles")
	b.ReportMetric(float64(report.InPlaneFactor), "factor")
}

type preloaded [][]int16

func (p preloaded) ReadSlice(_ context.Context, index int, dst []int16) error {
	copy(dst, p[index])
	return nil
}
