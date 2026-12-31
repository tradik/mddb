package bodycomp

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

var spacing = segment.Spacing{Slice: 5, Row: 1.5, Column: 1.5}

func scan(b *bodyphantom.Body, how bodyphantom.Lying) Input {
	return Input{
		Series: b.Scan(bodyphantom.Scanner{Lying: how, Spacing: spacing}),
		Spine:  bodyphantom.Levels(0, "L2", "L3", "L4"),
	}
}

func analysed(t *testing.T, in Input) *Body {
	t.Helper()
	b, err := Analyse(t.Context(), in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// holds checks that the truth lies in the interval and close to the value.
func holds(t *testing.T, name string, v measured.Value, truth, tolerance float64) {
	t.Helper()
	if truth < v.Uncertainty.Low || truth > v.Uncertainty.High {
		t.Errorf("%s: %.1f is not in %.1f to %.1f", name, truth, v.Uncertainty.Low, v.Uncertainty.High)
	}
	if math.Abs(v.Value-truth) > tolerance {
		t.Errorf("%s is %.1f, want %.1f ± %.1f", name, v.Value, truth, tolerance)
	}
}

// ellipseLength is Ramanujan's formula.
func ellipseLength(a, b float64) float64 {
	return math.Pi * (3*(a+b) - math.Sqrt((3*a+b)*(a+3*b)))
}

func TestMeasures(t *testing.T) {
	for name, how := range map[string]bodyphantom.Lying{
		PositionSupine: bodyphantom.Supine, PositionProne: bodyphantom.Prone, PositionLeftSide: bodyphantom.LeftDown, PositionRightSide: bodyphantom.RightDown,
	} {
		p := bodyphantom.New()
		p.Arms, p.Table, p.Noise, p.Low, p.High = true, true, 10, -30, 30
		b := analysed(t, scan(p, how))
		r := b.Reference
		if b.Position != name || !b.ArmsBeside || b.OutlineCut || !r.LevelCertain || r.Basis != BasisVertebra || r.Level != "L3" || r.ZMm != 0 {
			t.Errorf("%s: %+v, position %s, arms %v, cut %v", name, r.Basis, b.Position, b.ArmsBeside, b.OutlineCut)
		}
		m := r.Slab
		holds(t, name+" area", m.BodyAreaCm2, math.Pi*160*110/100, 6)
		holds(t, name+" circumference", m.CircumferenceMm, ellipseLength(160, 110), 4)
		holds(t, name+" depth", m.AnteroposteriorMm, 220, 2)
		holds(t, name+" width", m.TransverseMm, 320, 2)
		holds(t, name+" subcutaneous", m.SubcutaneousFatCm2, p.AreaCm2(0, bodyphantom.SubcutaneousFat), 8)
		holds(t, name+" visceral", m.VisceralFatCm2, p.AreaCm2(0, bodyphantom.VisceralFat), 25)
		holds(t, name+" muscle", m.MuscleCm2, p.AreaCm2(0, bodyphantom.Muscle), 14)
		holds(t, name+" density", *m.MuscleHu, 50, 3)
		if want := m.VisceralFatCm2.Value / m.SubcutaneousFatCm2.Value; math.Abs(m.VisceralToSubcutaneous.Value-want) > 0.01 {
			t.Errorf("%s: ratio %v, want %.2f", name, m.VisceralToSubcutaneous, want)
		}
		if n := b.Classes[ClassSubcutaneous].Count(); math.Abs(float64(n)*1.5*1.5/100-m.SubcutaneousFatCm2.Value) > 8 {
			t.Errorf("%s: %d voxels of subcutaneous fat", name, n)
		}
		if _, err := json.Marshal(b); err != nil {
			t.Error(err)
		}
	}
}

// A wide gap in the wall does not open the belly, and coronal slices give the
// same areas.
func TestGapAndCoronal(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High, p.Gap = -30, 30, 60
	want := p.AreaCm2(0, bodyphantom.VisceralFat)
	in := scan(p, bodyphantom.Supine)
	open := analysed(t, in).Reference.Slab
	holds(t, "visceral", open.VisceralFatCm2, want, 25)
	p.Gap = 0
	in.Series = p.Scan(bodyphantom.Scanner{Lying: bodyphantom.Coronal, Spacing: segment.Spacing{Slice: 1.5, Row: 2, Column: 1.5}})
	b := analysed(t, in)
	holds(t, "coronal visceral", b.Reference.Slab.VisceralFatCm2, want, 25)
	if b.Position != PositionUnknown || b.Classes[ClassMuscle].Count() == 0 {
		t.Errorf("position %s", b.Position)
	}
}

func TestCutOutline(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High = -20, 20
	in := scan(p, bodyphantom.Supine)
	for name, c := range map[string]struct {
		round float64
		deep  bool
	}{"skin": {154, false}, "muscle": {128, true}} {
		in.Series = p.Scan(bodyphantom.Scanner{
			Lying: bodyphantom.Supine, Spacing: spacing, From: Vec{-170, -130, -20}, To: Vec{170, 130, 20}, Round: c.round, Filling: -2000,
		})
		b := analysed(t, in)
		m := b.Reference.Slab
		if !b.OutlineCut || !m.OutlineCut || !m.BodyAreaCm2.LowerBound || !m.SubcutaneousFatCm2.LowerBound || m.VisceralFatCm2.LowerBound != c.deep {
			t.Errorf("%s: cut %v, visceral fat is a lower bound: %v", name, b.OutlineCut, m.VisceralFatCm2.LowerBound)
		}
		if m.VisceralToSubcutaneous != nil || !b.Totals.BodyMl.LowerBound || m.BodyAreaCm2.Value >= math.Pi*160*110/100 {
			t.Errorf("%s: %+v", name, m)
		}
	}
}

// The level comes from the first landmark the scan has.
func TestLevel(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High, p.CrestZ, p.LungZ = -90, 90, -55, 50
	in := scan(p, bodyphantom.Supine)
	unsure := bodyphantom.Levels(0, "L2", "L3", "L4")
	unsure.LabelsCertain = false
	in.Spine = unsure
	if b := analysed(t, in); b.Reference.Basis != BasisIliacCrest || math.Abs(b.Reference.ZMm+10) > 6 || b.Reference.LevelCertain {
		t.Errorf("%s at %.0f", b.Reference.Basis, b.Reference.ZMm)
	}
	in.KidneyLowerPolesMm = []float64{-30, -40}
	if b := analysed(t, in); b.Reference.Basis != BasisKidneyPoles || b.Reference.ZMm != -35 {
		t.Errorf("%s at %.0f", b.Reference.Basis, b.Reference.ZMm)
	}
	in.KidneyLowerPolesMm, in.Spine = []float64{-300}, nil
	b := analysed(t, in)
	if b.Reference.Basis != BasisIliacCrest {
		t.Errorf("%s", b.Reference.Basis)
	}
	holds(t, "visceral without levels", b.Reference.Slab.VisceralFatCm2, p.AreaCm2(-10, bodyphantom.VisceralFat), 25)
	if b.Totals.UpperZMm > 55 || b.Totals.UpperZMm < 40 || b.Profile[0].Counted || !b.Profile[6].Counted {
		t.Errorf("the chest is counted up to %.0f", b.Totals.UpperZMm)
	}
	p.CrestZ, p.NoSpine, p.Low, p.High = math.Inf(-1), true, -30, 30
	yes := true
	in = scan(p, bodyphantom.Supine)
	in.Spine, in.ContrastAgent, in.Position = nil, &yes, PositionProne
	b = analysed(t, in)
	if b.Reference.Basis != BasisMiddle || len(b.Warnings) != 3 || b.Position != PositionProne {
		t.Errorf("%s, %q", b.Reference.Basis, b.Warnings)
	}
}

// Where the bone does not show in a plane, the column of the others is taken.
func TestColumnFromOtherPlanes(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High = -30, 30
	s := p.Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: spacing})
	m := s.Reader.(*bodyphantom.Memory)
	for i := range 2 * m.Dims.Rows * m.Dims.Columns {
		if m.Values[i] == 600 {
			m.Values[i] = 100
		}
	}
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	planes, err := trunk.NewPlanes(t.Context(), s, g, trunk.Everything)
	if err != nil {
		t.Fatal(err)
	}
	all := columns(planes, nil, DefaultBoneHu)
	for _, z := range []int{0, 6} {
		if c := all[z]; !c.known || math.Abs(c.x) > 2 || math.Abs(c.front-28) > 4 {
			t.Errorf("plane %d: %+v", z, c)
		}
	}
	if c := columns(planes, &spine.Spine{Centreline: []spine.Place{{Mm: Vec{3, 45, 0}}}}, 200)[0]; c.x != 3 || c.back != 62 {
		t.Errorf("%+v", c)
	}
}

