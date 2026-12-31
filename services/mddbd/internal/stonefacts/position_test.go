package stonefacts

import (
	"math"
	"slices"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/review"
	"mddb/internal/segment"
)

func TestPosition(t *testing.T) {
	for _, c := range []struct {
		z        float64
		third    string
		possible int
	}{{-20, ThirdLower, 1}, {0, ThirdMiddle, 1}, {20, ThirdUpper, 1}, {-10, ThirdMiddle, 2}} {
		b := adult(ball{Centre: Vec{80, 25, c.z}, Radius: round(4)})
		how := scanner(bodyphantom.Prone, spacing, b)
		how.From, how.To = Vec{45, -10, -42}, Vec{120, 60, 42}
		p := analysed(t, inputOf(b, how), Options{}).Position
		if p.Third != c.third || len(p.ThirdsPossible) != c.possible || !slices.Contains(p.ThirdsPossible, c.third) {
			t.Errorf("at %g: %s, possible %v", c.z, p.Third, p.ThirdsPossible)
		}
		contains(t, "place on the axis", p.Along, (c.z+34)/68)
		contains(t, "length", p.KidneyLengthMm, 68)
		if math.Abs(p.FromKidneyCentreMm[0]-c.z) > 2 || math.Abs(p.FromKidneyCentreMm[1]) > 1 {
			t.Errorf("from the centre %v", *p.FromKidneyCentreMm)
		}
		if p.Region == "" {
			t.Errorf("no region: %s", p.RegionReason)
		}
	}
}

func TestNoPosition(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(4)})
	how := scanner(bodyphantom.Supine, spacing, b)
	how.From, how.To = Vec{45, -10, -42}, Vec{120, 60, 42}
	in := inputOf(b, how)
	whole := in.Kidney
	in.Kidney = nil
	if p := analysed(t, in, Options{}).Position; p.Reason != ReasonNoKidney || p.Along != nil {
		t.Errorf("without a kidney: %+v", p)
	}
	in.Kidney = bodyphantom.MaskOf(in.Series, func(p Vec) bool { return math.Hypot(p[0]-80, p[1]-25) < 20 })
	if p := analysed(t, in, Options{}).Position; p.Reason != ReasonKidneyCut {
		t.Errorf("a kidney that is cut off: %+v", p)
	}
	in.Kidney = bodyphantom.MaskOf(in.Series, inBall(ball{Centre: Vec{80, 25, 0}, Radius: round(24)}))
	if p := analysed(t, in, Options{}).Position; math.Abs(p.LongAxis[2]) != 1 {
		t.Errorf("a round kidney: %v", *p.LongAxis)
	}
	// The kidney does not hold the focus.
	in.Kidney = bodyphantom.MaskOf(in.Series, inBall(ball{Centre: Vec{80, 50, 0}, Radius: Vec{8, 8, 30}}))
	if p := analysed(t, in, Options{}).Position; p.RegionReason != reasonNoSuchFocus {
		t.Errorf("another kidney: %+v", p)
	}
	in.Kidney = whole
	in.Series.SliceDirection = Vec{0, 0.1, math.Sqrt(1 - 0.01)}
	if p := analysed(t, in, Options{}).Position; p.RegionReason != reasonRightAngles || p.Third == "" {
		t.Errorf("slices at an angle: %+v", p)
	}
}

// Contrast agent, stated or seen, limits the density.
func TestContrastAgent(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(4)})
	how := scanner(bodyphantom.Supine, segment.Spacing{Slice: 3, Row: 1.5, Column: 1.5}, b)
	in := inputOf(b, how)
	yes := true
	in.ContrastAgent = &yes
	f := analysed(t, in, Options{})
	if !f.Density.ContrastLimits || f.Density.ContrastReason != reasonContrastAgent || f.PlanningFactors[1].Reason == "" {
		t.Errorf("stated: %+v", f.Density)
	}
	for _, e := range f.OutcomeEstimates {
		if e.Applicable {
			t.Errorf("%s is applied after contrast agent", e.Model)
		}
	}
	b.KidneyHu, in.ContrastAgent = 180, nil
	enhanced := inputOf(b, how)
	if f = analysed(t, enhanced, Options{}); f.Density.ContrastReason != review.ContrastEnhanced || f.Position.RegionReason != review.ContrastEnhanced {
		t.Errorf("seen: %+v %+v", f.Density, f.Position)
	}
}
