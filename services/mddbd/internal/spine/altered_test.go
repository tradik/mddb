package spine

import (
	"math"
	"mddb/internal/segment"
	"slices"
	"testing"
)

// Each change of the phantom is measured and marked, and nothing else is.
func TestAlteredLevels(t *testing.T) {
	wholeScan(t)
	for name, c := range map[string]struct {
		change func(*phantom)
		want   []string
		check  func(*testing.T, *Spine)
	}{
		"narrow disc": {
			func(p *phantom) { p.find("L3").disc = 4.5 },
			[]string{"L3/L4 discHeight"},
			func(t *testing.T, s *Spine) {
				d, _ := discOf(t, s, "L3/L4")
				near(t, "height", d.Heights.mean(), 4.5, 0.8)
				near(t, "ratio", d.HeightRatio, 0.5, 0.1)
				if r := marks(s)["L3/L4 discHeight"]; r.Comparison == nil || math.Abs(*r.Comparison-9) > 1 {
					t.Errorf("compared with %v", r.Comparison)
				}
			},
		},
		"wedge": {
			func(p *phantom) { p.find("L2").frontLoss = 11 },
			[]string{"L2 wedgeRatio"},
			func(t *testing.T, s *Spine) {
				v := vertebraOf(t, s, "L2")
				near(t, "posterior", v.Heights.PosteriorMm, 26.5, 1.2)
				near(t, "anterior", v.Heights.AnteriorMm, 18.5, 1.5)
			},
		},
		"hollow": {
			func(p *phantom) { p.find("L2").middleLoss = 11 },
			[]string{"L2 biconcavityRatio", "L2 bodyHeight"},
			func(t *testing.T, s *Spine) {
				near(t, "middle", vertebraOf(t, s, "L2").Heights.MiddleMm, 17.5, 1.5)
			},
		},
		"low body": {
			func(p *phantom) { p.find("L2").height = 20 },
			[]string{"L2 bodyHeight"},
			func(t *testing.T, s *Spine) {
				near(t, "ratio", vertebraOf(t, s, "L2").HeightRatio, 20.0/28, 0.05)
			},
		},
		"forward slip": {
			func(p *phantom) { p.find("L4").slip = 6 },
			[]string{"L4/L5 sagittalOffsetMm"},
			func(t *testing.T, s *Spine) {
				_, a := discOf(t, s, "L4/L5")
				near(t, "offset", a.SagittalMm, 6, 1)
				near(t, "part", a.SagittalPercent, 100*6/drawnDepth, 4)
			},
		},
		"gas": {
			func(p *phantom) { p.find("L4").gas = 8 },
			[]string{"L4/L5 discGasMl"},
			func(t *testing.T, s *Spine) {
				d, _ := discOf(t, s, "L4/L5")
				near(t, "gas", d.GasMl, 4*math.Pi/3*8*8*2.7/1000, 0.3)
			},
		},
		"calcium": {
			func(p *phantom) { p.find("L1").calcium = 7 },
			[]string{"L1/L2 discCalciumMl"},
			func(t *testing.T, s *Spine) {
				d, _ := discOf(t, s, "L1/L2")
				near(t, "calcium", *d.CalciumMl, 4*math.Pi/3*7*7*2.7/1000, 0.3)
			},
		},
		"rim outgrowth": {
			func(p *phantom) { p.find("L3").rim = 8 },
			[]string{"L3 lowerRimMm"},
			func(t *testing.T, s *Spine) {
				v := vertebraOf(t, s, "L3")
				near(t, "extent", v.LowerRim.ExtentMm, 8, 2)
				if v.LowerRim.VolumeMl < 0.5 || v.LowerRim.Tip == nil || v.LowerRim.Tip.Mm[1] >= v.Centre.Mm[1]-drawnDepth/2 {
					t.Errorf("rim %+v", v.LowerRim)
				}
			},
		},
		"low density": {
			func(p *phantom) { p.find("L2").core = 90 },
			[]string{"L2 trabecularHu"},
			func(t *testing.T, s *Spine) { near(t, "density", *vertebraOf(t, s, "L2").TrabecularHu, 90, 8) },
		},
		"shallow canal": {
			func(p *phantom) { p.find("L3").narrow = 7 },
			[]string{"L3 canalMm"},
			func(t *testing.T, s *Spine) { near(t, "canal", *vertebraOf(t, s, "L3").CanalMm, 10, 1.6) },
		},
		"vessel with contrast agent": {func(p *phantom) { p.aorta = true }, nil, func(*testing.T, *Spine) {}},
	} {
		t.Run(name, func(t *testing.T) {
			p := lumbar()
			c.change(p)
			s := analysed(t, p, supine, millimetre)
			onlyMarks(t, s, c.want...)
			c.check(t, s)
		})
	}
}

// Two vertebrae grown together: the boundary is listed, and the others keep
// their names.
func TestLostBoundary(t *testing.T) {
	wholeScan(t)
	p := lumbar()
	p.find("L2").fused = true
	s := analysed(t, p, supine, millimetre)
	r, ok := marks(s)["L2/L3 endplateUnclear"]
	if !ok || r.Box.Slices.Start >= r.Box.Slices.End {
		t.Fatalf("marked %v", marks(s))
	}
	if want := []string{"T11", "T12", "L1", "L4", "L5"}; !slices.Equal(labels(s), want) || s.LabelBasis != BasisRibsAndSacrum {
		t.Errorf("labels %v by %s", labels(s), s.LabelBasis)
	}
	if len(s.Warnings) != 1 {
		t.Errorf("warnings %v", s.Warnings)
	}
}

// Of the vertebra above the first disc too little shows to say how it lies.
func TestScanEndsBesideDisc(t *testing.T) {
	wholeScan(t)
	p := lumbar()
	p.cut = 12
	s := analysed(t, p, supine, millimetre)
	if s.Discs[0].Label != "T10/T11" || s.alignment(0) != nil || len(s.Alignments) != len(s.Discs)-1 {
		t.Errorf("%d discs from %s and %d alignments", len(s.Discs), s.Discs[0].Label, len(s.Alignments))
	}
	onlyMarks(t, s)
	c, err := Compare(normal(t), s, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range c.Levels {
		if l.Kind == KindAlignment && l.Label == "T10/T11" {
			t.Error("an alignment that is missing in one series is compared")
		}
	}
}

func TestThickSlices(t *testing.T) {
	wholeScan(t)
	s := analysed(t, lumbar(), supine, segment.Spacing{Slice: 3, Row: 1, Column: 1})
	onlyMarks(t, s)
	for _, v := range s.Vertebrae {
		near(t, v.Label+" height", v.Heights.mean(), 28, 1.5)
	}
	if s.Discs[0].CalciumMl != nil {
		t.Error("calcium is measured in thick slices")
	}
	if len(s.Warnings) != 1 || s.Confidence >= normal(t).Confidence {
		t.Errorf("warnings %v, confidence %v", s.Warnings, s.Confidence)
	}
}
