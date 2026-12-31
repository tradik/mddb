package vessels

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestArterialTree(t *testing.T) {
	d := arterialResult()
	if d.Contrast.State != StateArterial || !d.TreeAvailable || d.TreeReason != "" || !strings.Contains(d.TreeStatement, "HU") {
		t.Fatalf("state %s, tree %v %s: %s", d.Contrast.State, d.TreeAvailable, d.TreeReason, d.TreeStatement)
	}
	for _, x := range []struct {
		name          string
		diameter, tol float64
	}{
		{NameCoeliac, 7.2, 1}, {NameSuperiorArtery, 6.2, 1.2}, {NameRenalArtery + left, 6.8, 0.8}, {NameRenalArtery + right, 6.7, 0.8},
		{NameSplenicArtery, 5.8, 0.8}, {NameHepaticArtery, 5.6, 0.8}, {NameInferiorArtery, 3, 0.9}, {NameCommonIliac + right, 12, 1.2},
	} {
		v := d.vessel(t, x.name)
		if v.TypicalMm == nil {
			t.Errorf("%s has no diameter", x.name)
			continue
		}
		contains(t, x.name, *v.TypicalMm, x.diameter, x.tol)
		if v.Basis == "" {
			t.Errorf("%s has a name without a basis", x.name)
		}
	}
	contains(t, "length of the left renal artery", d.vessel(t, NameRenalArtery+left).LengthMm, 36, 4)
	d.nothingMarked(t)
	for _, system := range []string{Venous, Portal} {
		if s := d.system(system); s.Available || s.Reason == "" || s.Mask != nil || s.Coverage.Statement == "" {
			t.Errorf("%s: %+v", system, s)
		}
	}
}

// TestTopology checks that the graph holds together: every segment begins where
// its parent ends, and hepatic and splenic artery come from the coeliac trunk.
func TestTopology(t *testing.T) {
	s := arterialResult().system(Arterial)
	byName := map[string]*Segment{}
	for i := range s.Segments {
		x := &s.Segments[i]
		if x.ID != i {
			t.Fatalf("segment %d has the number %d", i, x.ID)
		}
		if _, ok := byName[x.Name]; !ok {
			byName[x.Name] = x
		}
		if i == 0 {
			if x.Parent != -1 || x.Name != NameAorta || x.Generation != 0 {
				t.Errorf("the trunk is %+v", x)
			}
			continue
		}
		if p := s.Segments[x.Parent]; x.Parent > 0 && (p.To != x.From || p.Generation+1 != x.Generation) {
			t.Errorf("segment %d does not begin where %d ends", i, p.ID)
		}
		if kind := s.Nodes[x.To].Kind; (kind == NodeEnd) != (x.End != "") {
			t.Errorf("segment %d ends as %q at a node of kind %s", i, x.End, kind)
		}
	}
	coeliac := byName[NameCoeliac]
	if coeliac.Parent != 0 || byName[NameSplenicArtery].From != coeliac.To || byName[NameHepaticArtery].From != coeliac.To {
		t.Error("the coeliac trunk does not divide into the hepatic and the splenic artery")
	}
	if byName[NameRenalArtery+left].End != EndOrgan || byName[NameCommonIliac+left].End != EndBone {
		t.Errorf("ends %s and %s", byName[NameRenalArtery+left].End, byName[NameCommonIliac+left].End)
	}
	c := s.Coverage
	total := 0
	for _, n := range c.Ends {
		total += n
	}
	if c.LengthMm < 300 || c.FarthestMm < 80 || len(c.Generations) != 2 || total == 0 || c.Truncated {
		t.Errorf("coverage %+v", c)
	}
}

