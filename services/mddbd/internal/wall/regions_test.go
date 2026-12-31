package wall

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

func hips() *phantom {
	p := plain()
	p.low, p.high, p.pelvis, p.cords, p.fat = -50, 100, true, [2]float64{12, 14}, 40
	return p
}

func TestNormalGroins(t *testing.T) {
	w := analysed(t, hips())
	g := w.Groin
	if !g.Assessable || len(w.PlacesToReview) != 0 {
		t.Fatalf("groin %+v, suggested %+v", g, w.PlacesToReview)
	}
	holdsTruth(t, "right cord", *g.Right.CalibreMm, 12, 3)
	holdsTruth(t, "left cord", *g.Left.CalibreMm, 14, 3)
}

func TestGroinProtrusion(t *testing.T) {
	for name, c := range map[string]struct {
		cords [2]float64
		gas   bool
		side  string
	}{"left": {[2]float64{12, 32}, false, SideLeft}, "right with bowel": {[2]float64{28, 12}, true, SideRight}} {
		t.Run(name, func(t *testing.T) {
			p := hips()
			p.cords, p.cordGas = c.cords, c.gas
			w := analysed(t, p)
			got := only(t, w)
			if got.Kind != KindGroin || got.Side != c.side || got.Mask.Count() == 0 || got.Confidence < 0.6 {
				t.Errorf("got %s %s with %v", got.Kind, got.Side, got.Confidence)
			}
			holdsTruth(t, "calibre", got.Measurements[MeasureCalibre], max(c.cords[0], c.cords[1]), 5)
			if got.Measurements[MeasureExcess].Value < 10 || (w.Groin.AsymmetryMl.Value > 0) != (c.side == SideLeft) {
				t.Errorf("excess %+v, asymmetry %+v", got.Measurements[MeasureExcess], w.Groin.AsymmetryMl)
			}
		})
	}
}

// Nothing in the groin is no structure of 0 mm.
func TestGroinWithoutAStructure(t *testing.T) {
	b := &baseline{Planes: &trunk.Planes{}}
	b.Grid.Size = [3]float64{1.5, 1.5, 3}
	for _, c := range []struct {
		area, radius []float64
		reason       string
		area2        *float64
	}{
		{[]float64{0, 0, 0, 0}, []float64{0, 0, 0, 0}, reasonNoStructure, nil},
		{[]float64{0, 1.2, 0, 0}, []float64{0, 6, 0, 0}, reasonFewPlanes, new(1.2)},
	} {
		s := &grooveSide{area: c.area, radius: c.radius, ml: 1, gasMl: 1, cells: []int{}}
		got := s.result(b, 1)
		if got.CalibreMm != nil || got.Reason != c.reason || (got.AreaCm2 == nil) != (c.area2 == nil) || got.AreaCm2 != nil && *got.AreaCm2 != *c.area2 {
			t.Errorf("%+v", got)
		}
	}
	a := ready(t, plain())
	gas := func() *grooveSide { return &grooveSide{ml: 1, cells: []int{0}} }
	g := Groin{Assessable: true, Left: &GroinSide{GasMl: 1, Reason: reasonFewPlanes}, Right: &GroinSide{Reason: reasonNoStructure}, AsymmetryMl: &Value{Value: 1, Uncertainty: &stats.Uncertainty{PlusMinus: 1}}}
	a.wall.PlacesToReview = nil
	a.groinPlaces(&g, [2]*grooveSide{gas(), gas()})
	if n := len(a.wall.PlacesToReview); n != 1 {
		t.Fatalf("%d places", n)
	}
	if _, has := a.wall.PlacesToReview[0].Measurements[MeasureCalibre]; has {
		t.Error("a diameter that was not measured is listed")
	}
}

func TestOpeningAboveTheGroin(t *testing.T) {
	p := hips()
	p.holes = []hole{{angle: -28, z: 75, width: 16, length: 16, sacWidth: 30, sacLength: 30, height: 16}}
	if got := only(t, analysed(t, p)); got.Location != LocationGroin || got.Side != SideRight {
		t.Errorf("got %s %s", got.Location, got.Side)
	}
}

func TestGroinsOutsideTheField(t *testing.T) {
	p := hips()
	w, err := Analyse(t.Context(), p.scan(supine, usual, 135), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if w.Groin.Assessable || w.Groin.Reason != reasonGroinCut {
		t.Errorf("groin %+v", w.Groin)
	}
	p = plain()
	if w := analysed(t, p); w.Groin.Assessable || w.Groin.Reason != reasonNoPelvis {
		t.Errorf("groin %+v", w.Groin)
	}
}

func chestPhantom() *phantom {
	p := plain()
	p.low, p.high, p.lungFrom = 170, 320, 230
	return p
}

func TestHiatus(t *testing.T) {
	w := analysed(t, chestPhantom())
	if h := w.Hiatus; !h.Assessable || h.AboveMm.Value != 0 || h.WidthMm != nil || len(w.PlacesToReview) != 0 {
		t.Errorf("hiatus %+v, suggested %+v", h, w.PlacesToReview)
	}
	for name, change := range map[string]func(*phantom){
		"gas": func(p *phantom) { p.stomach = 30 },
		"fat": func(p *phantom) { p.chestFat = true },
	} {
		t.Run(name, func(t *testing.T) {
			p := chestPhantom()
			change(p)
			got := only(t, analysed(t, p))
			if got.Kind != KindHiatus || got.Location != LocationHiatus || len(got.Reasons) != 1 || got.Mask.Count() == 0 {
				t.Errorf("got %+v", got)
			}
			holdsTruth(t, "above the diaphragm", got.Measurements[MeasureAboveDiaphragm], 45, 8)
			truth := 30.0
			if name == "fat" {
				truth = 56
			}
			holdsTruth(t, "width", got.Measurements[MeasureHiatusWidth], truth, 5)
		})
	}
}

func TestHiatusWithoutLandmarks(t *testing.T) {
	a := ready(t, chestPhantom())
	a.wall = &Wall{}
	a.hiatus()
	if h := a.wall.Hiatus; h.Assessable || h.Reason != reasonNoColumn {
		t.Errorf("hiatus %+v", h)
	}
	// A column that ends far below the lungs does not help.
	a.opts.Spine = plain().column()
	a.opts.Spine.Vertebrae = a.opts.Spine.Vertebrae[:4]
	a.hiatus()
	if h := a.wall.Hiatus; h.Assessable || h.Reason != reasonNoChest {
		t.Errorf("hiatus %+v", h)
	}
}

func TestMidlineHidden(t *testing.T) {
	p := plain()
	p.between = 150 // the edges lie farther out than they are looked for
	m := analysed(t, p).Midline
	if m.Assessable || m.Reason == "" || m.Widest != nil {
		t.Errorf("midline %+v", m)
	}
	p.between = 0
	m = analysed(t, p).Midline
	if !m.Assessable || m.Widest.Value > 1 {
		t.Errorf("midline %+v", m)
	}
	if _, ok := medianAround([]float64{math.NaN(), 1, math.NaN()}, 1, 1); ok {
		t.Error("one value of three is enough")
	}
}

func TestSagittalSlices(t *testing.T) {
	h := fatHernia()
	p := with(h)
	w, err := Analyse(t.Context(), p.scan([3]Vec{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}}, segment.Spacing{Slice: 2, Row: 1.5, Column: 1.5}, wide), Options{})
	if err != nil {
		t.Fatal(err)
	}
	measured(t, only(t, w), h)
}
