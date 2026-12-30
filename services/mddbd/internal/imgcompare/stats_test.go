package imgcompare

import (
	"math"
	"slices"
	"testing"
)

func TestPercentile(t *testing.T) {
	values := []float64{4, 1, 3, 2}
	tests := []struct {
		name   string
		values []float64
		p      float64
		want   float64
		ok     bool
	}{
		{"interpolates", values, 25, 1.75, true},
		{"lowest", values, 0, 1, true},
		{"highest", values, 100, 4, true},
		{"clamps below", values, -5, 1, true},
		{"clamps above", values, 500, 4, true},
		{"one value", []float64{7}, 90, 7, true},
		{"skips unusable", []float64{math.NaN(), 5, math.Inf(1), 1e200}, 50, 5, true},
		{"tiny becomes zero", []float64{1e-200}, 50, 0, true},
		{"no values", nil, 50, 0, false},
		{"only unusable", []float64{math.NaN()}, 50, 0, false},
		{"p is NaN", values, math.NaN(), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Percentile(tt.values, tt.p)
			if got != tt.want || ok != tt.ok {
				t.Errorf("got %v, %v; want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
	if !slices.Equal(values, []float64{4, 1, 3, 2}) {
		t.Errorf("input was reordered: %v", values)
	}
}

func TestMedianAndMAD(t *testing.T) {
	tests := []struct {
		name        string
		values      []float64
		median, mad float64
		ok          bool
	}{
		{"odd", []float64{1, 1, 2, 2, 4, 6, 9}, 2, 1, true},
		{"even", []float64{1, 2, 3, 10}, 2.5, 1, true},
		{"identical", []float64{5, 5, 5}, 5, 0, true},
		{"negative", []float64{-3, -1, -2}, -2, 1, true},
		{"empty", nil, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			median, ok := Median(tt.values)
			mad, madOK := MAD(tt.values)
			if median != tt.median || mad != tt.mad || ok != tt.ok || madOK != tt.ok {
				t.Errorf("got median %v (%v), MAD %v (%v)", median, ok, mad, madOK)
			}
		})
	}
}

func TestModifiedZ(t *testing.T) {
	if z, ok := ModifiedZ(12, 10, 0.5); !ok || !near(z, 2.698) {
		t.Errorf("got %v, %v", z, ok)
	}
	for _, in := range [][3]float64{
		{math.NaN(), 1, 1}, {1, math.Inf(-1), 1}, {1, 1, math.NaN()}, {1, 1, 0}, {1, 1, -1},
	} {
		if z, ok := ModifiedZ(in[0], in[1], in[2]); ok || z != 0 {
			t.Errorf("ModifiedZ(%v) = %v, %v; want 0, false", in, z, ok)
		}
	}
}

func TestNumberText(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 1234567: "1235000", -0.123456: "-0.1235", 1e-9: "1e-09", 2.5e20: "2.5e+20", 20: "20",
	} {
		if got := number(v); got != want {
			t.Errorf("number(%v) = %q, want %q", v, got, want)
		}
	}
}
