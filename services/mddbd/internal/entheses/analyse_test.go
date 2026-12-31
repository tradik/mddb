package entheses

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
)

// fine shows the small things, and coarse is for the rest.
const fine, coarse = 1.5, 2.0

// inMuscle is a muscle beside the right greater trochanter.
var inMuscle = []capsule{{Vec{-160, 22, -45}, Vec{-160, 22, 15}, 16, muscleHu}}

func only(t *testing.T, out *Entheses, kind string) *Focus {
	t.Helper()
	if len(out.Foci) != 1 || out.Foci[0].Kind != kind {
		for i := range out.Foci {
			f := &out.Foci[i]
			t.Logf("%s at %s, %.0f: %v", f.Kind, f.Site, f.Centre.Mm, f.Reasons)
		}
		t.Fatalf("%d foci, want one of kind %s", len(out.Foci), kind)
	}
	return &out.Foci[0]
}

func TestPelvisWithoutCalcium(t *testing.T) {
	t.Parallel()
	out := normal().analysed(t, fine)
	if out.Status != StatusAssessed || len(out.Foci) != 0 || len(out.PlacesToReview) != 0 || len(out.Warnings) != 0 {
		t.Fatalf("status %s, foci %+v, warnings %v", out.Status, out.Foci, out.Warnings)
	}
	if !strings.Contains(out.Statement, "tears or inflammation") || !slices.Contains(out.Limits, "A list without foci does not mean that the tendons are healthy.") {
		t.Errorf("the result does not say what it does not mean: %s", out.Statement)
	}
	want := map[string]Vec{ // of the left side
		SiteIliacCrest: {71, 8, 160}, SiteSuperiorSpine: {102, -58, 78}, SiteInferiorSpine: {95, -37, 40}, SiteIschium: {62, 54, -52},
		SiteGreaterTrochanter: {155, 13, -15}, SiteLesserTrochanter: {103, 28, -52}, SiteIliopsoasTendon: {85, -30, -15}, SiteSymphysis: {0, -51, -10},
	}
	if len(out.Sites) != 2*len(want)-1 {
		t.Errorf("%d sites", len(out.Sites))
	}
	for i := range out.Sites {
		site := &out.Sites[i]
		at := want[site.Name]
		if site.Side == SideRight {
			at[0] = -at[0]
		}
		if !site.Assessed || site.Place == nil || trunk.Length(trunk.Minus(site.Place.Mm, at)) > 14 {
			t.Errorf("%s %s: assessed %v, at %v, drawn near %v", site.Side, site.Name, site.Assessed, site.Place, at)
		}
	}
	m := out.Iliopsoas
	truth := math.Pi * muscleRadius * muscleRadius / 100
	if !holds(m.Right.AreaCm2, truth) || !holds(m.Left.AreaCm2, truth) || !holds(m.Left.MeanHu, muscleHu) || m.AboveHeadsMm != 60 {
		t.Errorf("iliopsoas %+v, drawn %.1f cm2", m, truth)
	}
	if m.AreaDifference == nil || m.AreaDifference.BeyondMeasurementError || m.DensityDifference == nil || m.DensityDifference.BeyondMeasurementError {
		t.Errorf("a difference between equal sides: %+v", m)
	}
}

func TestCalcificationBesideTheGreaterTrochanter(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.muscles, ph.more = inMuscle, []capsule{ball(Vec{-164, 22, -15}, 4, calciumHu)}
	out := ph.analysed(t, fine)
	f := only(t, out, KindCalcification)
	if f.Site != SiteGreaterTrochanter || f.Side != SideRight || !holds(&f.DiametersMm[0], 8) || !holds(&f.VolumeMm3, 268) || !holds(&f.DistanceToBoneMm, 5) || f.SeparateConfidence < 0.8 {
		t.Errorf("focus %+v", f)
	}
	if len(out.PlacesToReview) != 1 || out.PlacesToReview[0].Site != SiteGreaterTrochanter {
		t.Errorf("places %+v", out.PlacesToReview)
	}
	for _, site := range out.Sites {
		if want := site.Name == SiteGreaterTrochanter && site.Side == SideRight; (site.Foci == 1) != want {
			t.Errorf("%s %s counts %d foci", site.Side, site.Name, site.Foci)
		}
	}
}

