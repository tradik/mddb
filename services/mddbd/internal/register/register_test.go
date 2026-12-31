package register

import (
	"context"
	"errors"
	"math"
	"testing"

	"mddb/internal/segment"
)

// organ says whether a place, relative to the centre of the organ, is in it: a
// kidney with a hollow on one side and a flat back.
func organ(p Vec) bool {
	x, y, z := p[0]/28, p[1]/22, p[2]/52
	if x*x+y*y+z*z > 1 || p[1] > 16 {
		return false
	}
	hollow := Vec{p[0] + 26, p[1], p[2] - 6}
	return length(hollow) > 13
}

// scene is a scan of an organ that was moved by moved from its place around the
// centre of the field.
func scene(voxel float64, slices int, moved Rigid, in func(Vec) bool) (*Frame, *segment.Mask) {
	f := &Frame{
		Dims:   segment.Dims{Slices: slices, Rows: int(120 / voxel), Columns: int(120 / voxel)},
		Origin: Vec{-60, -60, -80}, Steps: [3]Vec{{voxel, 0, 0}, {0, voxel, 0}, {0, 0, 2}},
	}
	mask, _ := segment.NewMask(f.Dims)
	back := moved.Inverse()
	for s := range f.Dims.Slices {
		for r := range f.Dims.Rows {
			for c := range f.Dims.Columns {
				if in(back.Apply(f.Place(float64(s), float64(r), float64(c)))) {
					mask.Add(s, segment.Run{Row: r, Start: c, End: c + 1})
				}
			}
		}
	}
	return f, mask
}

func shapeOf(t *testing.T, f *Frame, mask *segment.Mask) *Shape {
	t.Helper()
	s, err := NewShape(t.Context(), f, mask)
	if err != nil || s == nil {
		t.Fatal(s, err)
	}
	return s
}

func fitOf(t *testing.T, reference, moving *Shape) Fit {
	t.Helper()
	fit, err := NewFit(t.Context(), reference, moving)
	if err != nil {
		t.Fatal(err)
	}
	return fit
}

// near requires that two movements take the organ to the same place.
func near(t *testing.T, got, want Rigid, mm float64) {
	t.Helper()
	for _, p := range []Vec{{25, 0, 0}, {0, 20, 0}, {0, 0, 50}, {0, 0, -50}, {-20, -10, 10}} {
		if off := length(sub(got.Apply(p), want.Apply(p))); off > mm {
			t.Errorf("%v lands %.1f mm away", p, off)
		}
	}
}

func TestFitFindsAKnownMovement(t *testing.T) {
	f, mask := scene(1.5, 80, Identity(), organ)
	reference := shapeOf(t, f, mask)
	for name, moved := range map[string]Rigid{
		"nothing":      Identity(),
		"a breath":     {Turn: Identity().Turn, Move: Vec{3, -5, 18}},
		"a turn":       Turning(Vec{0.1, 0.05, 0.3}, Vec{}),
		"both":         Turning(Vec{-0.35, 0.1, 0.1}, Vec{5, 0, 0}).Then(Rigid{Turn: Identity().Turn, Move: Vec{-8, 6, -11}}),
		"a large turn": Turning(Vec{0, 0.6, 0.2}, Vec{}),
	} {
		t.Run(name, func(t *testing.T) {
			f, mask := scene(1.5, 80, moved, organ)
			fit := fitOf(t, reference, shapeOf(t, f, mask))
			near(t, moved.Then(fit.ToReference), Identity(), 2)
			if !fit.Reliable || fit.MeanMm > 1 || fit.P95Mm > 2 {
				t.Errorf("%+v", fit)
			}
			o, err := CompareOutlines(t.Context(), reference, shapeOf(t, f, mask), fit)
			if err != nil || o.Dice < 0.96 || len(o.Grown.Places)+len(o.Shrunk.Places) != 0 {
				t.Errorf("%+v %v", o, err)
			}
		})
	}
}

func TestOutlineSaysWhereAnOrganChanged(t *testing.T) {
	f, mask := scene(1.5, 80, Identity(), organ)
	reference := shapeOf(t, f, mask)
	lump := Vec{24, 0, 28}
	moved := Turning(Vec{0, 0, 0.2}, Vec{}).Then(Rigid{Turn: Identity().Turn, Move: Vec{4, 0, 9}})
	f, mask = scene(1.5, 80, moved, func(p Vec) bool { return organ(p) || length(sub(p, lump)) < 11 })
	larger := shapeOf(t, f, mask)
	fit := fitOf(t, reference, larger)
	if !fit.Reliable {
		t.Errorf("%+v", fit)
	}
	o, err := CompareOutlines(t.Context(), reference, larger, fit)
	if err != nil || len(o.Grown.Places) != 1 || length(sub(o.Grown.Places[0].Centre, lump)) > 8 || o.Grown.Places[0].MaxMm < 6 || len(o.Shrunk.Places) != 0 {
		t.Fatalf("%+v %v", o, err)
	}
	back := fitOf(t, larger, reference)
	if o, err = CompareOutlines(t.Context(), larger, reference, back); err != nil || len(o.Shrunk.Places) != 1 || len(o.Grown.Places) != 0 {
		t.Errorf("the other way: %+v %v", o, err)
	}
	if larger.VolumeMl() <= reference.VolumeMl() {
		t.Error("the volume did not grow")
	}
	set, by := make([]bool, len(reference.set)), make([]float32, len(reference.set))
	for _, cell := range []int{0, 5, 6} {
		set[cell], by[cell] = true, 9
	}
	if c := reference.change(set, by); len(c.Places) != 2 || c.Places[0].Centre[0] < c.Places[1].Centre[0] {
		t.Errorf("order: %+v", c)
	}
}

