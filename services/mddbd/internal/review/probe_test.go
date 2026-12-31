package review

import (
	"context"
	"errors"
	"math"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/segment"
)

var calyx = register.Vec{60, -20, -72}

func usualRules() ProbeRules {
	return ProbeRules{MinZ: 3, MinDifferenceHU: 20, DenseHU: 130, ResidualMm: 1, SizeMm: 6, SliceMm: 2}
}

func probe(t *testing.T, s *Structure, place register.Vec, rules ProbeRules) Probe {
	t.Helper()
	p, err := s.Probe(t.Context(), place, rules)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A place where a focus lies at another date is measured also where none is
// found.
func TestProbe(t *testing.T) {
	faint, urine := drawn{ball(62, -19, -73, 3), 105}, drawn{hollow, 5}
	for name, c := range map[string]struct {
		shapes []drawn
		state  string
	}{
		"a faint precursor": {[]drawn{faint, urine}, StateRaised},
		"no precursor":      {[]drawn{urine}, StateNotRaised},
		"a clear focus":     {[]drawn{{ball(60, -20, -72, 3), 700}, urine}, StateRaised},
	} {
		p := probe(t, kidney(t, c.shapes...), calyx, usualRules())
		if p.State != c.state || len(p.Spheres) != 2 || p.RadiusMm != 6 || p.FalseMarks == nil || p.Reason != "" {
			t.Errorf("%s: %+v", name, p)
		}
		if p.Spheres[0].Voxels >= p.Spheres[1].Voxels || p.Spheres[1].Errors.PlusMinus <= 0 || p.PeakError.PlusMinus <= 0 {
			t.Errorf("%s: spheres %+v", name, p.Spheres)
		}
	}
	p := probe(t, kidney(t, faint, urine), calyx, usualRules())
	if g := p.Brightest; g == nil || !near(g.OffsetMm, math.Sqrt(6), 1.5) || !near(g.MaxDiameterMm, 6, g.DiameterError.PlusMinus) || g.OffsetError.PlusMinus < 1 {
		t.Errorf("%+v", g)
	}
	if near(p.PeakHU, 105, 25) == false || *p.OverTissue.ZRobust < 3 || p.Centre() == (segment.Voxel{}) {
		t.Errorf("%+v", p)
	}
}

func TestProbeOfAPlaceThatSaysNothing(t *testing.T) {
	s := kidney(t, drawn{hollow, 5})
	rules := usualRules()
	rules.ResidualMm = 7
	if p := probe(t, s, calyx, rules); p.State != StateNotAssessable || p.Reason != ReasonResidual {
		t.Errorf("%+v", p)
	}
	if p := probe(t, s, register.Vec{60, -20, 5000}, usualRules()); p.Reason != ReasonOutside {
		t.Errorf("%+v", p)
	}
	rules = usualRules()
	rules.SizeMm, rules.SliceMm = 1.5, 5
	p := probe(t, s, calyx, rules)
	if p.State != StateNotAssessable || p.Reason != "slices of 5 mm are too thick to show a focus of 1.5 mm" {
		t.Errorf("%+v", p)
	}
	// All of the organ is dense.
	rules = usualRules()
	rules.DenseHU = -200
	if p := probe(t, s, calyx, rules); p.State != StateNotAssessable || p.Tissue.Voxels != 0 {
		t.Errorf("%+v", p)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Probe(stopped, calyx, usualRules()); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

// A focus thinner than a slice shows a part of its density; the interval says
// so.
func TestProbeReckonsWithThickSlices(t *testing.T) {
	rules := usualRules()
	rules.SizeMm, rules.SliceMm = 3, 5
	p := probe(t, kidney(t, drawn{ball(60, -20, -72, 3), 105}, drawn{hollow, 5}), calyx, rules)
	if i := p.PeakError.Interval; p.PeakError.Bias == "" || i.High-p.PeakHU <= p.PeakHU-i.Low {
		t.Errorf("%+v", p.PeakError)
	}
}

func TestMeasuredParts(t *testing.T) {
	at := ball(82, -20, -40, 6)
	s := kidney(t, drawn{at, 75})
	box := func(c register.Vec, r float64) segment.Box {
		v, _ := s.frame.Nearest(c)
		return s.frame.Around(segment.Box{Slices: one(v.Slice), Rows: one(v.Row), Columns: one(v.Column)}, r)
	}
	m, ok := s.MeasureBox(box(at.Centre, 1))
	if !ok || !near(m.Density.Mean, 75, m.Density.MeanCI95.High-m.Density.Mean) || *m.ZRobust < 1 || m.SurroundMeanHu == nil {
		t.Errorf("%+v", m)
	}
	if _, ok := s.MeasureBox(segment.Box{}); ok {
		t.Error("measured nothing")
	}
	s.Errors = nil
	if m, _ := s.MeasureBox(box(at.Centre, 9)); m.CNR != nil || m.Density.Blocks < 2 {
		t.Errorf("%+v", m)
	}
	// The whole organ has nothing beside it.
	whole, _ := s.mask.Bounds()
	if m, _ := s.MeasureBox(whole); m.SurroundMeanHu != nil {
		t.Errorf("%+v", m)
	}
}

// The area of a drawn organ does not depend on how it lies to the grid.
func TestArea(t *testing.T) {
	for name, organ := range map[string]string{"spleen": phantom.Spleen} {
		s := structure(t, Other, phantom.Plain(), organ, 0, 100)
		volume := s.VolumeMl() * 1000
		least := math.Cbrt(36 * math.Pi * volume * volume) // that of a ball
		if a := s.AreaMm2(); a < 0.97*least || a > 1.6*least {
			t.Errorf("%s: %g mm², a ball has %g", name, a, least)
		}
	}
	round := structure(t, Other, draw(phantom.Plain(), drawn{ball(-60, -55, 20, 25), 1500}), phantom.Liver, 1300, 1700)
	if a, want := round.AreaMm2(), 4*math.Pi*25*25; !near(a, want, 0.05*want) {
		t.Errorf("%g of %g", a, want)
	}
	flat := phantom.Ellipsoid{Centre: [3]float64{-60, -55, 20}, Radius: [3]float64{12, 30, 20}}
	a := structure(t, Other, draw(phantom.Plain(), drawn{flat, 1500}), phantom.Liver, 1300, 1700).AreaMm2()
	const p = 1.6075 // Thomsen's formula, within 1.1 %
	pow := func(a, b float64) float64 { return math.Pow(a*b, p) }
	if want := 4 * math.Pi * math.Pow((pow(12, 30)+pow(12, 20)+pow(30, 20))/3, 1/p); !near(a, want, 0.06*want) {
		t.Errorf("%g of %g", a, want)
	}
}
