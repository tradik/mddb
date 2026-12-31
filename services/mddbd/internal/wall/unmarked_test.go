package wall

import (
	"math"
	"strings"
	"testing"

	"mddb/internal/segment"
)

func TestNormalWallIsNotMarked(t *testing.T) {
	for name, change := range map[string]func(*phantom){
		"fascia in the fat":    func(p *phantom) { p.fascia, p.fullBowel = true, true },
		"umbilicus and vessel": func(p *phantom) { p.navel, p.vessel = 160, true },
		"scar":                 func(p *phantom) { p.scar = true },
		"wide midline and small places": func(p *phantom) {
			p.between = 44
			p.holes = []hole{
				{angle: -60, z: 150, width: 5, length: 5, sacWidth: 10, sacLength: 10, height: 5},
				{angle: 60, z: 150, width: 12, length: 12, sacWidth: 14, sacLength: 14, height: 5},
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := plain()
			change(p)
			w := analysed(t, p)
			if len(besides(w))+len(w.StomaLike) > 0 {
				t.Errorf("suggested %+v %+v", w.PlacesToReview, w.StomaLike)
			}
			if isWide := p.between > DefaultMidlineReferenceMm; isWide != (len(w.PlacesToReview) == 1) {
				t.Errorf("%v mm apart: suggested %+v", p.between, w.PlacesToReview)
			}
			holdsTruth(t, "midline", *w.Midline.Widest, p.between, 3.5)
			if (w.Umbilicus != nil) != (p.navel > 0) {
				t.Errorf("umbilicus %+v", w.Umbilicus)
			}
			if w.AssessedShare < 0.95 || len(w.Limits) == 0 || len(w.Contour) == 0 {
				t.Errorf("share %v", w.AssessedShare)
			}
		})
	}
}

func TestUnclearPlaces(t *testing.T) {
	noBorder, solid := fatHernia(), fatHernia()
	noBorder.noBorder = true
	solid.solid, solid.angle = true, -60
	p := with(noBorder, solid)
	p.softLump = true
	w := analysed(t, p)
	if len(w.PlacesToReview) != 0 || len(w.UnclearPlaces) != 3 {
		t.Fatalf("suggested %+v, unclear %+v", w.PlacesToReview, w.UnclearPlaces)
	}
	for _, u := range w.UnclearPlaces {
		want := unclearSoft
		if math.Abs(math.Remainder(u.Clock, 12)) < 0.5 {
			want = unclearBorder
		}
		if u.Reason != want {
			t.Errorf("at %v: %s", u.Clock, u.Reason)
		}
	}
}

func TestSoftTissueBehindAnOpening(t *testing.T) {
	p := with(hole{z: 150, width: 24, length: 24, sacWidth: 50, sacLength: 50, height: 40, solid: true, neckMm: 8})
	p.fat = 50
	w := analysed(t, p)
	if len(w.PlacesToReview) != 0 || len(w.UnclearPlaces) != 1 || w.UnclearPlaces[0].Reason != unclearSoft {
		t.Errorf("suggested %+v, unclear %+v", w.PlacesToReview, w.UnclearPlaces)
	}
}

func TestFlatLayerOfFatIsUnclear(t *testing.T) {
	w := analysed(t, with(hole{z: 155, width: 30, length: 30, sacWidth: 130, sacLength: 60, height: 13}))
	if len(besides(w)) != 0 || len(w.UnclearPlaces) != 1 || w.UnclearPlaces[0].Reason != unclearBorder {
		t.Errorf("suggested %+v, unclear %+v", w.PlacesToReview, w.UnclearPlaces)
	}
}

func TestStomaIsNoSuggestion(t *testing.T) {
	open := hole{angle: 45, z: 150, width: 24, length: 24, toSkin: true}
	bag := open
	bag.angle, bag.bag = -45, true
	w := analysed(t, with(open, bag))
	if len(w.PlacesToReview) != 0 || len(w.StomaLike) != 2 {
		t.Errorf("suggested %+v, stoma %+v", w.PlacesToReview, w.StomaLike)
	}
}

func TestThickSlices(t *testing.T) {
	h := fatHernia()
	p := with(h)
	w, err := Analyse(t.Context(), p.scan(supine, segment.Spacing{Slice: 5, Row: 1.5, Column: 1.5}, wide), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := only(t, w)
	holdsTruth(t, "opening length", got.Measurements[MeasureOpeningLength], h.length, 6)
	holdsTruth(t, "volume", got.Measurements[MeasureVolume], h.ml(), 6)
	if !strings.Contains(strings.Join(w.Warnings, " "), "Slices of 5.0 mm") || got.Checks[5].Passed {
		t.Errorf("warnings %v, checks %v", w.Warnings, got.Checks)
	}
}

func TestThinPatient(t *testing.T) {
	p := plain()
	p.fat = 6
	w := analysed(t, p)
	if w.SubcutaneousMm > 8 || !strings.Contains(strings.Join(w.Warnings, " "), "little fat") || len(w.PlacesToReview) != 0 {
		t.Errorf("fat %v, warnings %v", w.SubcutaneousMm, w.Warnings)
	}
}

func TestCutWallAndArm(t *testing.T) {
	h := fatHernia()
	p := with(h)
	w, err := Analyse(t.Context(), p.scan(supine, usual, 140), Options{})
	if err != nil {
		t.Fatal(err)
	}
	cut := 0
	for _, a := range w.NotAssessed {
		if a.Reason == skipReasons[skipCut] {
			cut++
		}
	}
	if cut != 2 || w.AssessedShare > 0.9 || !strings.Contains(strings.Join(w.Warnings, " "), "beyond the scanned field") {
		t.Errorf("not assessed %+v, share %v, warnings %v", w.NotAssessed, w.AssessedShare, w.Warnings)
	}
	measured(t, only(t, w), h)

	p = plain()
	p.arm = true
	w, err = Analyse(t.Context(), p.scan(supine, usual, 280), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(w.Warnings, " "), "Arms") || len(w.PlacesToReview) != 0 {
		t.Errorf("warnings %v", w.Warnings)
	}
}
