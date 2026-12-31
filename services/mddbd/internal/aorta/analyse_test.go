package aorta

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"mddb/internal/segment"
)

// checkNormal holds for the unaltered phantom however it was scanned.
func checkNormal(t *testing.T, a *Aorta, contrast bool) {
	t.Helper()
	onlyKinds(t, a)
	if a.Contrast != contrast {
		t.Errorf("contrast is %v", a.Contrast)
	}
	for _, s := range a.Stations {
		near(t, "equivalent diameter", s.EquivalentMm, 22, 1)
		near(t, "largest diameter", s.MaxMm, 22, 1.6)
		covers(t, "largest diameter", s.MaxMm, s.DiameterUncertainty, 22)
		covers(t, "area", s.AreaMm2, s.AreaUncertainty, math.Pi*11*11)
		near(t, "x of the middle", s.Centre.Mm[0], drawnX, 1)
		near(t, "y of the middle", s.Centre.Mm[1], drawnY, 1)
		if !s.BoundaryClear || s.Layer != nil || s.SecondChannel != nil || s.DenseLayer != nil || s.Gas != nil || s.Metal {
			t.Errorf("station %d is not that of an unaltered vessel: %+v", s.Index, s)
		}
	}
	if a.Bifurcation == nil || !a.Bifurcation.Certain || a.Bifurcation.LeftIliac == nil || a.Bifurcation.RightIliac == nil {
		t.Fatalf("the bifurcation is not found: %+v", a.Bifurcation)
	}
	near(t, "height of the bifurcation", a.Bifurcation.Centre.Mm[2], 50, 4)
	near(t, "left iliac artery", a.Bifurcation.LeftIliac.EquivalentMm, 14, 1.5)
	near(t, "right iliac artery", a.Bifurcation.RightIliac.EquivalentMm, 14, 1.5)
	if left, right := a.Bifurcation.LeftIliac.Centre.Mm[0], a.Bifurcation.RightIliac.Centre.Mm[0]; left <= right {
		t.Errorf("the left artery lies at %.0f, the right one at %.0f", left, right)
	}
	near(t, "calcium", a.Calcium.VolumeMm3, 0, 5)
	near(t, "tortuosity", a.Summary.Tortuosity, 1, 0.02)
	covers(t, "tortuosity", a.Summary.Tortuosity, a.Summary.TortuosityUncertainty, 1)
	covers(t, "taper", a.Summary.TaperMmPer100Mm, a.Summary.TaperUncertainty, 0)
	covers(t, "height of the bifurcation", a.Bifurcation.Centre.Mm[2], a.Bifurcation.Uncertainty, 50)
	covers(t, "left iliac artery", a.Bifurcation.LeftIliac.EquivalentMm, a.Bifurcation.LeftIliac.DiameterUncertainty, 14)
	drawn := 42.0
	if contrast {
		drawn = 320
	}
	near(t, "value of the blood", a.LumenHu, drawn, 5)
}

func TestUnalteredAbdomen(t *testing.T) {
	checkNormal(t, must(t, nativeResult), false)
	checkNormal(t, must(t, enhancedResult), true)
	even := segment.Spacing{Slice: 1.5, Row: 1.5, Column: 1.5}
	for name, c := range map[string]struct {
		base       func() *phantom
		directions [3]vec
		spacing    segment.Spacing
	}{
		"prone": {native, prone, usualSpacing}, "feet first": {enhanced, feetFirst, usualSpacing},
		"sagittal": {native, sagittal, even}, "sagittal, with contrast agent": {enhanced, sagittal, even},
	} {
		t.Run(name, func(t *testing.T) {
			p := c.base()
			checkNormal(t, analysed(t, p.scan(c.directions, c.spacing), Options{}), p.extras)
		})
	}
}

func TestThickSlices(t *testing.T) {
	a := analysed(t, enhanced().scan(supine, segment.Spacing{Slice: 5, Row: 1.2, Column: 1.2}), Options{})
	onlyKinds(t, a)
	near(t, "largest diameter", a.Summary.MaxMm, 22, 2)
	if text := strings.Join(a.Warnings, " "); !strings.Contains(text, "5.0 mm") {
		t.Errorf("no warning about the slices: %s", text)
	}
}