func TestKindsOfFoci(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		more, muscles []capsule
		vessels       []Vessel
		kind          string
		reason        string
	}{
		"touching the bone": {[]capsule{{Vec{-150, 15, -15}, Vec{-161, 15, -15}, 2.5, 150}, ball(Vec{-161, 15, -15}, 3, calciumHu)}, inMuscle, nil, KindAtBone, ""},
		"in fat":            {[]capsule{ball(Vec{100, -76, 78}, 4, calciumHu)}, nil, nil, KindCalcification, "it lies in fat"},
		"along the tendon":  {[]capsule{{Vec{114, -38, 36}, Vec{104, -54, 42}, 2.5, calciumHu}}, nil, []Vessel{{Vec{60, -60, 100}, 4}}, KindCalcification, "elongated"},
		"in a groin vessel": {[]capsule{ball(Vec{72, -48, 2}, 4, calciumHu)}, nil, nil, KindVascular, "groin"},
		"in a known vessel": {[]capsule{ball(Vec{-164, 22, -15}, 4, calciumHu)}, inMuscle, []Vessel{{Vec{-168, 22, -15}, 3}}, KindVascular, "followed"},
		"small":             {[]capsule{ball(Vec{-164, 22, -15}, 1.6, 900)}, inMuscle, nil, KindCalcification, "less than two slices"},
		"vein stone":        {[]capsule{ball(Vec{46, 40, -40}, 3, calciumHu)}, nil, nil, KindPhlebolith, "veins"},
	} {
		t.Run(name, func(t *testing.T) {
			ph := normal()
			ph.thick = 3
			ph.more, ph.muscles, ph.vessels = c.more, c.muscles, c.vessels
			mm := fine
			if c.kind == KindAtBone { // the gap is about as wide as a cell
				mm = 1
			}
			out := ph.analysed(t, mm)
			f := only(t, out, c.kind)
			if !strings.Contains(strings.Join(f.Reasons, "; "), c.reason) {
				t.Errorf("reasons %v", f.Reasons)
			}
			if reviewed := len(out.PlacesToReview) == 1; reviewed != (c.kind == KindCalcification || c.kind == KindAtBone) {
				t.Errorf("places %+v", out.PlacesToReview)
			}
		})
	}
}

func TestAnOutgrowthIsConnectedWithTheBone(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.more = []capsule{{Vec{-140, 15, -15}, Vec{-176, 15, -15}, 2.5, boneHu}}
	f := only(t, ph.analysed(t, fine), KindAtBone)
	if f.Site != SiteGreaterTrochanter || f.DistanceToBoneMm.Value != 0 || f.GapHu != nil || !strings.Contains(f.Reasons[0], "stands out") {
		t.Errorf("focus %+v", f)
	}
}

func TestWhatIsNotListed(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.muscles = inMuscle
	ph.more = []capsule{
		ball(Vec{60, -45, 140}, 4, calciumHu),        // far from every site
		ball(Vec{58, 10, 157}, 9, airHu),             // bowel
		ball(Vec{58, 10, 148}, 4, calciumHu),         // its content
		ball(Vec{-164, 22, -25}, 1.2, 400),           // tiny
		ball(Vec{-140, 15, -15}, 7, 80),              // marrow
		ball(Vec{-140, 15, -15}, 3, 400),             // and a dense place in it
		{Vec{0, 100, -90}, Vec{0, 100, 170}, 2, 500}, // cut at both ends
	}
	out := ph.analysed(t, coarse)
	if len(out.Foci) != 0 || out.BowelContent != 1 || len(out.Warnings) != 1 {
		t.Errorf("foci %+v, beside gas %d, warnings %v", out.Foci, out.BowelContent, out.Warnings)
	}
}

// The bone at a trochanter is thin, so that its outline has gaps in a scan. What is
// dense in the marrow behind such a gap is bone, and calcium beside it is a focus.
func TestDensePlacesInTheMarrowAreNotListed(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.muscles = inMuscle
	marrow := []capsule{
		ball(Vec{-140, 15, -15}, 13, -60),
		{Vec{-140, 15, -15}, Vec{-140, -6, -15}, 5, -60}, // the gap, to the front
		ball(Vec{-141, 13, -13}, 3, 260),
	}
	ph.more = marrow
	if out := ph.analysed(t, coarse); len(out.Foci) != 0 || len(out.PlacesToReview) != 0 {
		t.Errorf("in the marrow: %+v", out.Foci)
	}
	ph.more = append(marrow, ball(Vec{-164, 22, -15}, 4, calciumHu))
	only(t, ph.analysed(t, fine), KindCalcification)
}

func TestContrastAgentRaisesTheThreshold(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.muscles, ph.more = inMuscle, []capsule{ball(Vec{-164, 22, -15}, 4, 280)}
	if out := ph.analysed(t, coarse); len(out.Foci) != 1 {
		t.Fatalf("%d foci without contrast agent", len(out.Foci))
	}
	for _, stated := range []*bool{nil, new(true)} {
		ph.contrast = stated
		if out := ph.analysed(t, coarse); len(out.Foci) != 0 || out.ThresholdHu != denseWithContrast || len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "contrast agent") {
			t.Errorf("foci %d, threshold %v, warnings %v", len(out.Foci), out.ThresholdHu, out.Warnings)
		}
	}
	ph.contrast = new(false)
	out, err := Analyse(context.Background(), Input{Series: ph.scan(), ContrastAgent: ph.contrast}, Options{DenseHu: 400, cellMm: coarse})
	if err != nil || out.ThresholdHu != 400 {
		t.Errorf("a threshold that was asked for: %v", err)
	}
}

