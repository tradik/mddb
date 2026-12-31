package stonefacts

import (
	"errors"
	"testing"
	"time"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/review"
)

func day(n int) time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n) }

// stoneAt measures a stone of a radius at a height in the kidney.
func stoneAt(t *testing.T, radius, z float64) *Facts {
	t.Helper()
	b := adult(ball{Centre: Vec{80, 25, z}, Radius: round(radius)})
	b.Noise = 10
	how := scanner(bodyphantom.Supine, spacing, b)
	how.From, how.To, how.Parts = Vec{45, -10, -42}, Vec{120, 60, 42}, 2
	return analysed(t, inputOf(b, how), Options{Models: []string{}})
}

func changesOf(i Interval) map[string]Difference {
	out := map[string]Difference{}
	for _, c := range i.Changes {
		out[c.Measure] = c
	}
	return out
}

// Growth beyond the error is marked, a change inside it is not.
func TestFollow(t *testing.T) {
	first, same, larger := stoneAt(t, 4, -5), stoneAt(t, 4.2, -4), stoneAt(t, 8, 10)
	h, err := Follow([]Dated{
		{Date: day(0), State: review.StateAbsent},
		{Date: day(100), State: review.StatePresent, Facts: first},
		{Date: day(110), State: review.StatePresent, Facts: same},
		{Date: day(200), State: review.StateAmbiguous},
		{Date: day(300), State: review.StateNotAssessed},
		{Date: day(475), State: review.StatePresent, Facts: larger},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Dates) != 6 || len(h.Intervals) != 2 || h.Overall == nil || h.Overall.Days != 375 || h.Factor != 1 {
		t.Fatalf("%+v", h)
	}
	if len(h.Absent) != 1 || len(h.Ambiguous) != 1 || len(h.NotAssessed) != 1 || h.Dates[0].VolumeMm3 != nil || h.Dates[1].Third != ThirdMiddle {
		t.Errorf("%+v", h)
	}
	for name, c := range changesOf(h.Intervals[0]) {
		if c.BeyondMeasurementError || c.PerYear != nil {
			t.Errorf("%s: a change inside the error is marked: %+v", name, c)
		}
	}
	grown := changesOf(h.Intervals[1])
	for _, name := range []string{"largestDiameterMm", "volumeMm3", MeasureShift} {
		c := grown[name]
		if !c.BeyondMeasurementError || c.PerYear == nil || c.PerYear.Low > c.PerYear.PerYear || c.PerYear.High < c.PerYear.PerYear {
			t.Errorf("%s: growth is not marked: %+v", name, c)
		}
	}
	diameter := grown["largestDiameterMm"]
	if diameter.Uncertainty.Low > 7.6 || diameter.Uncertainty.High < 7.6 {
		t.Errorf("the change of the diameter by 7.6 mm is not in %+v", diameter.Uncertainty)
	}
	strict, err := Follow([]Dated{{Date: day(0), Facts: first}, {Date: day(400), Facts: larger}}, 10)
	if err != nil || changesOf(strict.Intervals[0])["largestDiameterMm"].BeyondMeasurementError || strict.Overall != nil {
		t.Errorf("a larger factor: %v", err)
	}
}

// The shift comes from the frame that all dates share when there is one.
func TestShift(t *testing.T) {
	a, b := stoneAt(t, 4, 0), stoneAt(t, 4, 0)
	contrast := *b
	contrast.Density.ContrastLimits = true
	shift := func(x, y Dated) (Difference, bool) {
		x.Date, y.Date = day(0), day(400)
		h, err := Follow([]Dated{x, y}, 1)
		if err != nil {
			t.Fatal(err)
		}
		all := changesOf(h.Intervals[0])
		if all["meanHu"].NotJudged == "" && y.Facts == &contrast {
			t.Error("density is judged after contrast agent")
		}
		d, ok := all[MeasureShift]
		return d, ok
	}
	if d, ok := shift(Dated{Facts: a, PlaceMm: &Vec{0, 0, 0}, PlaceErrorMm: 1}, Dated{Facts: &contrast, PlaceMm: &Vec{0, 3, 4}}); !ok || d.Change.Change != 5 || !d.BeyondMeasurementError {
		t.Errorf("%+v", d)
	}
	if d, ok := shift(Dated{Facts: a}, Dated{Facts: b}); !ok || d.BeyondMeasurementError {
		t.Errorf("%+v", d)
	}
	lost := *b
	lost.Position = Position{}
	if _, ok := shift(Dated{Facts: a}, Dated{Facts: &lost}); ok {
		t.Error("a shift without a place")
	}
}

func TestFollowErrors(t *testing.T) {
	if _, err := Follow([]Dated{{Date: day(1)}, {Date: day(1)}}, 0); !errors.Is(err, ErrDates) {
		t.Error(err)
	}
	if _, err := Follow(nil, -1); !errors.Is(err, trunk.ErrOptions) {
		t.Error(err)
	}
	if h, err := Follow(nil, 0); err != nil || len(h.Dates) != 0 {
		t.Error(err)
	}
}
