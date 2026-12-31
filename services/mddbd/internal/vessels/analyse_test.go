package vessels

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/segment"
)

// coarse is a trunk that is analysed in a moment, with its aorta.
var coarse = sync.OnceValue(func() Input {
	s := arterial().scan(supine, cubes(2))
	a, err := aorta.Analyse(context.Background(), s, aorta.Options{})
	if err != nil {
		panic(err)
	}
	return Input{Series: s, Aorta: a, Organs: organs(s)}
})

func TestInvalidInput(t *testing.T) {
	in := coarse()
	other, _ := segment.NewMask(segment.Dims{Slices: 1, Rows: 1, Columns: 1})
	noMask := *in.Aorta
	noMask.Mask = nil
	for name, x := range map[string]struct {
		in   Input
		opts Options
	}{
		"share":  {in, Options{MinCalciumShare: 1.5}},
		"NaN":    {in, Options{MaxGapMm: math.NaN()}},
		"memory": {in, Options{MaxBytes: -1}},
		"organ":  {Input{Series: in.Series, Organs: Organs{Liver: other}}, Options{}},
		"aorta":  {Input{Series: in.Series, Aorta: &noMask}, Options{}},
	} {
		if _, err := Analyse(t.Context(), x.in, x.opts); !errors.Is(err, ErrOptions) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRefusals(t *testing.T) {
	in := coarse()
	magnetic, lung := in, in
	magnetic.Series.Modality = "MR"
	lung.Aorta = nil
	lung.Series = drawn(func(Vec) float64 { return -800 }, 5, Vec{-60, -60, 0}, Vec{60, 60, 80}, supine, cubes(3))
	lung.Organs = Organs{}
	for reason, x := range map[string]struct {
		in   Input
		opts Options
	}{
		ReasonNotCT: {magnetic, Options{}}, ReasonNotInView: {lung, Options{}}, ReasonTooLarge: {in, Options{MaxBytes: 1 << 20}},
	} {
		_, err := Analyse(t.Context(), x.in, x.opts)
		var r *Refusal
		if !errors.As(err, &r) || r.Reason != reason || r.Message == "" {
			t.Errorf("%s: %v", reason, err)
		}
	}
	if err := refused(errRead); !errors.Is(err, errRead) {
		t.Errorf("another error became %v", err)
	}
}

func TestReadErrors(t *testing.T) {
	for _, known := range []bool{true, false} {
		in := coarse()
		if !known {
			in.Aorta = nil
		}
		m := *in.Series.Reader.(*memory)
		m.reads, m.failAfter = 0, 3
		in.Series.Reader = &m
		if _, err := Analyse(t.Context(), in, Options{}); !errors.Is(err, errRead) {
			t.Errorf("aorta known %v: %v", known, err)
		}
	}
}

// countdown is a context that ends after a number of looks at it.
type countdown struct {
	context.Context
	left atomic.Int64
}

func (c *countdown) Err() error {
	if c.left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

// TestCancellation ends the work at many moments, with one system to follow and
// without any.
func TestCancellation(t *testing.T) {
	const moments = 7
	quiet := native().scan(supine, cubes(2.5))
	for name, in := range map[string]Input{"arterial": coarse(), "none": {Series: quiet, Aorta: arterialAt(t, quiet)}} {
		all := &countdown{Context: context.Background()}
		all.left.Store(math.MaxInt64)
		if _, err := Analyse(all, in, Options{}); err != nil {
			t.Fatal(err)
		}
		looks := math.MaxInt64 - all.left.Load()
		for part := range int64(moments) {
			ctx := &countdown{Context: context.Background()}
			ctx.left.Store(looks * part / moments)
			if _, err := Analyse(ctx, in, Options{}); !errors.Is(err, context.Canceled) {
				t.Fatalf("%s after %d of %d looks: %v", name, part, moments, err)
			}
		}
	}
}

func TestBytes(t *testing.T) {
	in := coarse()
	long := in.Series
	long.Dims, long.Spacing = segment.Dims{Slices: 1200, Rows: 512, Columns: 512}, segment.Spacing{Slice: 0.6, Row: 0.8, Column: 0.8}
	if small, large := Bytes(in.Series), Bytes(long); small >= large || large > DefaultMaxBytes {
		t.Errorf("%d and %d bytes", small, large)
	}
}

// TestThickSlices also has a mask of a kidney that is too small for layers.
func TestThickSlices(t *testing.T) {
	s := arterial().scan(supine, segment.Spacing{Slice: 4, Row: 2, Column: 2})
	d := mustAnalyse(t, Input{Series: s, Organs: Organs{LeftKidney: mask(s, [2]Vec{{72, -14, 106}, {5, 5, 5}})}}, Options{})
	if d.TreeAvailable || d.TreeReason != ReasonThickSlices || !strings.Contains(d.TreeStatement, "4.0 mm") || len(d.Contrast.Kidneys) != 0 {
		t.Errorf("tree %v %s %s", d.TreeAvailable, d.TreeReason, d.TreeStatement)
	}
	if len(d.system(Arterial).Segments) != 1 || d.system(Portal).Reason != ReasonThickSlices {
		t.Error("the aorta is missing, or the portal system has another reason")
	}
}

func mustAnalyse(t *testing.T, in Input, opts Options) *drawing {
	t.Helper()
	v, err := Analyse(t.Context(), in, opts)
	if err != nil {
		t.Fatal(err)
	}
	return &drawing{series: in.Series, organs: in.Organs, Vessels: v}
}

func TestWeakContrast(t *testing.T) {
	p := arterial()
	p.artery, p.pipes = 112, nil
	p.arteries()
	p.veins()
	d := mustAnalyse(t, Input{Series: p.scan(supine, cubes(2.5))}, Options{})
	if d.TreeAvailable || d.TreeReason != ReasonWeakContrast {
		t.Errorf("tree %v %s", d.TreeAvailable, d.TreeReason)
	}
}

// TestHeartAndNoCava takes all of the aorta for its arch, where vessels move, and
// has fat in the place of the vena cava.
func TestHeartAndNoCava(t *testing.T) {
	p := arterial()
	p.vein, p.pipes = fatHu, nil
	p.arteries()
	p.change("renalRight", func(v *pipe) { v.middle, v.at, v.wide = -2, 0.45, 4 })
	in := Input{Series: p.scan(supine, cubes(1.5))}
	a := *arterialAt(t, in.Series)
	a.Stations = slices.Clone(a.Stations)
	for i := range a.Stations {
		a.Stations[i].Zone = aorta.ZoneArch
	}
	a.Bifurcation = nil
	in.Aorta = &a
	d := mustAnalyse(t, in, Options{})
	if d.VenaCava != nil || d.Contrast.VenaCavaHu != nil || d.system(Venous).Reason != ReasonNotFound {
		t.Error("a vena cava was invented")
	}
	d.nothingMarked(t)
	all := strings.Join(d.Warnings, " ")
	for _, part := range []string{"near the heart", "vena cava does not show", "aorta divides does not show"} {
		if !strings.Contains(all, part) {
			t.Errorf("no warning says %q: %v", part, d.Warnings)
		}
	}
}

// TestMetal has a piece of metal beside a narrowed artery and noisy images.
func TestMetal(t *testing.T) {
	p := arterial()
	p.noise = 27
	p.change("renalRight", func(v *pipe) { v.middle, v.at, v.wide = -2, 0.45, 4 })
	p.extra = func(at Vec) (float64, bool) { return 3000, distance(at, Vec{-37, -16, 108}) < 4 }
	s := p.scan(supine, cubes(1.5))
	d := mustAnalyse(t, Input{Series: s, Organs: organs(s)}, Options{})
	near := 0
	for _, x := range d.system(Arterial).Segments {
		for _, st := range x.Stations {
			if st.Disturbed == DisturbedMetal {
				near++
			}
		}
	}
	for _, r := range d.PlacesToReview {
		if r.Centre.Mm[0] < 0 {
			t.Errorf("%s is marked beside metal at %v", r.Kind, r.Centre.Mm)
		}
	}
	all := strings.Join(d.Warnings, " ")
	if near == 0 || !strings.Contains(all, "metal") || !strings.Contains(all, "noisy") {
		t.Errorf("%d stations near metal, warnings %v", near, d.Warnings)
	}
}
