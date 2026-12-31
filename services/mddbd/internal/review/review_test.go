package review

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// kidney is the left one of the phantom with a hollow of fat that opens to the
// middle.
var hollow = phantom.Ellipsoid{Centre: [3]float64{54, -20, -72}, Radius: [3]float64{18, 9, 22}}

func ball(x, y, z, r float64) phantom.Ellipsoid {
	return phantom.Ellipsoid{Centre: [3]float64{x, y, z}, Radius: [3]float64{r, r, r}}
}

type drawn struct {
	shape phantom.Ellipsoid
	hu    float64
}

// draw puts shapes over the organs, the first on top.
func draw(b *phantom.Body, shapes ...drawn) *phantom.Body {
	b.Extra = func(x, y, z float64) (float64, bool) {
		for _, s := range shapes {
			if s.shape.Holds(x, y, z) {
				return s.hu, true
			}
		}
		return 0, false
	}
	return b
}

// structure marks the voxels of an organ whose values are low to high, as an
// extraction does.
func structure(t *testing.T, kind Kind, b *phantom.Body, organ string, low, high int16) *Structure {
	t.Helper()
	s, err := marked(t, t.Context(), kind, b, organ, low, high)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func marked(t *testing.T, ctx context.Context, kind Kind, b *phantom.Body, organ string, low, high int16) (*Structure, error) {
	t.Helper()
	b.Low, b.High = -150, 90
	scan := b.Scan(phantom.Supine, 1.5, 2, 150)
	f := &register.Frame{Dims: segment.Dims{Slices: scan.Slices, Rows: scan.Rows, Columns: scan.Columns}, Origin: scan.Origin,
		Steps: [3]register.Vec{{1.5, 0, 0}, {0, 1.5, 0}, {0, 0, 2}}}
	mask, err := segment.NewMask(f.Dims)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range scan.Values {
		slice, row, column := i/(scan.Rows*scan.Columns), i/scan.Columns%scan.Rows, i%scan.Columns
		p := f.Place(float64(slice), float64(row), float64(column))
		if v >= low && v <= high && phantom.Organs[organ].Holds(p[0], p[1], p[2]) {
			mask.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
		}
	}
	box, _ := mask.Bounds()
	part, err := register.LoadPart(t.Context(), scan, f.Dims, f.Around(box, MarginMm))
	if err != nil {
		t.Fatal(err)
	}
	out, err := New(ctx, kind, f, mask, part)
	if err != nil {
		return nil, err
	}
	out.Errors, err = segment.Assess(ctx, mask, scan, segment.Spacing{Slice: 2, Row: 1.5, Column: 1.5}, &segment.Edge{Min: int(low), Max: int(high)})
	return out, err
}

func kidney(t *testing.T, shapes ...drawn) *Structure {
	t.Helper()
	return structure(t, Kidney, draw(phantom.Plain(), shapes...), phantom.LeftKidney, -20, 90)
}

func foci(t *testing.T, s *Structure) Foci {
	t.Helper()
	f, err := s.DenseFoci(t.Context(), 130, 2)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func near(a, b, within float64) bool { return math.Abs(a-b) <= within }

func holds(t *testing.T, what string, got, truth, error float64) {
	t.Helper()
	if !near(got, truth, error+1e-6) || error <= 0 {
		t.Errorf("%s: %g ± %g does not hold %g", what, got, error, truth)
	}
}

func TestDenseFociOfAKidney(t *testing.T) {
	fat := drawn{hollow, -90}
	for name, c := range map[string]struct {
		at           phantom.Ellipsoid
		hu           float64
		region, kind string
		third, band  string
	}{
		"in the hollow":       {ball(60, -20, -72, 5), 700, RegionCollectingSystem, SuggestStone, "middle", BandIntermediate},
		"very dense":          {ball(64, -20, -60, 4), 1500, RegionCollectingSystem, SuggestStone, "middle", BandHigh},
		"in the tissue":       {ball(82, -20, -40, 4), 600, RegionParenchyma, SuggestParenchyma, "upper", BandIntermediate},
		"at a calyx":          {ball(82, -20, -72, 3), 700, RegionParenchyma, SuggestStone, "middle", BandIntermediate},
		"a vessel":            {phantom.Ellipsoid{Centre: [3]float64{36, -20, -72}, Radius: [3]float64{8, 2, 2}}, 600, RegionHilum, SuggestVessel, "middle", ""},
		"a ball at the hilum": {ball(32, -20, -72, 4), 900, RegionHilum, SuggestUndetermined, "middle", ""},
		"a rod in the hollow": {phantom.Ellipsoid{Centre: [3]float64{58, -20, -72}, Radius: [3]float64{2, 2, 14}}, 700, RegionCollectingSystem, SuggestUndetermined, "middle", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := foci(t, kidney(t, drawn{c.at, c.hu}, fat))
			if len(f.List) != 1 || f.Contrast != "" {
				t.Fatalf("got %+v", f)
			}
			d := f.List[0]
			for a := range 3 {
				if !near(d.CentreMm[a], c.at.Centre[a], 1.5) || !near(d.SizeMm[a], 2*c.at.Radius[a], 2.6) {
					t.Errorf("axis %d: centre %v size %v, drawn %+v", a, d.CentreMm, d.SizeMm, c.at)
				}
			}
			for a := range 3 {
				holds(t, "size", d.SizeMm[a], 2*c.at.Radius[a], d.Errors.SizeMm[a].PlusMinus)
			}
			holds(t, "diameter", d.MaxDiameterMm, 2*max(c.at.Radius[0], c.at.Radius[1], c.at.Radius[2]), d.Errors.MaxDiameterMm.PlusMinus)
			holds(t, "volume", d.VolumeMm3, 1000*c.at.VolumeMl(), d.Errors.VolumeMm3.PlusMinus)
			if i := d.Errors.CoreHU.Interval; i.Low > c.hu || i.High < c.hu {
				t.Errorf("density %g of %g not in %+v", d.CoreHU, c.hu, i)
			}
			if want := 1000 * c.at.VolumeMl(); !near(d.VolumeMm3, want, 0.3*want+20) || !near(d.CoreHU, c.hu, 60) {
				t.Errorf("volume %g of %g, core %g HU", d.VolumeMm3, want, d.CoreHU)
			}
			if d.Position.Region != c.region || d.Kind != c.kind || d.Position.Third != c.third || c.band != "" && d.Band != c.band {
				t.Errorf("got %+v %+v %s", d.Position, d.Suggestion, d.Band)
			}
			if d.Confidence <= 0.2 || d.Confidence > MaxConfidence || len(d.Reasons) < 2 {
				t.Errorf("suggestion %+v", d.Suggestion)
			}
		})
	}
}

func TestDenseFociThatAreNone(t *testing.T) {
	fat := drawn{hollow, -90}
	if f := foci(t, kidney(t, fat)); len(f.List) != 0 || f.ThresholdHU != 130 {
		t.Errorf("a plain kidney: %+v", f)
	}
	// A rib beside the kidney, and bowel with contrast agent that reaches to
	// the hilum.
	// A focus beyond the vessels at the hilum is none of the kidney.
	far := drawn{ball(-20, -60, -72, 4), 700}
	rib := drawn{phantom.Ellipsoid{Centre: [3]float64{104, -20, -72}, Radius: [3]float64{6, 40, 6}}, 500}
	bowel := drawn{phantom.Ellipsoid{Centre: [3]float64{10, -20, -72}, Radius: [3]float64{22, 20, 20}}, 400}
	if f := foci(t, kidney(t, rib, far, bowel, fat)); len(f.List) != 0 {
		t.Errorf("neighbours: %+v", f.List)
	}
}

func TestContrastLimitsDenseFoci(t *testing.T) {
	filled := foci(t, kidney(t, drawn{hollow, 500}))
	if filled.Contrast != ContrastFilled || len(filled.List) != 0 {
		t.Errorf("a filled collecting system: %+v", filled)
	}
	b := draw(phantom.Contrasted(), drawn{ball(60, -20, -72, 5), 700}, drawn{hollow, -90})
	if f := foci(t, structure(t, Kidney, b, phantom.LeftKidney, 100, 250)); f.Contrast != ContrastEnhanced || len(f.List) != 0 {
		t.Errorf("enhanced tissue: %+v", f)
	}
}

// Two foci come in order of size, and each can be marked on its own.
func TestMaskOfAFocus(t *testing.T) {
	small, large := ball(60, -20, -72, 3), ball(82, -20, -40, 5)
	s := kidney(t, drawn{small, 700}, drawn{large, 700}, drawn{hollow, -90})
	f := foci(t, s)
	if len(f.List) != 2 {
		t.Fatalf("got %+v", f)
	}
	for i, want := range []phantom.Ellipsoid{large, small} {
		d := &f.List[i]
		mask, err := s.Mask(d)
		if err != nil {
			t.Fatal(err)
		}
		bounds, _ := mask.Bounds()
		if mask.Count() != int64(d.Voxels) || bounds != d.Bounds || !near(d.CentreMm[0], want.Centre[0], 1) {
			t.Errorf("%d voxels in %+v of %+v", mask.Count(), bounds, d)
		}
	}
	s.frame = &register.Frame{}
	if _, err := s.Mask(&f.List[0]); err == nil {
		t.Error("a mask of nothing")
	}
}

// Without a hollow the place says little; a faint and small focus is not given
// a cause.
func TestDenseFocusWithLittleToGoBy(t *testing.T) {
	f := foci(t, kidney(t, drawn{ball(70, -20, -72, 1.6), 165}))
	if len(f.List) != 1 {
		t.Fatalf("got %+v", f)
	}
	d := f.List[0]
	if d.Position.Region != RegionUndetermined || d.Kind != SuggestUndetermined || d.Band != BandLow || d.Confidence >= sureConfidence {
		t.Errorf("got %+v", d)
	}
	reasons := strings.Join(d.Reasons, "; ")
	for _, want := range []string{"not recognised", "below 200 HU", "only"} {
		if !strings.Contains(reasons, want) {
			t.Errorf("reasons %q lack %q", reasons, want)
		}
	}
}

func TestDenseFocusInOneSlice(t *testing.T) {
	flat := drawn{phantom.Ellipsoid{Centre: [3]float64{60, -20, -71}, Radius: [3]float64{6, 6, 0.9}}, 800}
	f := foci(t, kidney(t, flat, drawn{hollow, -90}))
	if len(f.List) != 1 || !strings.Contains(strings.Join(f.List[0].Reasons, ";"), "single slice, 2 mm") {
		t.Errorf("got %+v", f.List)
	}
}

func TestDenseFocusInTheGallbladder(t *testing.T) {
	stone := drawn{ball(-50, -86, -66, 5), 500}
	f := foci(t, structure(t, Gallbladder, draw(phantom.Plain(), stone), phantom.Gallbladder, -30, 60))
	if len(f.List) != 1 {
		t.Fatalf("got %+v", f)
	}
	if d := f.List[0]; d.Position != (Position{Region: RegionLumen, Third: "lower"}) || d.Kind != SuggestStone || !near(d.MaxDiameterMm, 10, 3) {
		t.Errorf("got %+v", d)
	}
}

func TestCandidates(t *testing.T) {
	lesion := ball(-90, -55, 20, 13)
	s := structure(t, Other, draw(phantom.Plain(), drawn{lesion, 10}, drawn{ball(-40, -50, 10, 9), 130}), phantom.Liver, 20, 100)
	found, err := s.Candidates(t.Context(), 3, 0.2)
	if err != nil || len(found) != 2 {
		t.Fatalf("got %+v, %v", found, err)
	}
	c := found[0]
	if c.Direction != Lower || !near(c.VolumeMl, lesion.VolumeMl(), 3) || c.Z > -3 || !near(c.DifferenceHU, -40, 8) || !near(c.CentreMm[0], -90, 2) {
		t.Errorf("got %+v", c)
	}
	holds(t, "volume", c.VolumeMl, lesion.VolumeMl(), c.VolumeError.PlusMinus)
	holds(t, "volume", found[1].VolumeMl, ball(0, 0, 0, 9).VolumeMl(), found[1].VolumeError.PlusMinus)
	if c.MeanError.PlusMinus <= 0 || *c.Measured.ZRobust >= 0 {
		t.Errorf("%+v", c)
	}
	if found[1].Direction != Higher || found[1].Z < 3 {
		t.Errorf("got %+v", found[1])
	}
	if !near(s.VolumeMl(), phantom.Organs[phantom.Liver].VolumeMl(), 90) || !near(s.Density.Median, 58, 2) || !near(s.Density.RobustSD, 12, 2) {
		t.Errorf("volume %g, density %+v", s.VolumeMl(), s.Density)
	}
	p := s.Density.Percentiles
	if !slices.IsSorted([]float64{p.P1, p.P5, p.P25, p.P50, p.P75, p.P95, p.P99}) || p.P1 == p.P99 || p.P50 != s.Density.Median {
		t.Errorf("percentiles %+v", p)
	}
	if few, err := s.Candidates(t.Context(), 3, 5); err != nil || len(few) != 1 {
		t.Errorf("parts of at least 5 ml: %+v, %v", few, err)
	}
	again, err := s.Candidates(t.Context(), 3, 0.2)
	if err != nil || !reflect.DeepEqual(found, again) {
		t.Errorf("a second run gave %+v", again)
	}
}

func TestNoCandidates(t *testing.T) {
	for name, s := range map[string]*Structure{
		"even tissue":            structure(t, Other, phantom.Plain(), phantom.Spleen, 0, 100),
		"the hollow of a kidney": kidney(t, drawn{hollow, -90}),
		"nothing but border":     structure(t, Other, draw(phantom.Plain(), drawn{ball(112, -10, 10, 2.6), 500}), phantom.Spleen, 300, 800),
	} {
		if found, err := s.Candidates(t.Context(), 3, 0.2); err != nil || len(found) != 0 {
			t.Errorf("%s: %+v, %v", name, found, err)
		}
	}
}

func TestReviewStops(t *testing.T) {
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := marked(t, stopped, Other, phantom.Plain(), phantom.Spleen, 0, 100); !errors.Is(err, context.Canceled) {
		t.Errorf("New: %v", err)
	}
	s := kidney(t)
	if _, err := s.Candidates(stopped, 3, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("Candidates: %v", err)
	}
	if _, err := s.DenseFoci(stopped, 130, 2); !errors.Is(err, context.Canceled) {
		t.Errorf("DenseFoci: %v", err)
	}
	if (&stats.Histogram{}).Quantile(0.5) != 0 {
		t.Error("an empty histogram has a median")
	}
	if Bytes(s.part.Box) <= int64(len(s.part.Values)) {
		t.Error("too little memory is reckoned with")
	}
}

func TestTrack(t *testing.T) {
	sure := func() DenseFocus { return DenseFocus{Suggestion: Suggestion{Confidence: 0.8}} }
	faint := DenseFocus{Suggestion: Suggestion{Confidence: 0.2}}
	got := Track([]Seen{
		{Assessed: true, Foci: []DenseFocus{sure()}, Places: []register.Vec{{0, 0, 0}}},
		{},
		{Assessed: true, Foci: []DenseFocus{sure(), sure()}, Places: []register.Vec{{0, 6, 0}, {0, 0, 3}}},
		{Assessed: true, Foci: []DenseFocus{faint}, Places: []register.Vec{{0, 7, 0}}},
	})
	states := func(h History) (out []string) {
		for _, d := range h.Dates {
			out = append(out, d.State)
		}
		return out
	}
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if s := states(got[0]); !slices.Equal(s, []string{StatePresent, StateNotAssessed, StatePresent, StateAbsent}) {
		t.Errorf("the first: %v", s)
	}
	if s := states(got[1]); !slices.Equal(s, []string{StateAbsent, StateNotAssessed, StatePresent, StateAmbiguous}) {
		t.Errorf("the second: %v", s)
	}
	if d := got[0].Dates[2]; d.Focus != 1 || *d.DisplacementMm != 3 {
		t.Errorf("moved %+v", d)
	}
}
