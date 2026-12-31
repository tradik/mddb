package stats

import (
	"math"
	"math/rand/v2"
	"testing"
)

func near(t *testing.T, what string, got, want, within float64) {
	t.Helper()
	if math.Abs(got-want) > within {
		t.Errorf("%s = %g, want %g", what, got, want)
	}
}

func histogramOf(values ...int16) *Histogram {
	h := &Histogram{}
	for _, v := range values {
		h.Add(v)
	}
	return h
}

func TestDensity(t *testing.T) {
	h := histogramOf(10, 20, 30, 40, 100)
	d := h.Density()
	near(t, "mean", d.Mean, 40, 0)
	near(t, "SD", d.SD, 31.6, 0)
	near(t, "median", d.Median, 30, 0)
	near(t, "robust SD", d.RobustSD, 14.8, 0)
	near(t, "IQR", d.IQR, 20, 0)
	near(t, "skewness", d.Skewness, 1.14, 0.01)
	near(t, "CV", *d.CV, 0.791, 0)
	if d.Min != 10 || d.Max != 100 || h.Count() != 5 || d.MeanCI95 != nil || d.MeanUncertainty() != nil {
		t.Errorf("%+v", d)
	}
	for _, h := range []*Histogram{histogramOf(), histogramOf(-50, -50)} {
		if d := h.Density(); d.CV != nil || d.Skewness != 0 || d.SD != 0 {
			t.Errorf("%+v", d)
		}
	}
}

// The interval of a mean holds the truth about as often as it says.
func TestMeanErrorCoversTheMean(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- numbers of a test
	for _, blocks := range []int{3, 8, 30} {
		held := 0
		for range 2000 {
			values := make([]float64, blocks)
			for i := range values {
				values[i] = 50 + 10*random.NormFloat64()
			}
			half, _ := MeanError(values)
			if math.Abs(Mean(values)-50) <= half {
				held++
			}
		}
		near(t, "coverage", float64(held)/2000, 0.95, 0.02)
	}
	if _, ok := MeanError([]float64{50}); ok {
		t.Error("an interval from one block")
	}
	d := Density{Mean: 50}
	half, _ := MeanError([]float64{48, 50, 52})
	d.SetMeanError(half, 3)
	near(t, "half", d.MeanUncertainty(Term{SourceThreshold, 0}).PlusMinus, 5, 0.1)
}

func TestUncertainty(t *testing.T) {
	u := Combine(1, Term{SourceVoxel, 3}, Term{SourceNoise, -4}, Term{SourceMethod, 0})
	if u.PlusMinus != 5 || len(u.Basis) != 2 {
		t.Errorf("%+v", u)
	}
	if d := u.Times(2, 1); d.PlusMinus != 10 {
		t.Errorf("%+v", d)
	}
	if (*Uncertainty)(nil).Times(2, 1) != nil || Difference(1, u, nil) != nil || Ratio(1, 1, 2, nil, u) != nil || Beyond(5, nil) != nil {
		t.Error("something from nothing")
	}
	if Of(SourceFirst, nil).PlusMinus != 0 {
		t.Error("a term from nothing")
	}
	d := Difference(1, u, Combine(1, Term{SourceVoxel, 12}))
	near(t, "difference", d.PlusMinus, 13, 0)
	if *Beyond(-13, d) || !*Beyond(-13.1, d) {
		t.Error("beyond")
	}
	// 100 ± 5 over 50 ± 5: 5 % and 10 % give 11.2 % of 2.
	near(t, "ratio", Ratio(2, 100, 50, u, u).PlusMinus, 0.23, 1e-9)
}

func TestDeviate(t *testing.T) {
	whole := &Density{Mean: 32, SD: 8, Median: 30, RobustSD: 5}
	d := Deviate(50, whole, new(35.0), new(3.0))
	near(t, "robust", *d.ZRobust, 4, 0)
	near(t, "classic", *d.ZClassic, 2.3, 0)
	near(t, "contrast to noise", *d.CNR, 5, 0)
	if d := Deviate(50, &Density{}, new(35.0), nil); d.ZRobust != nil || d.CNR != nil || *d.SurroundMeanHu != 35 {
		t.Errorf("%+v", d)
	}
}

func TestTrend(t *testing.T) {
	if TrendOf([]float64{0, 1}, []float64{1, 2}) != nil || TrendOf([]float64{1, 1, 1}, []float64{1, 2, 3}) != nil {
		t.Error("a trend from too little")
	}
	l := TrendOf([]float64{0, 1, 2, 3}, []float64{10, 12.5, 13.5, 16})
	near(t, "slope", l.SlopePerYear, 1.9, 0)
	near(t, "error", l.StandardError, 0.21, 0)
	near(t, "high", l.CI95.High, 1.9+4.303*0.2121, 0.01)
}

func TestRate(t *testing.T) {
	r := RateOf(0, 100)
	if r.Rate != 0 || r.Upper95 < 0.02 || r.Upper95 > 0.031 {
		t.Errorf("%+v", r)
	}
	if r := RateOf(5, 5); r.Upper95 != 1 {
		t.Errorf("%+v", r)
	}
	near(t, "percentile", PercentileOf(3, []float64{1, 2, 3, 4}), 50, 0)
}

func TestStudent(t *testing.T) {
	near(t, "11", t95(11), 2.201, 0.01)
	near(t, "30", t95(30), 2.042, 0.01)
}
