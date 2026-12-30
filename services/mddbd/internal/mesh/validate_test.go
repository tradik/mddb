package mesh

import (
	"errors"
	"math"
	"testing"
)

func TestInvalidGeometry(t *testing.T) {
	for name, change := range map[string]func(g *Geometry){
		"no rows":           func(g *Geometry) { g.Rows = 0 },
		"too many cols":     func(g *Geometry) { g.Cols = maxSide + 1 },
		"one slice":         func(g *Geometry) { g.Positions = g.Positions[:1] },
		"too many slices":   func(g *Geometry) { g.Positions = make([]float64, maxSlices+1) },
		"zero spacing":      func(g *Geometry) { g.RowSpacing = 0 },
		"spacing not a num": func(g *Geometry) { g.ColSpacing = math.NaN() },
		"not a unit vector": func(g *Geometry) { g.Normal = Vec3{0, 0, 2} },
		"not perpendicular": func(g *Geometry) { g.ColDirection = Vec3{0.6, 0.8, 0} },
		"equal positions":   func(g *Geometry) { g.Positions[3] = g.Positions[2] },
		"unordered":         func(g *Geometry) { g.Positions[3] = 0.5 },
		"position NaN":      func(g *Geometry) { g.Positions[4] = math.NaN() },
		"far away":          func(g *Geometry) { g.Origin[1] = 5000 },
		"origin NaN":        func(g *Geometry) { g.Origin[2] = math.NaN() },
	} {
		s := &scene{geometry: axial(8, 5, 1, 1), value: ball(Vec3{4, 4, 2}, 1, 1)}
		change(&s.geometry)
		if _, _, err := Build(t.Context(), s.volume(), interval(testMin, testMax)); !errors.Is(err, ErrGeometry) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestInvalidOptions(t *testing.T) {
	for name, change := range map[string]func(o *Options){
		"reversed interval":  func(o *Options) { o.Min = o.Max + 1 },
		"below int16":        func(o *Options) { o.Min = -40000 },
		"above int16":        func(o *Options) { o.Max = 40000 },
		"MaxInPlane low":     func(o *Options) { o.MaxInPlane = 1 },
		"MaxInPlane high":    func(o *Options) { o.MaxInPlane = MaxMaxInPlane + 1 },
		"MaxTriangles low":   func(o *Options) { o.MaxTriangles = -1 },
		"MaxTriangles high":  func(o *Options) { o.MaxTriangles = MaxMaxTriangles + 1 },
		"tolerance low":      func(o *Options) { o.GapTolerance = 0.5 },
		"tolerance NaN":      func(o *Options) { o.GapTolerance = math.NaN() },
		"tolerance infinite": func(o *Options) { o.GapTolerance = math.Inf(1) },
		"box negative":       func(o *Options) { o.Box.Rows = Range{-1, 3} },
		"box empty":          func(o *Options) { o.Box.Cols = Range{3, 3} },
		"box too large":      func(o *Options) { o.Box.Slices = Range{0, 6} },
	} {
		s := &scene{geometry: axial(8, 5, 1, 1), value: ball(Vec3{4, 4, 2}, 1, 1)}
		opts := interval(testMin, testMax)
		change(&opts)
		if _, _, err := Build(t.Context(), s.volume(), opts); !errors.Is(err, ErrOptions) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	noReader := Volume{Geometry: axial(8, 5, 1, 1)}
	if _, _, err := Build(t.Context(), noReader, interval(testMin, testMax)); !errors.Is(err, ErrOptions) {
		t.Errorf("no reader: err = %v", err)
	}
}

func TestNormaliseOfCancelledFacesIsStillAUnitVector(t *testing.T) {
	v := []float32{0, 0, 0}
	normalise(v)
	if v[0] != 0 || v[1] != 0 || v[2] != 1 {
		t.Errorf("v = %v", v)
	}
}