func TestArterialFacts(t *testing.T) {
	d := arterialResult()
	if !slices.Contains(d.Variants, "Number of arteries found between the trunk and the left kidney: 1.") {
		t.Errorf("variants %v", d.Variants)
	}
	names := []string{}
	for _, p := range d.Pairs {
		names = append(names, p.Name)
		if p.Name == NameRenalArtery && p.Difference.BeyondMeasurementError {
			t.Errorf("the renal arteries differ: %+v", p)
		}
	}
	if !slices.Contains(names, NameRenalArtery) {
		t.Errorf("pairs %v", names)
	}
	if len(d.Contrast.Kidneys) != 2 || d.Contrast.UrinaryContrast || d.Contrast.VeinToArtery == nil || *d.Contrast.VeinToArtery > veinsEmpty {
		t.Errorf("contrast %+v", d.Contrast)
	}
	if d.VenaCava == nil || d.VenaCava.Mask.Count() == 0 {
		t.Fatal("the vena cava was not found")
	}
	if m := d.system(Arterial).Mask; m.Count() == 0 || d.CalciumMask.Count() != 0 {
		t.Errorf("masks with %d and %d voxels", m.Count(), d.CalciumMask.Count())
	}
	if math.Abs(d.SmallestCalibreMm-3.6) > 1e-6 {
		t.Errorf("smallest calibre %v", d.SmallestCalibreMm)
	}
	text, err := json.Marshal(d.Vessels)
	if err != nil || strings.Contains(string(text), "null,null") || !strings.Contains(string(text), `"placesToReview":[]`) || strings.Contains(string(text), "Mask") {
		t.Errorf("JSON %v %.300s", err, text)
	}
}

// TestProne draws the patient on the belly, with a kidney artery so narrow in the
// middle that the scan cannot measure it.
func TestProne(t *testing.T) {
	p := arterial()
	p.change("renalRight", func(v *pipe) { v.middle, v.at, v.wide = -2.1, 0.45, 4 })
	d := analysed(p, prone, 1.2)
	for _, name := range []string{NameCoeliac, NameSuperiorArtery, NameRenalArtery + left, NameRenalArtery + right, NameSplenicArtery, NameHepaticArtery, NameCommonIliac + left, NameCommonIliac + right} {
		d.vessel(t, name)
	}
	if d.vessel(t, NameRenalArtery+left).LengthMm.Value > 50 {
		t.Error("left and right are exchanged")
	}
	d.nothingMarked(t)
	thin := d.system(Arterial).Coverage.Unresolved
	if len(thin) != 1 || thin[0].Name != NameRenalArtery+right || !strings.Contains(thin[0].Statement, "cannot be measured") {
		t.Errorf("unresolved %+v", thin)
	}
}

// TestIliacWidening reaches down to the thighs, with the left iliac artery wider
// in one place.
func TestIliacWidening(t *testing.T) {
	p := legs()
	p.bulge = 5.5
	d := analysed(p, supine, 1.5)
	for _, side := range []string{left, right} {
		for _, name := range []string{NameCommonIliac, NameExternalIliac, NameInternalIliac, NameCommonFemoral} {
			d.vessel(t, name+side)
		}
	}
	for _, s := range d.system(Arterial).Segments {
		if at := s.Stations[0].Centre.Mm; s.Name == NameInternalIliac+left && math.Abs(at[2]-4) > 10 {
			t.Errorf("the internal iliac artery leaves at %v", at)
		}
	}
	if len(d.PlacesToReview) != 1 || d.PlacesToReview[0].Kind != KindWidening || d.PlacesToReview[0].Name != NameCommonIliac+left {
		t.Fatalf("places %+v", d.PlacesToReview)
	}
	r := d.PlacesToReview[0]
	contains(t, "ratio", r.Value, 1.7, 0.3)
	if math.Abs(r.Centre.Mm[2]-28) > 6 || r.Mask.Count() == 0 || r.Comparison == nil || r.BeyondMeasurementError != (r.Value.Uncertainty.Low >= r.Threshold) {
		t.Errorf("place %+v", r)
	}
}

// TestThinBoneBeside has voxels in which the thin wall of the bone that touches the
// left iliac artery is hardly denser than the blood. The course must not go on
// through the marrow.
func TestThinBoneBeside(t *testing.T) {
	p := arterial()
	p.high = 125
	p.noise = 20
	for _, mm := range []float64{1, 2} {
		s := p.scan(prone, cubes(mm))
		d := mustAnalyse(t, Input{Series: s}, Options{})
		d.nothingMarked(t)
		for _, x := range d.system(Arterial).Segments {
			if end := x.Stations[len(x.Stations)-1].Centre.Mm; end[0] > 48 && end[2] < 40 {
				t.Errorf("%s runs into the bone, to %v", x.Name, end)
			}
		}
	}
}