func TestZonesFromTheScan(t *testing.T) {
	a := must(t, nativeResult)
	if a.ZoneBasis != BasisLungsAndBifurcation || a.ZonesCertain {
		t.Errorf("zones come from %s", a.ZoneBasis)
	}
	for _, s := range a.Stations {
		want := ZoneAbdominal
		switch z := s.Centre.Mm[2]; {
		case z > 148:
			want = ZoneThoracic
		case z < 100:
			want = ZoneBelowRenal
		case z > 142 || z < 115:
			continue
		}
		if s.Zone != want {
			t.Errorf("at %.0f mm the zone is %s, want %s", s.Centre.Mm[2], s.Zone, want)
		}
	}
	if len(a.Summary.Zones) != 3 {
		t.Errorf("the summary has %d zones", len(a.Summary.Zones))
	}
}

func TestTortuousVessel(t *testing.T) {
	p := enhanced()
	p.sway = 14
	a := analysed(t, p.usual(), Options{})
	onlyKinds(t, a)
	near(t, "tortuosity", a.Summary.Tortuosity, 1.11, 0.03)
	covers(t, "tortuosity", a.Summary.Tortuosity, a.Summary.TortuosityUncertainty, p.tortuosity(a.Bifurcation.Centre.Mm[2], a.Stations[0].Centre.Mm[2]))
	for _, s := range a.Stations {
		// Across the patient the vessel measures up to 27 mm there.
		if s.Centre.Mm[2] > 55 { // below it widens into the two arteries
			covers(t, "largest diameter", s.MaxMm, s.DiameterUncertainty, 22)
			near(t, "largest diameter", s.MaxMm, 22, 1.6)
			x, _, _ := p.middle(s.Centre.Mm[2])
			near(t, "x of the middle", s.Centre.Mm[0], x, 1.5)
		}
	}
}

func TestMasks(t *testing.T) {
	a := must(t, enhancedResult)
	voxel := usualSpacing.Slice * usualSpacing.Row * usualSpacing.Column
	want := math.Pi * 11 * 11 * (a.Summary.LengthMm + sectionMm)
	near(t, "volume by that of the drawn tube", float64(a.Mask.Count())*voxel/want, 1, 0.04)
	if a.CalciumMask.Count() != 0 {
		t.Errorf("%d voxels of calcium", a.CalciumMask.Count())
	}
	for _, s := range a.Stations[1 : len(a.Stations)-1] {
		v := s.Centre.Voxel
		if !a.Mask.At(int(v.Slice), int(v.Row), int(v.Column)) {
			t.Errorf("the middle of station %d is not in the mask", s.Index)
		}
	}
}

func TestChest(t *testing.T) {
	for name, lumen := range map[string]float64{"without contrast agent": 42, "with contrast agent": 320} {
		t.Run(name, func(t *testing.T) {
			a := analysed(t, (&chest{lumen: lumen}).scan(), Options{})
			onlyKinds(t, a)
			first, last := a.Stations[0], a.Stations[len(a.Stations)-1]
			if first.Zone != ZoneArch || last.Zone != ZoneThoracic {
				t.Errorf("the vessel runs from %s to %s", first.Zone, last.Zone)
			}
			near(t, "x of the ascending part", first.Centre.Mm[0], -14, 2)
			if z := first.Centre.Mm[2]; z > 80 {
				t.Errorf("the ascending part is followed down to %.0f mm only", z)
			}
			top := 0.0
			for _, s := range a.Stations {
				top = max(top, s.Centre.Mm[2])
				if s.BoundaryClear {
					near(t, "largest diameter", s.MaxMm, 26, 2)
				}
			}
			near(t, "height of the arch", top, 135, 2.5)
			near(t, "tortuosity below the arch", a.Summary.Tortuosity, 1.03, 0.04)
		})
	}
}

func TestJSON(t *testing.T) {
	text, err := json.Marshal(must(t, nativeResult))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"placesToReview":[]`, `"stations":[{"index":0,"distanceMm":0,`, `"maxMm":`, `"outline":[[`, `"zonesCertain":false`, `"secondChannel":null`,
		`"leftIliac":{"centre":`, `"maxAbdominalMm":30`,
	} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the answer has no %s", want)
		}
	}
	if strings.Contains(string(text), "Mask") {
		t.Error("the masks are in the answer")
	}
}
