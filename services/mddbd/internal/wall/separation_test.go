package wall

import (
	"math"
	"slices"
	"strings"
	"testing"

	"mddb/internal/stats"
)

func TestPartsAboveTheReference(t *testing.T) {
	p := upper()
	p.parted = []parted{{170, 220, 30}, {60, 80, 28}}
	m := analysed(t, p).Midline
	if len(m.AboveReference) != 2 {
		t.Fatalf("parts %+v", m.AboveReference)
	}
	first, last := m.AboveReference[0], m.AboveReference[1]
	holdsTruth(t, "length", first.LengthMm, 50, 8)
	if math.Abs(first.TopZMm-220) > 6 || math.Abs(first.BottomZMm-170) > 6 || first.TopLevel != "T12" || first.BottomLevel != "L2" || first.AtLeast {
		t.Errorf("first part %+v", first)
	}
	if math.Abs(first.WidestMm-30) > 3.5 {
		t.Errorf("widest %v", first.WidestMm)
	}
	// The lower one goes on beyond the heights that are looked at.
	if !last.AtLeast || last.TopLevel != "L4" && last.TopLevel != "L5" {
		t.Errorf("last part %+v", last)
	}
	for _, point := range m.Profile {
		if (point.WidthMm == nil) != (point.PlusMinusMm == nil) {
			t.Errorf("point %+v", point)
		}
		if point.ZMm > 180 && point.ZMm < 210 && math.Abs(*point.WidthMm-30) > *point.PlusMinusMm {
			t.Errorf("at %v: %v ± %v", point.ZMm, *point.WidthMm, *point.PlusMinusMm)
		}
	}
}

func TestReferenceOption(t *testing.T) {
	p := upper()
	p.parted = []parted{{170, 220, 30}}
	w, err := Analyse(t.Context(), p.scan(supine, usual, wide), Options{MidlineReferenceMm: 40})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Midline.AboveReference) != 0 || w.Options.MidlineReferenceMm != 40 {
		t.Errorf("parts %+v", w.Midline.AboveReference)
	}
	if l := w.Midline.WidestLocation; l.Level != "" || l.LevelUnknown != levelNoSpine {
		t.Errorf("location %+v", l)
	}
}

func TestStandardPlaces(t *testing.T) {
	p := upper()
	p.parted = []parted{{114, 160, 26}, {60, 88, 16}}
	places := analysed(t, p).Midline.StandardPlaces
	if len(places) != 3 {
		t.Fatalf("places %+v", places)
	}
	for i, want := range []struct {
		name      string
		mm, width float64
	}{{PlaceAboveUmbilicus, 30, 26}, {PlaceAtUmbilicus, 0, 12}, {PlaceBelowUmbilicus, -20, 16}} {
		got := places[i]
		if got.Place != want.name || got.FromUmbilicusMm != want.mm || got.WidthMm == nil || !got.Certain || got.Reason != "" || got.Level == "" {
			t.Errorf("place %+v", got)
			continue
		}
		holdsTruth(t, got.Place, *got.WidthMm, want.width, 4)
		if math.Abs(*got.ZMm-p.navel-want.mm) > 5 {
			t.Errorf("%s at %v", got.Place, *got.ZMm)
		}
	}
}

func TestStandardPlacesWithoutWidth(t *testing.T) {
	a := ready(t, upper())
	a.wall.Umbilicus = &Umbilicus{Centre: Place{Mm: Vec{0, 0, a.sheet.low + 10}}, Certain: true}
	p, _ := a.separate()
	for z := range p.smooth {
		p.smooth[z] = math.NaN()
	}
	for i, want := range []string{reasonNoEdge, reasonNoEdge, reasonOutside} {
		if got := p.standard()[i]; got.Reason != want || got.WidthMm != nil || got.Certain || got.ZMm == nil {
			t.Errorf("place %+v, want %q", got, want)
		}
	}
	if p.value(0) != nil {
		t.Error("a width that does not show has a value")
	}
}

func TestShortPartIsLeftOut(t *testing.T) {
	a := ready(t, upper())
	p, _ := a.separate()
	for z := range p.smooth {
		p.smooth[z] = 10
	}
	p.smooth[20], p.smooth[21] = 40, 40
	if got, _ := p.segments(20); len(got) != 0 {
		t.Errorf("parts %+v", got)
	}
}

func TestWidestBesideTheRibs(t *testing.T) {
	p := upper()
	p.lungFrom, p.sternum = 275, 285
	p.ribs, p.parted = 215, []parted{{225, 330, 34}}
	w := analysed(t, p)
	l := w.Midline.WidestLocation
	if l == nil || !l.NearCostalMargin || l.CostalMarginMm == nil || *l.CostalMarginMm > 8 {
		t.Fatalf("location %+v", l)
	}
	if !strings.Contains(strings.Join(w.Warnings, " "), "farthest apart beside the ribs") {
		t.Errorf("warnings %q", w.Warnings)
	}
}

func TestWidestElsewhere(t *testing.T) {
	at := func(z, widest, mm float64, certain bool) *Wall {
		return &Wall{Umbilicus: &Umbilicus{Centre: Place{Mm: Vec{0, 0, z}}, Certain: certain}, Midline: Midline{
			Widest: &Value{Value: mm, Unit: "mm", Uncertainty: &stats.Uncertainty{PlusMinus: 3}}, WidestAt: &Place{Mm: Vec{0, 0, widest}},
		}}
	}
	for name, c := range map[string]struct {
		after *Wall
		want  int
	}{
		"same place":         {at(50, 150, 30, true), 1},
		"another place":      {at(50, 90, 30, true), 2},
		"doubtful umbilicus": {at(50, 90, 30, false), 3},
		"no change":          {at(50, 90, 21, true), 1},
	} {
		got, err := Compare(at(0, 100, 20, true), c.after)
		if err != nil || len(got.Warnings) != c.want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	c := &Comparison{}
	if c.elsewhere(nil, &Place{}); len(c.Warnings) != 0 {
		t.Error("nothing to compare gives a warning")
	}
}

// The layer lies so deep that the sheet ends before a rib can.
func TestNoRibInADeepLayer(t *testing.T) {
	a := ready(t, upper())
	s := *a.sheet
	s.edge = slices.Clone(s.edge)
	s.edge[s.at(arcRays, 10)] = -inwards
	if s.ribAt(arcRays, 10, 5000) {
		t.Error("a rib where nothing is dense")
	}
}
