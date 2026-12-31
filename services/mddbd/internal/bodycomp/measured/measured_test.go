package measured

import (
	"math"
	"testing"
)

func TestValue(t *testing.T) {
	v := New(10.04, 1, Even("a", -3), Source{Basis: "b", Minus: 4, Plus: 0})
	if v.Value != 10 || v.Uncertainty.Low != 5 || v.Uncertainty.High != 13 || len(v.Uncertainty.Sources) != 2 {
		t.Errorf("%+v", v)
	}
	if v.NotBelow(7).Uncertainty.Low != 7 || v.NotBelow(1).Uncertainty.Low != 5 {
		t.Error("the limit is not kept")
	}
	if Rounded(-0.01, 1) != 0 || math.Signbit(Rounded(-0.01, 1)) {
		t.Error("negative zero")
	}
}

func TestBetween(t *testing.T) {
	a, b := New(10, 1, Even("edge", 3)), New(16, 1, Even("edge", 4))
	c := Between(a, b, 1, DefaultFactor)
	if c.Change != 6 || c.Uncertainty.Low != 1 || c.Uncertainty.High != 11 || !c.BeyondMeasurementError || *c.Percent != 60 {
		t.Errorf("%+v", c)
	}
	if Between(a, b, 1, 1.3).BeyondMeasurementError {
		t.Error("a change below the factor is marked")
	}
	if c := Between(b, a, 1, 1); !c.BeyondMeasurementError || c.Change != -6 {
		t.Errorf("%+v", c)
	}
	if c := Between(a, New(13, 1, Even("edge", 4)), 1, 1); c.BeyondMeasurementError {
		t.Error("a change inside the error is marked")
	}
	if c := Between(a, a, 1, 1); c.BeyondMeasurementError {
		t.Error("no change is marked")
	}
	if c := Between(New(0, 0), New(5, 0), 0, 1); c.Percent != nil || !c.BeyondMeasurementError {
		t.Errorf("%+v", c)
	}
	b.LowerBound = true
	if c := Between(a, b, 1, 1); c.BeyondMeasurementError || c.NotJudged == "" {
		t.Error("a lower bound is judged")
	}
}

// An error to one side counts in the direction it can move the change.
func TestSidesAndCommonSources(t *testing.T) {
	level := func(minus, plus float64) Source {
		return Source{Basis: "level", Minus: minus, Plus: plus, Common: true}
	}
	before := New(100, 0, Source{Basis: "partial", Plus: 50})
	if c := Between(before, New(130, 0), 0, 1); c.BeyondMeasurementError || c.Uncertainty.Low != -20 || c.Uncertainty.High != 30 {
		t.Errorf("%+v", c)
	}
	c := Between(New(10, 0, level(3, 0)), New(20, 0, level(5, 1)), 0, 1, Even("more", 0))
	if len(c.Uncertainty.Sources) != 2 || c.Uncertainty.Low != 5 || c.Uncertainty.High != 13 {
		t.Errorf("%+v", c.Uncertainty)
	}
}

func TestPerYear(t *testing.T) {
	r := Between(New(10, 1, Even("x", 1)), New(12, 1), 1, 1).PerYear(2*365.25, 2)
	if r != (Rate{1, 0.5, 1.5}) {
		t.Errorf("%+v", r)
	}
}
