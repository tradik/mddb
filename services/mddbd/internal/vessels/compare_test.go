package vessels

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestCompareSame(t *testing.T) {
	d := arterialResult()
	c, err := Compare(d.Vessels, d.Vessels, CompareOptions{IntervalDays: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.ChangesToReview) != 0 || len(c.OnlyBefore)+len(c.OnlyAfter) != 0 || len(c.Vessels) < 8 || len(c.Warnings) != 1 {
		t.Errorf("%d changes, %v, %v, %v", len(c.ChangesToReview), c.OnlyBefore, c.OnlyAfter, c.Warnings)
	}
	for _, v := range c.Vessels {
		for _, p := range v.Positions {
			if p.Diameter.Values.Change != 0 || p.Diameter.PerYear == nil || p.CentreBefore != p.CentreAfter {
				t.Errorf("%s at %v: %+v", v.Name, p.DistanceMm, p.Diameter)
			}
		}
	}
}

func TestCompareAltered(t *testing.T) {
	c, err := Compare(arterialResult().Vessels, alteredResult().Vessels, CompareOptions{IntervalDays: 730})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range c.ChangesToReview {
		if x.Vessel == NameRenalArtery+right && x.Measurement == MeasureNarrowing {
			found = true
			if x.Values.Change < 40 || x.PerYear == nil || math.Abs(x.PerYear.PerYear-x.Values.Change/2) > 1 {
				t.Errorf("narrowing %+v", x)
			}
		}
	}
	if !found {
		t.Errorf("the new narrowing is not marked: %+v", c.ChangesToReview)
	}
	if len(c.OnlyAfter) != 1 || c.OnlyAfter[0] != NameAccessoryRenal+right || len(c.OnlyBefore) == 0 {
		t.Errorf("only before %v, only after %v", c.OnlyBefore, c.OnlyAfter)
	}
}

func TestCompareWithoutContrast(t *testing.T) {
	d := nativeResult()
	c, err := Compare(d.Vessels, d.Vessels, CompareOptions{})
	if err != nil || len(c.Vessels) != 0 || c.Calcium.PerYear != nil || c.Phase != StateNone || len(c.Warnings) != 2 {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestCompareErrors(t *testing.T) {
	d, empty := arterialResult().Vessels, &Vessels{Contrast: Contrast{State: StateArterial}}
	for _, x := range []struct {
		after *Vessels
		opts  CompareOptions
		want  error
	}{
		{d, CompareOptions{CalibreChangeMm: -1}, ErrOptions}, {d, CompareOptions{IntervalDays: math.NaN()}, ErrOptions},
		{venousResult().Vessels, CompareOptions{}, ErrPhase}, {empty, CompareOptions{}, ErrNoMatch},
	} {
		if _, err := Compare(d, x.after, x.opts); !errors.Is(err, x.want) {
			t.Errorf("%v instead of %v", err, x.want)
		}
	}
}

// tube is a result with one vessel, narrowed at a distance by some percent.
func tube(state string, hu, smallest, at, percent float64) *Vessels {
	v := &Vessels{Contrast: Contrast{State: state, AortaHu: value(hu, 5)}, SmallestCalibreMm: smallest, Calcium: Calcium{VolumeMm3: value(0, 1)}}
	s := System{System: Arterial, Segments: []Segment{{ID: 0}, {ID: 1}, {ID: 2}}}
	for i := range 9 {
		for id := 1; id < 3; id++ {
			x := Station{DistanceMm: 2.5 * float64(i), EquivalentMm: value(6, 0.5)}
			if i > 3 {
				x.Disturbed = DisturbedBranch
			}
			s.Segments[id].Stations = append(s.Segments[id].Stations, x)
		}
	}
	s.Vessels = []Vessel{{Name: NameUnnamed}, {
		Name: NameSuperiorArtery, Segments: []int{1, 2}, CalciumMm3: value(0, 1),
		Narrowest: &Narrowing{Segment: 2, DistanceMm: at, DiameterPercent: value(percent, 3)},
	}}
	v.Systems = []System{s}
	return v
}

func TestCompareAnotherPlace(t *testing.T) {
	c, err := Compare(tube(StateMixed, 300, 2, 2, 30), tube(StateMixed, 180, 4, 15, 70), CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.ChangesToReview) != 0 {
		t.Errorf("two different places were compared: %+v", c.ChangesToReview)
	}
	if n := len(c.Vessels[0].Positions); n != 2 { // at 5 and 25, with the disturbed stretch between
		t.Errorf("%d positions", n)
	}
	all := strings.Join(c.Warnings, " ")
	for _, part := range []string{"mixed phase", "another density", "differ in size", "not known"} {
		if !strings.Contains(all, part) {
			t.Errorf("no warning says %q", part)
		}
	}
	if c, _ = Compare(tube(StateMixed, 300, 2, 2, 30), tube(StateMixed, 300, 2, 4, 70), CompareOptions{}); len(c.ChangesToReview) != 1 {
		t.Errorf("a change at the same place: %+v", c.ChangesToReview)
	}
}