func TestFitOfDifferentOrgansIsNotReliable(t *testing.T) {
	f, mask := scene(2, 80, Identity(), organ)
	reference := shapeOf(t, f, mask)
	f, mask = scene(2, 80, Identity(), func(p Vec) bool { return math.Abs(p[0]) < 45 && math.Abs(p[1]) < 10 && math.Abs(p[2]) < 20 })
	if fit := fitOf(t, reference, shapeOf(t, f, mask)); fit.Reliable {
		t.Errorf("%+v", fit)
	}
}

// A scan that ends inside the organ shows only its lower part.
func TestFitOfACutOrgan(t *testing.T) {
	f, mask := scene(1.5, 80, Identity(), organ)
	reference := shapeOf(t, f, mask)
	moved := Rigid{Turn: Identity().Turn, Move: Vec{2, 3, 12}}
	f, mask = scene(1.5, 58, moved, organ)
	fit := fitOf(t, reference, shapeOf(t, f, mask))
	near(t, moved.Then(fit.ToReference), Identity(), 4)
	if !fit.Reliable {
		t.Errorf("%+v", fit)
	}
	// Nothing of the surface is left when the organ goes through the scan.
	f, mask = scene(4, 3, Identity(), func(Vec) bool { return true })
	if fit := fitOf(t, reference, shapeOf(t, f, mask)); fit.Reliable {
		t.Errorf("%+v", fit)
	}
	through := shapeOf(t, f, mask)
	through.surface, through.centre = nil, Vec{}
	if fit := fitOf(t, through, through); fit.Reliable || fit.MeanMm != 0 {
		t.Errorf("without surfaces: %+v", fit)
	}
}

func TestCubeLiesOnTheReference(t *testing.T) {
	value := func(p Vec) int16 { return int16(4*p[0] + 2*p[1] + 3*p[2]) }
	f, mask := scene(1.5, 80, Identity(), organ)
	cube := CubeAround(f, mask, 10, 1, 160)
	if cube.Spacing != 1 || cube.Count[2] < 120 || cube.Count[2] > 128 {
		t.Fatalf("%+v", cube)
	}
	if small := CubeAround(f, mask, 10, 1, 32); small.Count[2] != 32 || small.Spacing < 3 {
		t.Errorf("%+v", small)
	}
	moved := Turning(Vec{0, 0.1, 0.2}, Vec{}).Then(Rigid{Turn: Identity().Turn, Move: Vec{3, 2, -7}})
	g, movedMask := scene(1.5, 80, moved, organ)
	back := moved.Inverse()
	source := cube.SourceFor(g, moved)
	reader := drawn{g, func(p Vec) int16 { return value(back.Apply(p)) }, nil}
	if err := source.Load(t.Context(), reader); err != nil || source.Bytes() < int64(2*len(source.part.Values)) {
		t.Fatal(err)
	}
	values, err := cube.Fill(t.Context(), source)
	if err != nil || len(values) != cube.Voxels() {
		t.Fatal(err)
	}
	bits, err := cube.FillMask(t.Context(), g, moved, movedMask)
	if err != nil {
		t.Fatal(err)
	}
	wrong, checked := 0, 0
	for i, v := range values {
		x, y, z := i%cube.Count[0], i/cube.Count[0]%cube.Count[1], i/(cube.Count[0]*cube.Count[1])
		p := cube.at(x, y, z)
		if v != Outside && math.Abs(float64(v)-float64(value(p))) > 4 {
			t.Fatalf("%v: %d, want %d", p, v, value(p))
		}
		if v != Outside {
			checked++
		}
		if (bits[i] == 1) != organ(p) {
			wrong++
		}
	}
	if checked < len(values)/2 || wrong > len(values)/50 {
		t.Errorf("%d of %d values, %d cells of the mask wrong", checked, len(values), wrong)
	}
	far := cube.SourceFor(g, Rigid{Turn: Identity().Turn, Move: Vec{0, 0, 5000}})
	if err := far.Load(t.Context(), reader); err != nil {
		t.Fatal(err)
	}
	if v, ok := far.Sample(Vec{}); ok || v != Outside {
		t.Errorf("beyond the scan: %g", v)
	}
	broken := errors.New("broken")
	if err := source.Load(t.Context(), drawn{g, value, broken}); !errors.Is(err, broken) {
		t.Error(err)
	}
}

