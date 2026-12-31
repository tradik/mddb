package wall

import (
	"errors"
	"math"
	"testing"

	"mddb/internal/stats"
)

func changeNamed(t *testing.T, p PlaceChange, name string) Change {
	t.Helper()
	for _, c := range p.Changes {
		if c.Measurement == name {
			return c
		}
	}
	t.Fatalf("no change of %s in %+v", name, p.Changes)
	return Change{}
}

func TestCompareSecondDate(t *testing.T) {
	small := hole{z: 150, width: 16, length: 16, sacWidth: 30, sacLength: 30, height: 14}
	large := small
	large.width, large.length, large.sacWidth, large.sacLength, large.height = 32, 32, 56, 56, 18
	before, after := analysed(t, with(small)), analysed(t, with(large))
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if c.AlignedBy != AlignedByVertebrae || c.ShiftMm != 0 || len(c.Places) != 2 || c.Places[1].Kind != KindSeparation || c.Places[1].Status != StatusOnlyAfter {
		t.Fatalf("got %+v", c)
	}
	p := c.Places[0]
	if p.Status != StatusBoth || *p.Before != 0 || *p.After != 0 || p.Location != LocationMidline {
		t.Errorf("got %+v", p)
	}
	for name, truth := range map[string]float64{MeasureOpeningWidth: 16, MeasureVolume: large.ml() - small.ml(), MeasureSacWidth: 26} {
		got := changeNamed(t, p, name)
		if math.Abs(got.Change-truth) > got.Uncertainty.PlusMinus || got.BeyondMeasurementError == nil || !*got.BeyondMeasurementError || *got.ChangePercent <= 0 {
			t.Errorf("%s changed by %+v, drawn %.1f", name, got, truth)
		}
	}
	// The same scan twice shows no change.
	same, err := Compare(before, before)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range append(same.Places[0].Changes, *same.Midline) {
		if change.Change != 0 || *change.BeyondMeasurementError {
			t.Errorf("got %+v", change)
		}
	}
}

// suggestion is a result with one place at a height and a clock position.
func suggestion(kind, side string, clock, z float64) PlaceToReview {
	return PlaceToReview{Kind: kind, Side: side, Clock: clock, Centre: Place{Mm: Vec{0, 0, z}}, Measurements: map[string]Value{
		MeasureVolume: {Value: 0, Unit: "ml", Uncertainty: stats.Combine(2, stats.Term{Source: stats.SourceMethod, PlusMinus: 1})},
	}}
}

func TestCompareMatchesByPlace(t *testing.T) {
	before := &Wall{SliceMm: 1, Umbilicus: &Umbilicus{Centre: Place{Mm: Vec{0, 0, 100}}, Certain: true}, PlacesToReview: []PlaceToReview{
		suggestion(KindWallOpening, "", 11.8, 150), suggestion(KindWallOpening, SideLeft, 2, 150), suggestion(KindGroin, SideLeft, 0, 20),
	}}
	after := &Wall{SliceMm: 5, Umbilicus: &Umbilicus{Centre: Place{Mm: Vec{0, 0, 130}}, Certain: true}, PlacesToReview: []PlaceToReview{
		suggestion(KindGroin, SideRight, 0, 50), suggestion(KindWallOpening, "", 0.5, 200), suggestion(KindWallOpening, "", 0.2, 182),
	}}
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if c.AlignedBy != AlignedByUmbilicus || c.ShiftMm != 30 || len(c.Warnings) != 2 || c.Midline != nil {
		t.Errorf("got %+v", c)
	}
	var got []string
	for _, p := range c.Places {
		got = append(got, p.Status)
	}
	want := []string{StatusBoth, StatusOnlyBefore, StatusOnlyBefore, StatusOnlyAfter, StatusOnlyAfter}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("place %d is %s, want %s", i, got[i], want[i])
		}
	}
	first := c.Places[0]
	if *first.After != 2 || first.Changes[0].ChangePercent != nil {
		t.Errorf("got %+v", first)
	}
	if c.Places[3].After == nil || *c.Places[3].After != 0 || c.Places[3].Before != nil {
		t.Errorf("got %+v", c.Places[3])
	}
}

func TestCompareWithoutLandmark(t *testing.T) {
	if _, err := Compare(&Wall{}, &Wall{}); !errors.Is(err, ErrNoMatch) {
		t.Errorf("got %v", err)
	}
}