func TestRefusals(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High = -10, 10
	good := scan(p, bodyphantom.Supine)
	reason := func(in Input, o Options) string {
		t.Helper()
		_, err := Analyse(t.Context(), in, o)
		var r *trunk.Refusal
		if !errors.As(err, &r) {
			t.Fatalf("%v is no refusal", err)
		}
		return r.Reason
	}
	mr := good
	mr.Series.Modality = "MR"
	if reason(mr, Options{}) != trunk.ReasonNotCT || Bytes(mr) != 0 {
		t.Error("an MR series is measured")
	}
	if reason(good, Options{MaxBytes: 1000}) != trunk.ReasonTooLarge {
		t.Error("the memory is not bounded")
	}
	p.LungZ = math.Inf(-1)
	if reason(scan(p, bodyphantom.Supine), Options{}) != trunk.ReasonNoBody {
		t.Error("a chest is measured")
	}
	air := good
	air.Series = p.Scan(bodyphantom.Scanner{Lying: bodyphantom.Supine, Spacing: spacing, From: Vec{170, -100, -10}, To: Vec{230, 0, 10}})
	if reason(air, Options{}) != trunk.ReasonNoBody {
		t.Error("air is measured")
	}
	for _, o := range []Options{
		{FatHu: &Band{0, -10}}, {MuscleHu: &Band{100, 5000}}, {FatHu: &Band{-190, 0}}, {SlabMm: -1}, {BoneHu: math.NaN()}, {Factor: 100},
	} {
		if _, err := Analyse(t.Context(), good, o); !errors.Is(err, trunk.ErrOptions) {
			t.Errorf("%+v: %v", o, err)
		}
	}
}

// A context that ends stops the work wherever it is.
func TestReadErrorAndCancel(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High = -10, 10
	in := scan(p, bodyphantom.Supine)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Analyse(ended, in, Options{}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	g, _ := trunk.NewGeometry(in.Series)
	planes, _ := trunk.NewPlanes(t.Context(), in.Series, g, trunk.Everything)
	o, _ := Options{}.resolve()
	if _, err := newStack(ended, planes, make([]column, planes.Grid.NZ), &o); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := masks(ended, planes, nil, 0); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	for left := int64(0); ; left++ {
		counted := &bodyphantom.Countdown{Context: t.Context()}
		counted.Left.Store(left)
		_, err := Analyse(counted, in, Options{})
		if err == nil {
			break
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	in.Series.Reader.(*bodyphantom.Memory).FailAt = 2
	if _, err := Analyse(t.Context(), in, Options{}); !errors.Is(err, bodyphantom.ErrRead) {
		t.Error(err)
	}
}

type Vec = trunk.Vec
