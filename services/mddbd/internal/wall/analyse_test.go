package wall

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
)

func fatHernia() hole {
	return hole{angle: 0, z: 150, width: 24, length: 30, sacWidth: 50, sacLength: 50, height: 17}
}

// with is the plain phantom with some holes.
func with(h ...hole) *phantom {
	p := plain()
	p.holes = h
	return p
}

// besides are the suggestions other than parts of the midline: a drawn opening in
// the midline moves the rectus muscles apart, too.
func besides(w *Wall) []PlaceToReview {
	return slices.DeleteFunc(slices.Clone(w.PlacesToReview), func(p PlaceToReview) bool { return p.Kind == KindSeparation })
}

// only gives the single suggestion of a result besides parts of the midline.
func only(t *testing.T, w *Wall) *PlaceToReview {
	t.Helper()
	places := besides(w)
	if len(places) != 1 {
		t.Fatalf("%d places are suggested: %+v", len(places), places)
	}
	return &places[0]
}

// measured checks a suggestion against the drawn opening.
func measured(t *testing.T, p *PlaceToReview, h hole) {
	t.Helper()
	holdsTruth(t, "opening width", p.Measurements[MeasureOpeningWidth], h.width, 4)
	holdsTruth(t, "opening length", p.Measurements[MeasureOpeningLength], h.length, 4)
	holdsTruth(t, "opening area", p.Measurements[MeasureOpeningArea], math.Pi/4*h.width*h.length/100, 1)
	sacWidth := h.sacWidth
	if h.chord > 0 {
		sacWidth = h.chord
	}
	holdsTruth(t, "sac width", p.Measurements[MeasureSacWidth], sacWidth, 4)
	holdsTruth(t, "sac length", p.Measurements[MeasureSacLength], h.sacLength, 4.1)
	holdsTruth(t, "height", p.Measurements[MeasureHeight], h.height, max(2.5, 0.06*h.sacWidth))
	holdsTruth(t, "volume", p.Measurements[MeasureVolume], h.ml(), max(4, 0.1*h.ml()))
	holdsTruth(t, "neck to sac", p.Measurements[MeasureNeckToSac], h.width/sacWidth, 0.1)
}

func TestMidlineOpeningInAllPositions(t *testing.T) {
	h := fatHernia()
	for name, directions := range map[string][3]Vec{"supine": supine, "prone": prone, "on the side": onTheSide} {
		t.Run(name, func(t *testing.T) {
			p := with(h)
			w, err := Analyse(t.Context(), p.scan(directions, usual, wide), Options{Spine: p.column()})
			if err != nil {
				t.Fatal(err)
			}
			got := only(t, w)
			measured(t, got, h)
			if got.Kind != KindWallOpening || got.Location != LocationMidline || got.Side != "" || got.Level != "L2" || got.Confidence < 0.8 {
				t.Errorf("got %s %s %q %s with %v", got.Kind, got.Location, got.Side, got.Level, got.Confidence)
			}
			if math.Abs(math.Remainder(got.Clock, 12)) > 0.2 || got.Contents.Fat < 0.9 {
				t.Errorf("at %v with %+v", got.Clock, got.Contents)
			}
			// The mask holds what was measured, in the place it was drawn.
			voxel := usual.Slice * usual.Row * usual.Column / 1000
			if ml := float64(got.Mask.Count()) * voxel; math.Abs(ml-got.Measurements[MeasureVolume].Value) > 2 {
				t.Errorf("the mask holds %.1f ml", ml)
			}
			b := got.Box
			v := got.Centre.Voxel
			if v.Slice < float64(b.Slices.Start) || v.Slice > float64(b.Slices.End) || math.Abs(got.Centre.Mm[2]-h.z) > 3 {
				t.Errorf("centre %+v, box %+v", got.Centre, b)
			}
		})
	}
}

func TestLargeProtrusions(t *testing.T) {
	wideSac := hole{z: 160, width: 50, length: 50, sacWidth: 100, sacLength: 76, height: 18, chord: 95}
	bowel := hole{z: 160, width: 50, length: 50, sacWidth: 80, sacLength: 80, height: 38, bowel: true}
	for name, h := range map[string]hole{"wide": wideSac, "high, with bowel": bowel} {
		t.Run(name, func(t *testing.T) {
			p := with(h)
			p.low, p.high = 100, 220
			if h.height > p.fat {
				p.fat = 50
			}
			got := only(t, analysed(t, p))
			if !h.bowel {
				measured(t, got, h)
			} else if !strings.Contains(strings.Join(got.Reasons, " "), "Bowel fills the opening") || got.Measurements[MeasureOpeningArea].Value < 8 {
				t.Errorf("area %+v, reasons %v", got.Measurements[MeasureOpeningArea], got.Reasons)
			}
		})
	}
}

func TestLateralOpening(t *testing.T) {
	left, right := fatHernia(), fatHernia()
	left.angle, right.angle = 75, -50
	w := analysed(t, with(left, right))
	if len(w.PlacesToReview) != 2 {
		t.Errorf("suggested %+v", w.PlacesToReview)
	}
	got := at(t, w, SideLeft)
	measured(t, got, left)
	if got.Location != LocationLateral || math.Abs(got.Clock-2.5) > 0.1 {
		t.Errorf("got %s at %v", got.Location, got.Clock)
	}
	if got = at(t, w, SideRight); math.Abs(got.Clock-10.3) > 0.1 {
		t.Errorf("got %v", got.Clock)
	}
}

