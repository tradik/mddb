package review

import (
	"math"
	"strings"
	"testing"

	"mddb/internal/phantom"
)

func TestKinds(t *testing.T) {
	for kind, want := range map[Kind][2]bool{Other: {false, true}, Kidney: {true, true}, Gallbladder: {true, true}, Bladder: {true, true}, Pancreas: {true, true}, Uneven: {false, false}} {
		if got := [2]bool{kind.HasFoci(), kind.HasCandidates()}; got != want {
			t.Errorf("%d: %v", kind, got)
		}
	}
}

func TestFociOfTheBladderAndThePancreas(t *testing.T) {
	for name, c := range map[string]struct {
		kind         Kind
		organ        string
		at           phantom.Ellipsoid
		region, says string
		suggestion   string
	}{
		"a bladder":           {Bladder, phantom.Gallbladder, ball(-50, -84, -60, 4), RegionLumen, "urinary bladder", SuggestBladderStone},
		"a line in a bladder": {Bladder, phantom.Gallbladder, phantom.Ellipsoid{Centre: [3]float64{-50, -92, -52}, Radius: [3]float64{2, 2, 13}}, RegionLumen, "elongated", SuggestUndetermined},
		"a pancreas":          {Pancreas, phantom.Spleen, ball(112, -10, 10, 4), RegionParenchyma, "splenic artery", SuggestParenchyma},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := foci(t, structure(t, c.kind, draw(phantom.Plain(), drawn{c.at, 700}), c.organ, -40, 100))
			if len(f.List) != 1 || f.List[0].Kind != c.suggestion || f.List[0].Position.Region != c.region ||
				!strings.Contains(strings.Join(f.List[0].Reasons, ";"), c.says) {
				t.Errorf("%+v", f)
			}
		})
	}
}

func TestThicknessOfHalves(t *testing.T) {
	for name, side := range map[string]float64{phantom.Spleen: 1, phantom.RightKidney: -1} {
		s := structure(t, Other, phantom.Plain(), name, -40, 100)
		h, drawn := s.ThicknessOfHalves(side), 2*phantom.Organs[name].Radius[0]
		if name == phantom.RightKidney {
			drawn = 2 * phantom.Organs[name].Radius[1]
		}
		if most := max(h.MiddleMm, h.SideMm); math.Abs(most-drawn) > h.Error.PlusMinus+1 || min(h.MiddleMm, h.SideMm) < drawn/2 {
			t.Errorf("%s: %+v, drawn %.0f mm", name, h, drawn)
		}
	}
}
