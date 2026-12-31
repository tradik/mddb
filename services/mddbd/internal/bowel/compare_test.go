package bowel

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/wall"
)

// The content changes from date to date, the outpouchings stay.
func TestCompareDates(t *testing.T) {
	before, after := pouchedOnce(t), laterOnce(t)
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if c.AlignedBy != AlignedByVertebrae || c.ShiftMm != (Vec{}) || len(c.Limits) != 2 || len(c.Warnings) != 0 {
		t.Errorf("aligned by %s, %v, warnings %v", c.AlignedBy, c.ShiftMm, c.Warnings)
	}
	// One of the four lies above the line between the quadrants.
	if len(c.Outpouchings) != 2 {
		t.Fatalf("outpouchings %+v", c.Outpouchings)
	}
	for i, q := range []string{QuadrantUpperLeft, QuadrantLowerLeft} {
		if p := c.Outpouchings[i]; p.Quadrant != q || p.Status != StatusBoth || p.Count.Change != 0 || p.Count.BeyondMeasurementError || p.Count.NotJudged != "" {
			t.Errorf("outpouchings %+v", p)
		}
	}
	// 28 ml of gas in a wall are gone.
	if g := c.GasOutsideBowelMl; !g.BeyondMeasurementError || g.Change >= 0 {
		t.Errorf("gas outside bowel %+v", g)
	}
	if len(c.Widest) != 4 || c.Levels.Change != 0 || len(c.CalibreChanges) != 0 {
		t.Errorf("widest %+v, levels %+v, changes %+v", c.Widest, c.Levels, c.CalibreChanges)
	}
}

// moved is a result at another place in the scanner.
func moved(b *Bowel, by Vec) *Bowel {
	out := *b
	out.Landmarks, out.PlacesToReview = slices.Clone(b.Landmarks), slices.Clone(b.PlacesToReview)
	for i := range out.Landmarks {
		for axis := range by {
			out.Landmarks[i].Mm[axis] += by[axis]
		}
	}
	for i := range out.PlacesToReview {
		for axis := range by {
			out.PlacesToReview[i].Centre.Mm[axis] += by[axis]
		}
	}
	out.FromZMm, out.ToZMm = b.FromZMm+by[2], b.ToZMm+by[2]
	return &out
}

func TestCompareCalibre(t *testing.T) {
	before := blockedOnce(t)
	by := at(10, -20, 300)
	c, err := Compare(before, moved(before, by))
	if err != nil {
		t.Fatal(err)
	}
	if c.ShiftMm != by || len(c.CalibreChanges) != 1 {
		t.Fatalf("shift %v, changes %+v", c.ShiftMm, c.CalibreChanges)
	}
	if p := c.CalibreChanges[0]; p.Status != StatusBoth || *p.ApartMm != 0 || p.CalibreRatio.Change != 0 || c.Contents.GasMl.BeyondMeasurementError || c.Contents.GasMl.NotJudged != "" {
		t.Errorf("change %+v", p)
	}
	// The place lies elsewhere, so it is another one.
	other := moved(before, Vec{})
	for i := range other.PlacesToReview {
		other.PlacesToReview[i].Centre.Mm[0] += matchMm + 5
	}
	if c, err = Compare(before, other); err != nil || len(c.CalibreChanges) != 2 || c.CalibreChanges[0].Status != StatusOnlyBefore || c.CalibreChanges[1].Status != StatusOnlyAfter {
		t.Errorf("changes %+v, %v", c.CalibreChanges, err)
	}
	if c.CalibreChanges[0].After != nil || c.CalibreChanges[1].Before != nil {
		t.Error("a number on the date without the place")
	}
}

func TestCompareOtherScan(t *testing.T) {
	before, after := moved(blockedOnce(t), Vec{}), moved(pouchedOnce(t), Vec{})
	before.Landmarks = append(before.Landmarks[:0:0], Landmark{labelUmbilicus, at(0, -100, 0)})
	after.Landmarks = append(after.Landmarks, Landmark{labelUmbilicus, at(0, -100, 10)})
	after.Gravity, after.SliceMm, after.FromZMm = at(0, -1, 0), before.SliceMm+2, before.FromZMm+90
	before.OutpouchingsAssessed = 0.1
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if c.AlignedBy != AlignedByUmbilicus || c.ShiftMm != at(0, 0, 10) || len(c.Warnings) != 4 {
		t.Errorf("aligned by %s, %v, warnings %v", c.AlignedBy, c.ShiftMm, c.Warnings)
	}
	if c.Contents.GasMl.NotJudged == "" || !strings.Contains(c.Levels.NotJudged, "another position") {
		t.Errorf("contents %+v, levels %+v", c.Contents.GasMl, c.Levels)
	}
	if p := c.Outpouchings; len(p) != 2 || p[0].Status != StatusOnlyAfter || p[0].Count.NotJudged == "" {
		t.Errorf("outpouchings %+v", p)
	}
	states := map[string]string{}
	for _, w := range c.Widest {
		states[w.Class] = w.Status
	}
	if states[ClassUndetermined] != StatusOnlyBefore || states[ClassLarge] != StatusBoth {
		t.Errorf("widest %v", states)
	}
	after.Landmarks = nil
	if _, err := Compare(before, after); !errors.Is(err, ErrNoMatch) {
		t.Error(err)
	}
}

func TestLandmarks(t *testing.T) {
	s := bodyphantom.Levels(0, "L3", "L4")
	if got := landmarksOf(s, &wall.Wall{Umbilicus: &wall.Umbilicus{}}); len(got) != 3 || got[2].Label != labelUmbilicus {
		t.Errorf("landmarks %v", got)
	}
	s.LabelsCertain = false
	if got := landmarksOf(s, &wall.Wall{}); got == nil || len(got) != 0 {
		t.Errorf("landmarks %v of uncertain labels", got)
	}
}