func TestBowelInTheOpening(t *testing.T) {
	deep := fatHernia()
	deep.bowel, deep.angle = true, -50
	// Bowel right under the skin is no stoma.
	underSkin := deep
	underSkin.angle, underSkin.height = 50, 24
	w := analysed(t, with(deep, underSkin))
	if len(w.StomaLike) != 0 || len(w.PlacesToReview) != 2 {
		t.Errorf("suggested %+v, stoma %+v", w.PlacesToReview, w.StomaLike)
	}
	if c := at(t, w, SideLeft).Contents; c.Gas < 0.2 {
		t.Errorf("under the skin %+v", c)
	}
	got := at(t, w, SideRight)
	if got.Contents.Gas < 0.2 || got.Contents.SoftTissue < 0.2 {
		t.Errorf("contents %+v", got.Contents)
	}
	// Bowel fills the opening, and its wall cannot be told from muscle.
	width := got.Measurements[MeasureOpeningWidth]
	if math.Abs(width.Value-deep.width) > 9 || width.Value+1.5*width.Uncertainty.PlusMinus < deep.width {
		t.Errorf("width %+v", width)
	}
}

func TestOpeningsNearTheUmbilicus(t *testing.T) {
	small := hole{width: 14, length: 14, sacWidth: 26, sacLength: 26, height: 14}
	above, below, beside := small, small, small
	above.z, below.z = 190, 128
	beside.z, beside.angle = 160, 11
	for name, c := range map[string]struct {
		holes []hole
		want  []string
	}{
		"above and below": {[]hole{above, below}, []string{LocationBelowUmbilicus, LocationAboveUmbilicus}},
		"beside":          {[]hole{beside}, []string{LocationUmbilicus}},
	} {
		t.Run(name, func(t *testing.T) {
			p := with(c.holes...)
			p.navel, p.high = 160, 215
			w := analysed(t, p)
			if w.Umbilicus == nil || math.Abs(w.Umbilicus.Centre.Mm[2]-160) > 6 {
				t.Fatalf("umbilicus %+v", w.Umbilicus)
			}
			var got []string
			for _, place := range besides(w) {
				got = append(got, place.Location)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestContourFollowsTheMuscles(t *testing.T) {
	p := plain()
	s := p.scan(supine, usual, wide)
	w, err := Analyse(t.Context(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if w.ContourSliceReason != "" {
		t.Error(w.ContourSliceReason)
	}
	for _, r := range w.Contour {
		if at := s.Origin[2] + float64(derefSlice(r.Slice))*usual.Slice; math.Abs(at-r.ZMm) > usual.Slice/2+0.1 {
			t.Errorf("slice at %v of a ring at %v", at, r.ZMm)
		}
		for i, v := range r.Points {
			x := s.Origin[0] + v.Column*usual.Column
			y := s.Origin[1] + v.Row*usual.Row
			radius := math.Hypot(x, y)
			if off := radius - polar(halfWidth-p.fat, halfDepth-p.fat, x/radius, -y/radius); math.Abs(off) > 2.5 {
				t.Fatalf("at %v mm point %d is %.1f mm off", r.ZMm, i, off)
			}
		}
	}
	if w.Levels == nil || len(w.Levels) != 0 || w.Hiatus.Assessable || !strings.Contains(strings.Join(w.Warnings, " "), "vertebrae") {
		t.Errorf("levels %v, hiatus %+v, warnings %v", w.Levels, w.Hiatus, w.Warnings)
	}
	if _, err := json.Marshal(w); err != nil {
		t.Error(err)
	}
}

func derefSlice(slice *int) int {
	if slice == nil {
		return -1
	}
	return *slice
}

// The slices of a coronal series run through every ring.
func TestContourAcrossTheSlices(t *testing.T) {
	coronal := [3]Vec{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}}
	w, err := Analyse(t.Context(), plain().scan(coronal, usual, wide), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if w.ContourSliceReason != reasonRingCut || slices.ContainsFunc(w.Contour, func(r Ring) bool { return r.Slice != nil }) {
		t.Errorf("%q", w.ContourSliceReason)
	}
	// The place in the midline lies in one slice all the same.
	if m := w.Midline; math.Abs(float64(m.WidestLocation.Slice)-m.WidestAt.Voxel.Slice) > 0.5 {
		t.Errorf("slice %d of %+v", m.WidestLocation.Slice, m.WidestAt)
	}
}

func TestScarBesideAnOpening(t *testing.T) {
	p := with(hole{z: 150, angle: -4, width: 16, length: 16, sacWidth: 28, sacLength: 28, height: 14})
	p.scar = true
	got := only(t, analysed(t, p))
	if !strings.Contains(strings.Join(got.Reasons, " "), "scar") {
		t.Errorf("reasons %v", got.Reasons)
	}
}
