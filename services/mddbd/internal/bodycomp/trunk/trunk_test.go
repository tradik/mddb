package trunk

import (
	"context"
	"errors"
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

var coarse = segment.Spacing{Slice: 5, Row: 2, Column: 2}

func planesOf(t *testing.T, s spine.Series) *Planes {
	t.Helper()
	g, err := NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPlanes(t.Context(), s, g, Everything)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *Planes) areaCm2(z int) float64 {
	n := 0
	for _, in := range p.Grid.Layer(p.Body, z) {
		if in {
			n++
		}
	}
	return float64(n) * p.Grid.Size[0] * p.Grid.Size[1] / 100
}

func short() *bodyphantom.Body {
	b := bodyphantom.New()
	b.Low, b.High = -10, 10
	return b
}

// The outline is that of the trunk however the patient lies, with arms beside it
// and the table under it.
func TestOutline(t *testing.T) {
	want := math.Pi * 160 * 110 / 100
	for name, how := range map[string]bodyphantom.Lying{
		"supine": bodyphantom.Supine, "prone": bodyphantom.Prone, "left": bodyphantom.LeftDown, "right": bodyphantom.RightDown, "coronal": bodyphantom.Coronal,
	} {
		b := short()
		b.Arms, b.Table = true, true
		p := planesOf(t, b.Scan(bodyphantom.Scanner{Lying: how, Spacing: coarse}))
		z := p.Grid.NZ / 2
		if got := p.areaCm2(z); math.Abs(got-want) > 0.02*want {
			t.Errorf("%s: area %.0f cm², want %.0f", name, got, want)
		}
		if p.ArmsCm2[z] < 50 || p.Legs[z] || p.CutMm(z) != 0 {
			t.Errorf("%s: arms %.0f cm², legs %v, cut %.0f mm", name, p.ArmsCm2[z], p.Legs[z], p.CutMm(z))
		}
	}
}

func TestLegsAndNothing(t *testing.T) {
	b := short()
	b.LegZ = math.Inf(1)
	p := planesOf(t, b.Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: coarse}))
	if want := 2 * math.Pi * 49; !p.Legs[1] || math.Abs(p.areaCm2(1)-want) > 0.03*want {
		t.Errorf("legs %v, area %.0f, want %.0f", p.Legs[1], p.areaCm2(1), want)
	}
	empty := bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: coarse, From: Vec{-60, -130, -10}, To: Vec{60, -112, 10}}
	if p := planesOf(t, b.Scan(empty)); p.areaCm2(0) != 0 {
		t.Error("air has an outline")
	}
}

// A bump of the trunk stays with it.
func TestBump(t *testing.T) {
	g := Planes{Grid: grid(120, 80, 1)}
	set := make([]bool, g.Grid.Count())
	for i := range set {
		x, y, _ := g.Grid.Place(i)
		set[i] = x > 5 && x < 80 && y > 5 && y < 75 || x >= 80 && x < 108 && y > 25 && y < 53
	}
	at := func(x, y int) int32 { return int32(g.Grid.Index(x, y, 0)) } // #nosec G115 -- a small grid
	parts := [][]int32{{at(40, 40)}, {at(95, 39)}}
	if x, y := g.Cell(121); x != 1.5 || y != 1.5 {
		t.Errorf("cell 121 is at %g, %g", x, y)
	}
	areas, owner, group := divide(&g.Grid, set, parts)
	if group[0] != group[1] || areas[0] <= areas[1] || owner[0] != -1 {
		t.Errorf("areas %v, groups %v", areas, group)
	}
}

func TestCutOff(t *testing.T) {
	b := short()
	b.Bubbles = []bodyphantom.Ball{{Centre: Vec{40, -40, 0}, Radius: Vec{12, 12, 30}}}
	for name, how := range map[string]bodyphantom.Scanner{
		"round":   {Lying: bodyphantom.Supine, Spacing: coarse, Round: 150, Filling: -2000},
		"edge":    {Lying: bodyphantom.Supine, Spacing: coarse, From: Vec{-140, -130, -10}, To: Vec{240, 170, 10}},
		"coronal": {Lying: bodyphantom.Coronal, Spacing: coarse, From: Vec{-240, -90, -10}, To: Vec{240, 170, 10}},
	} {
		s := b.Scan(how)
		if name == "round" {
			padding := int16(-900)
			s.Padding = &padding
			s.Reader.(*bodyphantom.Memory).Values[0] = padding
		}
		p := planesOf(t, s)
		if p.CutMm(1) < cutMm || len(p.CutCells(1)) == 0 {
			t.Errorf("%s: the outline is not cut off", name)
		}
		if name == "edge" {
			if !p.CutNear(Vec{-138, 0, 0}, 8) || p.CutNear(Vec{158, 0, 0}, 8) {
				t.Error("the cut is at the wrong place")
			}
		}
	}
	// Very low values right beside the skin are not the border of the field.
	s := b.Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: coarse})
	m := s.Reader.(*bodyphantom.Memory)
	for i, v := range m.Values {
		if v == -1000 && i > 1 && i < len(m.Values)-2 && (m.Values[i-1] > -900 || m.Values[i+1] > -900) {
			m.Values[i] = -1100
		}
	}
	if p := planesOf(t, s); p.CutMm(1) != 0 {
		t.Error("an undershoot beside the skin counts as the border of the field")
	}
}

