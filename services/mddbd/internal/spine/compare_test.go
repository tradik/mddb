package spine

import (
	"errors"
	"testing"
)

func TestCompareByLabels(t *testing.T) {
	wholeScan(t)
	before := normal(t)
	p := lumbar()
	p.blocks = p.blocks[1:] // the later scan begins one vertebra lower
	p.find("L3").disc = 5
	p.find("L4").gas = 9
	p.find("L2").core = 120
	p.find("L1").frontLoss = 6
	after := analysed(t, p, prone, millimetre)
	c, err := Compare(before, after, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByLabels || len(c.Warnings) != 0 {
		t.Errorf("matched by %s, warnings %v", c.MatchedBy, c.Warnings)
	}
	marked := map[string]Change{}
	for _, change := range c.ChangesToReview {
		marked[change.Label+" "+change.Measurement] = change
	}
	for _, want := range []string{
		"L3/L4 anteriorMm", "L3/L4 middleMm", "L3/L4 posteriorMm", "L4/L5 discGasMl", "L2 trabecularHu", "L1 anteriorMm", "L1 middleMm",
		"T12/L1 anteriorMm", "T12/L1 middleMm", // it fills the space
	} {
		if _, ok := marked[want]; !ok {
			t.Errorf("%s is not marked", want)
		}
		delete(marked, want)
	}
	for extra, change := range marked {
		t.Errorf("%s is marked: %+v", extra, change)
	}
	for _, l := range c.Levels {
		if l.Label == "L3/L4" && l.Kind == KindDisc {
			near(t, "change", l.Changes[0].Change, -4, 1)
			near(t, "percent", *l.Changes[0].ChangePercent, -44, 10)
			if l.LevelBefore != 5 || l.LevelAfter != 4 {
				t.Errorf("level %d and %d", l.LevelBefore, l.LevelAfter)
			}
		}
	}
	if last := c.Levels[len(c.Levels)-1]; last.Kind != KindCurve || last.Label != "T12 to L5" {
		t.Errorf("curve %+v", last)
	}
}

// Without anchors the sizes of the vertebrae tell which are the same.
func TestCompareByShape(t *testing.T) {
	wholeScan(t)
	column := func(from, to int) *phantom {
		p := lumbar()
		p.blocks, p.lungs = p.blocks[:8], false
		for i := range p.blocks {
			p.blocks[i].height = []float64{21, 24, 22, 27, 25, 31, 28, 33}[i]
			p.blocks[i].disc = []float64{6, 7, 6, 8, 9, 11, 12, 9}[i]
			p.blocks[i].ribs = false
		}
		p.blocks = p.blocks[from:to]
		return p
	}
	before, after := analysed(t, column(0, 8), supine, millimetre), analysed(t, column(1, 8), prone, millimetre)
	c, err := Compare(before, after, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByShape || c.Levels[0].LevelAfter != c.Levels[0].LevelBefore-1 || len(c.ChangesToReview) != 0 {
		t.Errorf("matched by %s: %+v, marked %+v", c.MatchedBy, c.Levels[0], c.ChangesToReview)
	}
}

func TestCompareRefused(t *testing.T) {
	wholeScan(t)
	s := normal(t)
	if _, err := Compare(s, s, CompareOptions{RimChangeMm: -1}); !errors.Is(err, ErrOptions) {
		t.Errorf("got %v", err)
	}
	unnamed := *s
	unnamed.LabelsCertain = false
	// All vertebrae of the phantom are alike, so no shift is better than others.
	if _, err := Compare(&unnamed, s, CompareOptions{}); !errors.Is(err, ErrNoMatch) {
		t.Errorf("columns of equal vertebrae: got %v", err)
	}
	upper, lower := *s, *s
	upper.Vertebrae, lower.Vertebrae = s.Vertebrae[:3], s.Vertebrae[3:]
	if _, err := Compare(&upper, &lower, CompareOptions{}); !errors.Is(err, ErrNoMatch) {
		t.Errorf("no common level: got %v", err)
	}
}

func TestCompareDifferentScans(t *testing.T) {
	wholeScan(t)
	before, after := *normal(t), *normal(t)
	after.SliceMm, after.SoftTissueHu = 3, 90
	after.Vertebrae = append([]Vertebra(nil), after.Vertebrae...)
	after.Vertebrae[2].Metal = true
	after.Vertebrae[3].CanalMm = nil
	c, err := Compare(&before, &after, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Warnings) != 2 || len(c.ChangesToReview) != 0 {
		t.Errorf("warnings %v, marked %v", c.Warnings, c.ChangesToReview)
	}
	for _, l := range c.Levels {
		if l.Kind != KindVertebra {
			continue
		}
		if l.Label == after.Vertebrae[2].Label {
			t.Errorf("%s with metal is compared", l.Label)
		}
		for _, change := range l.Changes {
			if l.Label == after.Vertebrae[3].Label && change.Measurement == MeasureCanal {
				t.Error("a missing value is compared")
			}
		}
	}
}
