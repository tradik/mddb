package closeup

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

const (
	tissueHu, objectHu = 40.0, 800.0
	side               = 40
)

// drawn is a cube of tissue with an ellipsoid of calcium around the middle.
func drawn(radius Vec, noise float64) spine.Series {
	s := spine.Series{
		Modality: "CT", Spacing: segment.Spacing{Slice: 1, Row: 1, Column: 1}, SliceThicknessMm: 1, Dims: segment.Dims{Slices: side, Rows: side, Columns: side},
		RowDirection: Vec{1, 0, 0}, ColumnDirection: Vec{0, 1, 0}, SliceDirection: Vec{0, 0, 1}, Origin: Vec{-20, -20, -20},
	}
	m := &bodyphantom.Memory{Dims: s.Dims, FailAt: -1, Values: make([]int16, side*side*side)}
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- noise of a drawn picture that is always the same
	for i := range m.Values {
		p := Vec{float64(i%side) - 20, float64(i/side%side) - 20, float64(i/side/side) - 20}
		edge := (1 - trunk.Length(Vec{p[0] / radius[0], p[1] / radius[1], p[2] / radius[2]})) * min(radius[0], radius[1], radius[2])
		part := max(0, min(1, edge+0.5))
		m.Values[i] = int16(part*objectHu + (1-part)*tissueHu + noise*random.NormFloat64())
	}
	s.Reader = m
	return s
}

func view(t *testing.T, s spine.Series) *View {
	t.Helper()
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	v, err := New(context.Background(), s, g, Vec{-15, -15, -15}, Vec{60, 15, 15}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func holds(v measured.Value, truth float64) bool {
	return v.Uncertainty.Low <= truth && truth <= v.Uncertainty.High
}

func TestMeasuresAnObject(t *testing.T) {
	v := view(t, drawn(Vec{7, 4, 3}, 10))
	set := make([]bool, len(v.Hu))
	for i, hu := range v.Hu {
		set[i] = hu > 200
	}
	parts := Parts(&v.Grid, set)
	if len(parts) != 1 {
		t.Fatalf("%d parts", len(parts))
	}
	f := v.Measure(parts[0], tissueHu, v.NoiseHu(-100, 200))
	for k, truth := range [3]float64{14, 8, 6} {
		if !holds(f.DiametersMm[k], truth) {
			t.Errorf("diameter %d: %+v, drawn %v", k, f.DiametersMm[k], truth)
		}
	}
	if truth := 4.0 / 3 * math.Pi * 84; !holds(f.VolumeMm3, truth) {
		t.Errorf("volume %+v, drawn %v", f.VolumeMm3, truth)
	}
	if !holds(f.MeanHu, objectHu) || f.MaxHu.Value < objectHu || trunk.Length(f.Centre.Mm) > 0.5 || f.EdgeHu < 350 || f.EdgeHu > 480 {
		t.Errorf("focus %+v", f)
	}
}

func TestNoise(t *testing.T) {
	v := view(t, drawn(Vec{3, 3, 3}, 12))
	if n := v.NoiseHu(-100, 200); n < 9 || n > 15 {
		t.Errorf("noise %v, drawn 12", n)
	}
	if n := v.NoiseHu(5000, 6000); n != 0 {
		t.Errorf("noise %v without such tissue", n)
	}
}

func TestViewPlaces(t *testing.T) {
	s := drawn(Vec{3, 3, 3}, 0)
	v := view(t, s)
	i, ok := v.Cell(Vec{3, -4, 5})
	if !ok || trunk.Length(trunk.Minus(v.Place(i), Vec{3, -4, 5})) > 1e-9 || v.AtEdge(i, 2) {
		t.Errorf("cell %d %v at %v", i, ok, v.Place(i))
	}
	if _, ok := v.Cell(Vec{100, 0, 0}); ok {
		t.Error("a cell outside the view")
	}
	if !v.AtEdge(0, 0) {
		t.Error("the first cell lies at the edge")
	}
	if v.InPlaneMm != 1 || v.SliceMm != 1 || math.Abs(v.Resolution(Vec{0, 0, 1})-1) > 1e-9 {
		t.Errorf("resolution %v %v", v.InPlaneMm, v.SliceMm)
	}
	g, _ := trunk.NewGeometry(s)
	low, high := Vec{-15, -15, -15}, Vec{15, 15, 15}
	if need := Bytes(g, low, high, 1, 4); need < 6*29*29*29 || need > MostBytes(g, 30, 30, 30, 1, 4) {
		t.Errorf("needs %d, at most %d", need, MostBytes(g, 30, 30, 30, 1, 4))
	}
	if e1, e2 := Across(Vec{1, 0, 0}); trunk.Dot(e1, e2) != 0 || e1[0] != 0 || e2[0] != 0 {
		t.Errorf("across x: %v %v", e1, e2)
	}
}

func TestNewStops(t *testing.T) {
	s := drawn(Vec{3, 3, 3}, 0)
	g, _ := trunk.NewGeometry(s)
	low, high := Vec{-15, -15, -15}, Vec{15, 15, 15}
	if v, err := New(context.Background(), s, g, Vec{100, 0, 0}, Vec{120, 10, 10}, 1); err != nil || v.Grid.Count() != 0 {
		t.Errorf("beyond the series: %v", err)
	}
	for n := range 50 {
		ctx := &bodyphantom.Countdown{Context: context.Background()}
		ctx.Left.Store(int64(n))
		if _, err := New(ctx, s, g, low, high, 1); !errors.Is(err, context.Canceled) {
			t.Errorf("after %d looks: %v", n, err)
		}
	}
	s.Reader.(*bodyphantom.Memory).FailAt = 20
	if _, err := New(context.Background(), s, g, low, high, 1); !errors.Is(err, bodyphantom.ErrRead) {
		t.Errorf("a slice that cannot be read: %v", err)
	}
}

func TestWaysGoAroundCorners(t *testing.T) {
	g := &cells.Grid{NX: 5, NY: 5, NZ: 1, Size: [3]float64{2, 2, 2}}
	set := []bool{
		true, true, true, true, true,
		false, false, false, false, true,
		true, true, true, true, true,
		false, false, false, false, false,
		true, false, false, false, false,
	}
	way := Ways(g, set, []int32{0})
	// Three cells along, over two corners, and three back.
	if want := 2 * (6 + 2*math.Sqrt2); math.Abs(float64(way[10])-want) > 1e-3 {
		t.Errorf("way %v, want %v", way[10], want)
	}
	if way[20] != Unreached {
		t.Error("a cell without a way is reached")
	}
	if parts := Parts(g, set); len(parts) != 2 {
		t.Errorf("%d parts", len(parts))
	}
}

func TestAShorterWayReplacesALongerOne(t *testing.T) {
	g := &cells.Grid{NX: 2, NY: 2, NZ: 2, Size: [3]float64{1, 1, 1}}
	set := make([]bool, g.Count())
	first, second, last := g.Index(0, 0, 0), g.Index(1, 1, 0), g.Index(1, 1, 1)
	set[first], set[second], set[last] = true, true, true
	from := []int32{int32(first), int32(second)} // #nosec G115 -- cells of a grid of eight
	if ways := Ways(g, set, from); ways[last] != 1 {
		t.Errorf("the way is %v long", ways[last])
	}
	if mm := (&View{}).extent(nil, Vec{1, 0, 0}); mm != 0 {
		t.Errorf("nothing is %v mm long", mm)
	}
}