// Slices at an angle leave cells between their voxels.
func TestTiltedSlices(t *testing.T) {
	turn := 20 * math.Pi / 180
	how := bodyphantom.Lying{{1, 0, 0}, {0, math.Cos(turn), math.Sin(turn)}, {0, -math.Sin(turn), math.Cos(turn)}}
	b := bodyphantom.New()
	s := b.Scan(bodyphantom.Scanner{Lying: how, Spacing: segment.Spacing{Slice: 6, Row: 2, Column: 2}, From: Vec{-180, -130, -80}, To: Vec{180, 130, 80}})
	p := planesOf(t, s)
	if part, err := NewPlanes(t.Context(), s, p.Geometry, [2]float64{-5, 5}); err != nil || part.Grid.NZ > 4 {
		t.Errorf("%v", err)
	}
	best := 0.0
	for z := range p.Grid.NZ {
		best = max(best, p.areaCm2(z))
	}
	if want := math.Pi * 160 * 110 / 100; math.Abs(best-want) > 0.05*want {
		t.Errorf("area %.0f, want %.0f", best, want)
	}
}

func TestGeometry(t *testing.T) {
	s := short().Scan(bodyphantom.Scanner{Lying: bodyphantom.Prone, Spacing: segment.Spacing{Slice: 5, Row: 20, Column: 10}})
	g, err := NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	v := g.Voxel(g.Place(1, 2, 3.5))
	if math.Abs(v.Slice-1)+math.Abs(v.Row-2)+math.Abs(v.Column-3.5) > 1e-9 {
		t.Errorf("%+v", v)
	}
	if g.VoxelVolume() != 1000 || g.Largest() != 20 || g.Extent(Vec{0, 1, 0}) != 20 {
		t.Error("the size of a voxel is wrong")
	}
	if b := g.Box(Vec{1e4, 0, 0}, Vec{2e4, 1, 1}); size(b.Columns) != 0 {
		t.Errorf("a box outside the series has voxels: %+v", b)
	}
	for reason, spoil := range map[string]func(*spine.Series){
		ReasonNotCT:    func(s *spine.Series) { s.Modality = "MR" },
		ReasonGeometry: func(s *spine.Series) { s.ColumnDirection = s.RowDirection },
	} {
		bad := s
		spoil(&bad)
		var refusal *Refusal
		if _, err := NewGeometry(bad); !errors.As(err, &refusal) || refusal.Reason != reason || refusal.Error() == "" {
			t.Errorf("%v, want %s", err, reason)
		}
	}
}

func TestField(t *testing.T) {
	s := short().Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: coarse, Round: 150, Filling: -3000})
	g, _ := NewGeometry(s)
	box := g.Box(Vec{-200, -100, -10}, Vec{200, 100, 10})
	f, err := NewField(t.Context(), s, g, box)
	if err != nil {
		t.Fatal(err)
	}
	if hu, ok := f.At(Vec{0, SpineY, 0}); !ok || hu != 600 {
		t.Errorf("bone is %g, %v", hu, ok)
	}
	if hu, ok := f.At(Vec{-190, 0, 0}); !ok || hu != AirHu {
		t.Errorf("the filling is %g", hu)
	}
	if _, ok := f.At(Vec{0, 0, 100}); ok {
		t.Error("there is a value above the scan")
	}
	if FieldBytes(g, box) < 2*int64(len(f.Part.Values)) || PlanesBytes(g, Everything) == 0 {
		t.Error("the memory is not counted")
	}
	s.Reader.(*bodyphantom.Memory).FailAt = 1
	if _, err := NewField(t.Context(), s, g, box); !errors.Is(err, bodyphantom.ErrRead) {
		t.Error(err)
	}
	if _, err := NewPlanes(t.Context(), s, g, Everything); !errors.Is(err, bodyphantom.ErrRead) {
		t.Error(err)
	}
}

const SpineY = bodyphantom.SpineY

func TestHeights(t *testing.T) {
	b := bodyphantom.New()
	s := b.Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: coarse})
	g, _ := NewGeometry(s)
	p, err := NewPlanes(t.Context(), s, g, [2]float64{-6, 6})
	if err != nil || p.Grid.NZ > 5 {
		t.Fatalf("%v, %d planes", err, p.Grid.NZ)
	}
	if _, ok := p.At(Vec{0, 0, 50}); ok {
		t.Error("a place above the planes has a cell")
	}
	var refusal *Refusal
	if _, err := NewPlanes(t.Context(), s, g, [2]float64{500, 600}); !errors.As(err, &refusal) || refusal.Reason != ReasonNoBody {
		t.Error(err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewPlanes(ended, s, g, Everything); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if err := p.Each(ended, func(int) {}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestRefuseSize(t *testing.T) {
	var refusal *Refusal
	if err := RefuseSize(802<<20, 768<<20); !errors.As(err, &refusal) || refusal.Reason != ReasonTooLarge || refusal.NeedBytes != 802<<20 ||
		refusal.Message != "the series needs 802 MiB of memory, more than the 768 MiB allowed" {
		t.Errorf("%+v", refusal)
	}
}
