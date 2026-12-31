package vessels

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestAlteredArteries(t *testing.T) {
	d := alteredResult()
	if len(d.PlacesToReview) != 4 {
		for _, r := range d.PlacesToReview {
			t.Logf("%s %s %v", r.Kind, r.Name, r.Centre.Mm)
		}
		t.Fatalf("%d places are marked, 4 were drawn", len(d.PlacesToReview))
	}
	for _, x := range []struct {
		kind, name    string
		drawn, within float64
	}{
		{KindNarrowing, NameRenalArtery + right, 60, 6},
		{KindDefect, NameRenalArtery + left, 91, 20},
		{KindCalcium, NameSuperiorArtery, 0.7, 0.15},
		{KindContrastStop, NameSplenicArtery, 5.8, 1},
	} {
		list := d.marked(x.kind)
		if len(list) != 1 || list[0].Name != x.name {
			t.Errorf("%s: %+v", x.kind, list)
			continue
		}
		r := list[0]
		contains(t, x.kind, r.Value, x.drawn, x.within)
		if len(r.Reasons) == 0 || r.Confidence <= 0 || r.Confidence > 1 || len(r.Checks) < 3 || r.Mask.Count() == 0 || r.Box.Slices.End <= r.Box.Slices.Start {
			t.Errorf("%s: %+v", x.kind, r)
		}
	}
	d.vessel(t, NameAccessoryRenal+right)
	if !slices.Contains(d.Variants, "Number of arteries found between the trunk and the right kidney: 2.") {
		t.Errorf("variants %v", d.Variants)
	}
}

func TestNarrowingValues(t *testing.T) {
	n := alteredResult().vessel(t, NameRenalArtery+right).Narrowest
	if n == nil || !n.BothSides {
		t.Fatalf("narrowest %+v", n)
	}
	contains(t, "diameter", n.DiameterMm, 2.7, 0.7)
	contains(t, "reference", n.ReferenceMm, 6.7, 0.7)
	contains(t, "area", n.AreaPercent, 84, 6)
	if n.LengthMm < 2 || n.LengthMm > 12 {
		t.Errorf("length %v", n.LengthMm)
	}
}

func TestStopAndDefect(t *testing.T) {
	d := alteredResult()
	stop, defect, calcium := d.marked(KindContrastStop)[0], d.marked(KindDefect)[0], d.marked(KindCalcium)[0]
	if !strings.Contains(strings.Join(stop.Reasons, " "), "goes on in the same direction") {
		t.Errorf("stop %v", stop.Reasons)
	}
	gap := 0.0
	for _, s := range d.system(Arterial).Segments {
		gap = max(gap, s.GapMm)
	}
	if math.Abs(gap-9) > 3 {
		t.Errorf("the gap has %v mm", gap)
	}
	if p := defect.Centre.Mm; distance(p, Vec{37.5, -13, 111.5}) > 3 {
		t.Errorf("the filling defect lies at %v", p)
	}
	if !strings.Contains(strings.Join(calcium.Reasons, " "), "origin") || d.Calcium.VolumeMm3.Value <= 0 || d.CalciumMask.Count() == 0 || len(d.Calcium.Spots) == 0 || d.Calcium.Spots[0].Region != NameSuperiorArtery {
		t.Errorf("calcium %v %+v", calcium.Reasons, d.Calcium)
	}
}