// drawn is a scan of a function of the place.
type drawn struct {
	f     *Frame
	value func(Vec) int16
	err   error
}

func (d drawn) ReadSlice(_ context.Context, index int, dst []int16) error {
	for i := range dst {
		dst[i] = d.value(d.f.Place(float64(index), float64(i/d.f.Dims.Columns), float64(i%d.f.Dims.Columns)))
	}
	return d.err
}

func TestEndsOfTheContext(t *testing.T) {
	f, mask := scene(3, 80, Identity(), organ)
	s := shapeOf(t, f, mask)
	cube := CubeAround(f, mask, 5, 4, 160)
	source := cube.SourceFor(f, Identity())
	if err := source.Load(t.Context(), drawn{f, func(Vec) int16 { return 0 }, nil}); err != nil {
		t.Fatal(err)
	}
	works := map[string]func(context.Context) error{
		"shape": func(ctx context.Context) error { _, err := NewShape(ctx, f, mask); return err },
		"fit":   func(ctx context.Context) error { _, err := NewFit(ctx, s, s); return err },
		"outline": func(ctx context.Context) error {
			_, err := CompareOutlines(ctx, s, s, Fit{ToReference: Identity()})
			return err
		},
		"cube": func(ctx context.Context) error { _, err := cube.Fill(ctx, source); return err },
		"mask": func(ctx context.Context) error { _, err := cube.FillMask(ctx, f, Identity(), mask); return err },
	}
	for name, work := range works {
		for _, left := range []int{0, 5} {
			if err := work(&countdown{t.Context(), left}); !errors.Is(err, context.Canceled) {
				t.Errorf("%s after %d looks: %v", name, left, err)
			}
		}
	}
	for left := range 200 {
		if _, err := NewShape(&countdown{t.Context(), left}, f, mask); err == nil {
			break
		}
	}
	empty, _ := segment.NewMask(f.Dims)
	if s, err := NewShape(t.Context(), f, empty); s != nil || err != nil || ShapeBytes(f, empty) != 0 || ShapeBytes(f, mask) == 0 {
		t.Error("a shape of nothing")
	}
}

// countdown is a context that is cancelled after some looks at it.
type countdown struct {
	context.Context
	left int
}

func (c *countdown) Err() error {
	if c.left--; c.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestMovements(t *testing.T) {
	r := Turning(Vec{0, 0, math.Pi / 2}, Vec{1, 0, 0})
	if got := r.Apply(Vec{2, 0, 0}); length(sub(got, Vec{1, 1, 0})) > 1e-9 {
		t.Errorf("a quarter turn: %v", got)
	}
	if d := r.Degrees(); math.Abs(d-90) > 1e-9 {
		t.Error(d)
	}
	m := r.Matrix()
	if m[15] != 1 || m[3] != r.Move[0] || m[4] != r.Turn[1][0] {
		t.Errorf("%v", m)
	}
}

func TestReportOf(t *testing.T) {
	moving := &Shape{centre: Vec{10, 0, 0}}
	moved := Identity()
	moved.Move = Vec{1.26, 0, -2}
	got := ReportOf(Fit{ToReference: moved, MeanMm: 0.123, P95Mm: 1.239, Reliable: true}, moving)
	if got.Status != StatusRegistered || got.MeanMm != 0.12 || got.P95Mm != 1.24 || got.RotationDegrees != 0 || got.TranslationMm != (Vec{1.3, 0, -2}) {
		t.Errorf("%+v", got)
	}
	if got := ReportOf(Fit{ToReference: moved}, moving); got.Status != StatusUnreliable {
		t.Errorf("%+v", got)
	}
	if Distance(Vec{1, 2, 3}, Vec{1, 5, 7}) != 5 {
		t.Error("the distance")
	}
}

func TestPartIndices(t *testing.T) {
	f := &Frame{Dims: segment.Dims{Slices: 10, Rows: 20, Columns: 30}, Steps: [3]Vec{{0.5, 0, 0}, {0, 1, 0}, {0, 0, 2}}}
	if slice, row, column := f.Spacing(); slice != 2 || row != 1 || column != 0.5 {
		t.Errorf("%v %v %v", slice, row, column)
	}
	box := f.Around(segment.Box{Slices: segment.Range{Start: 4, End: 5}, Rows: segment.Range{Start: 1, End: 3}, Columns: segment.Range{Start: 10, End: 12}}, 3)
	want := segment.Box{Slices: segment.Range{Start: 2, End: 7}, Rows: segment.Range{Start: 0, End: 7}, Columns: segment.Range{Start: 3, End: 19}}
	if box != want {
		t.Fatalf("%+v", box)
	}
	p := &Part{Box: box}
	for _, v := range []segment.Voxel{{Slice: 2, Row: 0, Column: 3}, {Slice: 4, Row: 5, Column: 18}, {Slice: 6, Row: 6, Column: 18}} {
		if got := p.Voxel(p.Index(v.Slice, v.Row, v.Column)); got != v {
			t.Errorf("%+v became %+v", v, got)
		}
	}
}