func TestSitesOutsideTheScan(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.low, ph.high = -28, 130
	ph.voxel.Slice, ph.thick = 2.5, 2.5
	out := ph.analysed(t, coarse)
	missing := map[string]string{}
	for _, site := range out.Sites {
		if !site.Assessed && site.Side != SideLeft {
			missing[site.Name] = site.Reason
		}
	}
	for _, name := range []string{SiteIliacCrest, SiteLesserTrochanter, SiteIliopsoasTendon, SiteIschium, SiteSymphysis} {
		if missing[name] != reasonSiteOutside {
			t.Errorf("%s: %q", name, missing[name])
		}
	}
	if out.Status != StatusPartly || len(out.Warnings) != 2 || !strings.Contains(out.Statement, "Only a part") {
		t.Errorf("status %s, warnings %v", out.Status, out.Warnings)
	}
}

func TestScansThatDoNotAllowAnAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*phantom)
		code   string
	}{
		"no pelvis":    {func(ph *phantom) { ph.low = 60 }, ReasonNoPelvis},
		"thick slices": {func(ph *phantom) { ph.thick = 5 }, ReasonCoarse},
		"large pixels": {func(ph *phantom) { ph.voxel.Row = 2 }, ReasonCoarse},
	} {
		ph := normal()
		c.change(ph)
		out := ph.analysed(t, coarse)
		if out.Status != StatusNotAssessable || len(out.Reasons) != 1 || out.Reasons[0].Code != c.code || out.Iliopsoas.Right.AreaCm2 != nil || out.Iliopsoas.Right.Reason == "" {
			t.Errorf("%s: status %s, reasons %v", name, out.Status, out.Reasons)
		}
	}
}

func TestDifferentMuscles(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.muscles = []capsule{{Vec{-62, -45, 25}, Vec{-62, -40, 130}, muscleRadius + 9, muscleHu}}
	out := ph.analysed(t, coarse)
	if d := out.Iliopsoas.AreaDifference; d == nil || !d.BeyondMeasurementError || d.Value.Value > -8 || d.Percent > -30 {
		t.Errorf("iliopsoas %+v", out.Iliopsoas)
	}
	// On the right it merges with a sheet of tissue, on the left there is a wide mass.
	ph.muscles = []capsule{{Vec{-20, -72, 20}, Vec{-20, -72, 100}, 13, muscleHu}, {Vec{-50, -68, 20}, Vec{-50, -68, 100}, 13, muscleHu}, {Vec{60, -20, 20}, Vec{60, -20, 100}, 45, muscleHu}}
	out = ph.analysed(t, coarse)
	if out.Iliopsoas.Left.Reason != reasonNotSeparable || out.Iliopsoas.Left.AreaCm2 != nil || out.Iliopsoas.AreaDifference != nil {
		t.Errorf("iliopsoas %+v", out.Iliopsoas)
	}
}

func TestRefusesAndFails(t *testing.T) {
	t.Parallel()
	in := Input{Series: normal().scan(), ContrastAgent: new(false)}
	var refusal *trunk.Refusal
	if _, err := Analyse(context.Background(), in, Options{MaxBytes: 1 << 20}); !errors.As(err, &refusal) || refusal.Reason != trunk.ReasonTooLarge || Bytes(in.Series) < 1<<20 {
		t.Errorf("little memory: %v", err)
	}
	if _, err := Analyse(context.Background(), in, Options{Factor: -1}); !errors.Is(err, ErrOptions) {
		t.Errorf("options: %v", err)
	}
	mr := in
	mr.Series.Modality = "MR"
	if _, err := Analyse(context.Background(), mr, Options{}); !errors.As(err, &refusal) || Bytes(mr.Series) != 0 {
		t.Errorf("no CT: %v", err)
	}
	memory := in.Series.Reader.(*bodyphantom.Memory)
	memory.FailAt = 20
	if _, err := Analyse(context.Background(), in, Options{}); !errors.Is(err, bodyphantom.ErrRead) {
		t.Errorf("a slice that cannot be read: %v", err)
	}
	memory.FailAt = -1
	const plenty = 1 << 40
	all := &bodyphantom.Countdown{Context: context.Background()}
	all.Left.Store(plenty)
	if _, err := Analyse(all, in, Options{cellMm: 3}); err != nil {
		t.Fatal(err)
	}
	looks := plenty - all.Left.Load()
	for n := int64(0); n < looks; n += 1 + min(n/3, max(0, looks-n-8)) { // every place near the end
		ctx := &bodyphantom.Countdown{Context: context.Background()}
		ctx.Left.Store(n)
		if _, err := Analyse(ctx, in, Options{cellMm: 3}); !errors.Is(err, context.Canceled) {
			t.Errorf("stopped after %d of %d looks: %v", n, looks, err)
		}
	}
}
