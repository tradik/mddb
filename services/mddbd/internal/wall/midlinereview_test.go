package wall

import (
	"math"
	"slices"
	"strings"
	"testing"

	"mddb/internal/segment"
)

func separations(w *Wall) []PlaceToReview {
	return slices.DeleteFunc(slices.Clone(w.PlacesToReview), func(p PlaceToReview) bool { return p.Kind != KindSeparation })
}

// Every part above the reference is suggested with its own numbers.
func TestSeparationIsSuggested(t *testing.T) {
	p := upper()
	p.parted = []parted{{170, 220, 30}, {60, 80, 28}}
	w := analysed(t, p)
	got := separations(w)
	if len(got) != 2 || len(w.Midline.AboveReference) != 2 {
		t.Fatalf("suggested %+v, parts %+v", got, w.Midline.AboveReference)
	}
	first, last := got[0], got[1]
	holdsTruth(t, "width", first.Measurements[MeasureSeparation], 30, 4)
	holdsTruth(t, "length", first.Measurements[MeasureSeparationLength], 50, 8)
	if first.Location != LocationAboveUmbilicus || first.Side != "" || first.Level == "" || math.Abs(math.Remainder(first.Clock, 12)) > 0.2 || first.Mask != nil {
		t.Errorf("%+v", first)
	}
	if z := first.Centre.Mm[2]; z < 170 || z > 220 || math.Abs(first.Centre.Mm[0]) > 4 {
		t.Errorf("centre %+v", first.Centre)
	}
	if part := first.Segment; part == nil || !part.BeyondMeasurementError || *part != w.Midline.AboveReference[0] || first.Box.Slices.End-first.Box.Slices.Start < 15 ||
		first.Box.Columns.End <= first.Box.Columns.Start {
		t.Errorf("part %+v, box %+v", part, first.Box)
	}
	reasons := strings.Join(first.Reasons, " ")
	for _, text := range []string{"From T12 to L2 the rectus muscles are more than 20 mm apart", "doi:10.1093/bjs/znab128", "outline of a muscle is wrong"} {
		if !strings.Contains(reasons, text) {
			t.Errorf("no %q in %q", text, reasons)
		}
	}
	if len(first.Reasons) != 2 || !strings.Contains(strings.Join(last.Reasons, " "), "at least this long") || last.Location != LocationBelowUmbilicus {
		t.Errorf("reasons %q, last %+v", first.Reasons, last)
	}
}

// A part above the reference by less than the error is listed there only.
func TestSeparationWithinTheError(t *testing.T) {
	p := upper()
	p.parted = []parted{{170, 220, 22}}
	w := analysed(t, p)
	if len(w.Midline.AboveReference) == 0 || w.Midline.AboveReference[0].BeyondMeasurementError || len(separations(w)) != 0 {
		t.Errorf("parts %+v, suggested %+v", w.Midline.AboveReference, w.PlacesToReview)
	}
}

func TestSeparationNearTheRibs(t *testing.T) {
	p := upper()
	p.lungFrom, p.sternum = 275, 285
	p.ribs, p.parted = 215, []parted{{225, 330, 34}}
	got := separations(analysed(t, p))
	if len(got) == 0 || !strings.Contains(strings.Join(got[0].Reasons, " "), "near the ribs") || slices.Contains(got[0].Checks, Check{"awayFromRibs", true}) {
		t.Errorf("suggested %+v", got)
	}
}

func TestSeparationReasons(t *testing.T) {
	a := ready(t, upper())
	a.opts.MidlineReferenceMm = 25
	a.wall.PlacesToReview = []PlaceToReview{{Kind: KindWallOpening, Centre: Place{Mm: Vec{0, 0, 100}}}}
	p, _ := a.separate()
	for _, c := range []struct {
		part MidlineSegment
		want string
		n    int
	}{
		{MidlineSegment{TopZMm: 90, BottomZMm: 60}, "Over this height the rectus muscles are more than 25 mm apart", 2},
		{MidlineSegment{TopZMm: 120, BottomZMm: 60, TopLevel: "L3", BottomLevel: "L3"}, "At L3 the rectus", 3},
	} {
		got := p.separationReasons(c.part, false)
		if len(got) != c.n || !strings.HasPrefix(got[0], c.want) || !strings.Contains(got[0], "limit set for this analysis") {
			t.Errorf("%q", got)
		}
	}
	// No row of the part shows both edges itself.
	row := 20
	for z := range p.own {
		p.own[z], p.smooth[z] = math.NaN(), 30
	}
	p.smooth[row+1] = 40
	if got := p.widestRow(row, row+5); got != row+1 {
		t.Errorf("row %d", got)
	}
	p.own[row+3] = 30
	if got := p.widestRow(row, row+5); got != row+3 {
		t.Errorf("row %d, want the one that shows", got)
	}
	got := p.review(MidlineSegment{LengthMm: Value{Value: 40}}, row)
	if got.Clock != 12 || got.Measurements[MeasureSeparation].Value != 30 {
		t.Errorf("%+v", got)
	}
}

// The same part is matched by the heights it covers, wherever it is widest.
func TestCompareSeparations(t *testing.T) {
	part := func(top, bottom, widest float64) PlaceToReview {
		return PlaceToReview{Kind: KindSeparation, Clock: 12, Centre: Place{Voxel: segment.Point{}, Mm: Vec{0, 0, widest}}, Segment: &MidlineSegment{TopZMm: top, BottomZMm: bottom}}
	}
	levels := []Level{{"L3", 100}}
	before := &Wall{Levels: levels, PlacesToReview: []PlaceToReview{part(200, 100, 190)}}
	after := &Wall{Levels: levels, PlacesToReview: []PlaceToReview{part(250, 210, 215), part(205, 190, 195), part(180, 100, 105)}}
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Places) != 3 || c.Places[0].Status != StatusBoth || *c.Places[0].After != 2 {
		t.Errorf("%+v", c.Places)
	}
}
