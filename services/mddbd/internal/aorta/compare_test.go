package aorta

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// line is a drawn result: stations every 5 mm with the given diameters.
func line(diameters ...float64) *Aorta {
	a := &Aorta{SliceMm: 1}
	a.Calcium.ThresholdHu = 130
	for i, d := range diameters {
		a.Stations = append(a.Stations, Station{
			Index: i, DistanceMm: float64(i) * stationMm, Zone: ZoneAbdominal, Diameters: Diameters{MaxMm: d + 1, EquivalentMm: d, BoundaryClear: true},
		})
	}
	return a
}

// tapering has a wide part in its middle.
func tapering(n int, wide float64) *Aorta {
	d := make([]float64, n)
	for i := range d {
		x := float64(i-n/2) / 4
		d[i] = 26 - 6*float64(i)/float64(n) + wide*math.Exp(-x*x)
	}
	return line(d...)
}

func find(changes []Change, name string) *Change {
	for i := range changes {
		if changes[i].Measurement == name {
			return &changes[i]
		}
	}
	return nil
}

func TestCompareScans(t *testing.T) {
	p := enhanced()
	p.bulge, p.bulgeAt, p.bulgeMm = 5, 110, 20
	before := analysed(t, p.usual(), Options{})
	p.bulge, p.height = 7.5, 155 // the later scan ends lower
	after := analysed(t, p.scan(prone, usualSpacing), Options{})
	c, err := Compare(before, after, CompareOptions{IntervalDays: 730.5})
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByBifurcation {
		t.Errorf("matched by %s", c.MatchedBy)
	}
	near(t, "shift", c.ShiftMm, -10, 4)
	widest := find(c.Maximum, MeasureDiameter)
	near(t, "growth", widest.Change, 5, 1)
	near(t, "growth per year", widest.PerYear.Value, 2.5, 0.5)
	if !widest.Marked || widest.Segment != -1 || len(c.ChangesToReview) < 3 {
		t.Errorf("marked are %+v", c.ChangesToReview)
	}
	for i, s := range c.Segments {
		if z := s.CentreBefore.Mm[2]; math.Abs(z-110) > 40 && find(s.Changes, MeasureDiameter).Marked {
			t.Errorf("segment %d at %.0f mm is marked", i, z)
		}
		near(t, "height of the same place", s.CentreAfter.Mm[2], s.CentreBefore.Mm[2], 5)
	}
	if c.Calcium == nil {
		t.Error("the calcium is not compared")
	}
}

func TestCompareWithItself(t *testing.T) {
	a := must(t, nativeResult)
	c, err := Compare(a, a, CompareOptions{IntervalDays: 30})
	if err != nil || len(c.ChangesToReview) != 0 || c.ShiftMm != 0 {
		t.Errorf("a result differs from itself: %+v, %v", c, err)
	}
	if !strings.Contains(strings.Join(c.Warnings, " "), "half a year") {
		t.Errorf("warnings are %q", c.Warnings)
	}
}

func TestCompareByShape(t *testing.T) {
	before, after := tapering(40, 6), tapering(40, 10)
	after.Stations = after.Stations[6:] // starts 30 mm lower
	for i := range after.Stations {
		after.Stations[i].DistanceMm -= 30
		after.Stations[i].Index = i
	}
	after.SliceMm, after.Contrast = 3, true
	c, err := Compare(before, after, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByShape || c.Calcium != nil || len(c.Warnings) != 4 {
		t.Errorf("matched by %s, calcium %v, warnings %q", c.MatchedBy, c.Calcium, c.Warnings)
	}
	near(t, "shift", c.ShiftMm, -30, 5)
	near(t, "growth", find(c.Maximum, MeasureEquivalent).Change, 4, 0.5)
	if c.Maximum[0].PerYear != nil {
		t.Error("a change per year without the interval")
	}
}

func TestCompareByVertebrae(t *testing.T) {
	before, after := tapering(40, 0), tapering(40, 0)
	for i := range before.Stations {
		before.Stations[i].Level = []string{"T12", "L1", "L2", "L3", "L4"}[i/8]
		after.Stations[i].Level = []string{"T12", "L1", "L2", "L3", "L4"}[min(4, (i+2)/8)]
	}
	before.ZonesCertain, after.ZonesCertain = true, true
	before.Contrast, after.Contrast, after.Calcium.ThresholdHu = true, true, 200
	c, err := Compare(before, after, CompareOptions{IntervalDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByVertebrae || len(c.Warnings) != 1 {
		t.Errorf("matched by %s, warnings %q", c.MatchedBy, c.Warnings)
	}
	near(t, "shift", c.ShiftMm, -10, 0)
	near(t, "calcium", c.Calcium.Change, 0, 0)
	if c.Calcium.ChangePercent != nil {
		t.Error("a percentage of nothing")
	}
}

func TestCompareUnclearParts(t *testing.T) {
	before, after := tapering(16, 0), tapering(16, 0)
	for i := range before.Stations {
		before.Stations[i].BoundaryClear = false
	}
	c, err := Compare(before, after, CompareOptions{})
	if err != nil || len(c.Maximum) != 0 {
		t.Fatalf("%+v, %v", c, err)
	}
	for _, s := range c.Segments {
		if len(s.Changes) != 1 {
			t.Errorf("a part without a clear boundary has %+v", s.Changes)
		}
	}
}

func TestCompareRefused(t *testing.T) {
	a := tapering(40, 0)
	if _, err := Compare(a, tapering(5, 0), CompareOptions{}); !errors.Is(err, ErrNoMatch) {
		t.Errorf("got %v", err)
	}
	for _, o := range []CompareOptions{{DiameterChangeMm: -1}, {CalciumChangeMm3: math.Inf(1)}, {IntervalDays: -1}} {
		if _, err := Compare(a, a, o); !errors.Is(err, ErrOptions) {
			t.Errorf("%+v gives %v", o, err)
		}
	}
}
