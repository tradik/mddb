package vessels

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestVenousTree(t *testing.T) {
	d := venousResult()
	if d.Contrast.State != StateVenous {
		t.Fatalf("state %s: %s", d.Contrast.State, d.Contrast.Statement)
	}
	for _, x := range []struct {
		name          string
		diameter, tol float64
	}{
		{NameRenalVein + left, 6, 1.2}, {NameRenalVein + right, 6, 1.2}, {NameHepaticVein, 6.5, 1.5}, {NamePortalVein, 12, 1.5},
		{NameSplenicVein, 7.6, 1.2}, {NameSuperiorVein, 8.5, 1.8},
	} {
		if v := d.vessel(t, x.name); v.TypicalMm != nil {
			contains(t, x.name, *v.TypicalMm, x.diameter, x.tol)
		}
	}
	if s := d.system(Arterial); s.Available || s.Reason != ReasonOtherPhase || len(s.Segments) != 1 {
		t.Errorf("arteries as dense as veins were followed: %s", s.Reason)
	}
	if s := d.system(Venous); s.Segments[0].Name != NameVenaCava || !s.Available {
		t.Errorf("venous system %+v", s.Statement)
	}
	d.nothingMarked(t)
	if d.VenaCava.Approximate || !d.VenaCava.BoundaryClear {
		t.Error("a filled vena cava is given as approximate")
	}
}

func TestNoContrast(t *testing.T) {
	d := nativeResult()
	if d.Contrast.State != StateNone || d.TreeAvailable || d.TreeReason != ReasonNoContrast || !strings.Contains(d.TreeStatement, "no contrast agent") {
		t.Fatalf("state %s, tree %v %s", d.Contrast.State, d.TreeAvailable, d.TreeReason)
	}
	for _, s := range d.Systems {
		if s.Available || s.Mask != nil || len(s.Segments) > 1 {
			t.Errorf("a tree of the %s system was invented", s.System)
		}
	}
	d.nothingMarked(t)
	b := d.Aorta.Bifurcation
	if b == nil || b.LeftIliac == nil || b.RightIliac == nil || len(d.system(Arterial).Segments) != 1 {
		t.Error("the aorta and the iliac arteries are missing")
	}
	if d.VenaCava == nil || !d.VenaCava.Approximate {
		t.Error("the vena cava is missing or not given as approximate")
	}
	regions := map[string]float64{}
	for _, s := range d.Calcium.Spots {
		regions[s.Region] += s.VolumeMm3
	}
	if len(d.Calcium.Spots) != 3 || regions[RegionElsewhere] < 20 || regions[RegionOrigins] < 20 || regions[RegionRightIliac] < 25 {
		t.Errorf("calcium %+v", d.Calcium.Spots)
	}
	if d.Calcium.VolumeMm3.Value < 45 || d.CalciumMask.Count() == 0 {
		t.Errorf("volume %v", d.Calcium.VolumeMm3)
	}
	if !slices.ContainsFunc(d.Limits, func(s string) bool { return strings.HasPrefix(s, "Without contrast agent") }) {
		t.Error("the limits do not say what is missing without contrast agent")
	}
}

// TestMixedPhase has veins filled in part: the arteries are followed, the veins
// are not. There are no masks, so that fewer names are certain.
func TestMixedPhase(t *testing.T) {
	p := arterial()
	p.vein, p.portal, p.pipes = 190, 210, nil
	p.arteries()
	p.veins()
	s := p.scan(supine, cubes(1.5))
	v, err := Analyse(t.Context(), Input{Series: s, Aorta: arterialAt(t, s)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := &drawing{Vessels: v}
	if v.Contrast.State != StateMixed || !d.system(Arterial).Available || d.system(Venous).Reason != ReasonOtherPhase || d.system(Portal).Reason != ReasonOtherPhase {
		t.Fatalf("%s %s %s", v.Contrast.State, d.system(Venous).Reason, d.system(Portal).Reason)
	}
	d.vessel(t, NameSuperiorArtery)
	d.nothingMarked(t)
	if !slices.ContainsFunc(d.system(Arterial).Segments, func(s Segment) bool { return s.Name == NameUnnamed && s.Basis == basisNoKidneys }) {
		t.Error("a kidney artery is not left without a name when there is no mask of a kidney")
	}
	if len(v.Warnings) == 0 || !strings.Contains(v.Warnings[0], "have a mask") {
		t.Errorf("warnings %v", v.Warnings)
	}
}

// TestDelayedPhase has contrast agent in the kidney pelvis, which must not turn up
// as a vessel, and no mask of the liver.
func TestDelayedPhase(t *testing.T) {
	p := venous()
	p.pelvis = 700
	s := p.scan(supine, cubes(1.5))
	o := organs(s)
	o.Liver = nil
	v, err := Analyse(t.Context(), Input{Series: s, Organs: o}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := &drawing{Vessels: v}
	if v.Contrast.State != StateDelayed || !v.Contrast.UrinaryContrast || d.system(Portal).Reason != ReasonNoAnchor {
		t.Fatalf("state %s, portal %s", v.Contrast.State, d.system(Portal).Reason)
	}
	d.vessel(t, NameRenalVein+left)
	d.nothingMarked(t)
	if m := d.system(Venous).Mask; m.Count() == 0 || overlaps(s, m, drawnLeftKidney) {
		t.Error("the vessels take in the kidney")
	}
}

// TestClotInPortalVein has a part without contrast agent inside the portal vein.
func TestClotInPortalVein(t *testing.T) {
	p := venous()
	p.change("portal", func(v *pipe) { v.clot = 9 })
	d := analysed(p, supine, 1.4)
	list := d.marked(KindDefect)
	if len(list) != 1 || len(d.PlacesToReview) != 1 || list[0].Name != NamePortalVein || list[0].System != Portal {
		t.Fatalf("places %+v", d.PlacesToReview)
	}
	contains(t, "clot", list[0].Value, 136, 45)
	if !strings.Contains(strings.Join(list[0].Reasons, " "), "flows in from a branch") {
		t.Errorf("reasons %v", list[0].Reasons)
	}
}

// TestNoPortalSystem has none of the veins that make a portal vein certain.
func TestNoPortalSystem(t *testing.T) {
	p := venous()
	p.pipes = slices.DeleteFunc(p.pipes, func(v pipe) bool { return v.name == "splenicVein" || v.name == "smv" })
	s := p.scan(supine, cubes(1.5))
	d := mustAnalyse(t, Input{Series: s, Organs: organs(s)}, Options{})
	if x := d.system(Portal); x.Available || x.Reason != ReasonNotFound || len(x.Segments) != 0 || x.Mask != nil {
		t.Errorf("portal system %s: %s", x.Reason, x.Statement)
	}
}

func TestStateOf(t *testing.T) {
	none := math.NaN()
	for _, x := range []struct {
		artery, veins, portal float64
		urinary               bool
		want                  string
	}{
		{0, 0, none, false, StateNone}, {0, 0, none, true, StateNone}, {10, 90, none, false, StateMixed}, {10, 10, 90, false, StateMixed},
		{250, none, none, false, StateArterial}, {120, none, none, false, StateMixed}, {250, 30, none, false, StateArterial},
		{250, 30, 150, false, StateMixed}, {250, 120, 150, false, StateMixed}, {100, 200, 100, false, StateMixed},
		{120, 118, 120, true, StateDelayed}, {120, 118, 120, false, StateVenous},
	} {
		if state, say := stateOf(x.artery, x.veins, x.portal, &Contrast{UrinaryContrast: x.urinary}); state != x.want || say == "" {
			t.Errorf("%+v gives %s", x, state)
		}
	}
}
