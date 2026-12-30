package imgcompare

import (
	"math"
	"slices"
	"testing"
)

func TestDefaultIntervals(t *testing.T) {
	var names []string
	for _, interval := range DefaultIntervals() {
		names = append(names, interval.Name())
	}
	want := []string{"-1024..-900", "-900..-500", "-500..-150", "-150..-20", "-20..100", "100..300", "300..3071"}
	if !slices.Equal(names, want) {
		t.Errorf("got %v", names)
	}
}

func measureIDs(p Point) []string {
	ids := []string{}
	for _, m := range p.Measures {
		ids = append(ids, m.Measure)
	}
	return ids
}

func TestMeasureSelection(t *testing.T) {
	points := timeline(0.2, 0.2)
	points[0].Measurements.Scalars = map[string]float64{"sd": 2, "mean": 1}
	twice := []Interval{testInterval, {math.Inf(-1), 5}, testInterval}
	points[0].Measurements.Intervals = append(points[0].Measurements.Intervals, IntervalMeasurement{Interval: twice[1], Voxels: 5})
	const volume = "volumeMm3:-20..100"
	tests := []struct {
		name    string
		opts    Options
		want    []string
		missing int
	}{
		{"defaults", Options{}, []string{testFraction, "scalar:mean", "scalar:sd"}, 6},
		{"volume", Options{Values: ValuesVolume, Intervals: twice[:1], Scalars: []string{}}, []string{volume}, 0},
		{"both", Options{Values: ValuesBoth, Intervals: twice[:1], Scalars: []string{"sd"}}, []string{testFraction, volume, "scalar:sd"}, 0},
		{"repeated, unbounded and unknown", Options{Values: "other", Intervals: twice, Scalars: []string{"none"}}, []string{testFraction}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := compare(t, points, tt.opts)
			if got := measureIDs(r.Points[0]); !slices.Equal(got, tt.want) {
				t.Errorf("measures %v, want %v", got, tt.want)
			}
			if len(r.Summary.NotMeasured) != tt.missing {
				t.Errorf("not measured %v", r.Summary.NotMeasured)
			}
		})
	}
}

func TestUnusableNumbersCountAsMissing(t *testing.T) {
	const volume = "volumeMm3:-20..100"
	tests := []struct {
		name   string
		id     string
		change func(*Measurements)
	}{
		{"volume NaN", volume, func(m *Measurements) { m.Intervals[0].VolumeMm3 = math.NaN() }},
		{"volume infinite", volume, func(m *Measurements) { m.Intervals[0].VolumeMm3 = math.Inf(1) }},
		{"volume negative", volume, func(m *Measurements) { m.Intervals[0].VolumeMm3 = -1 }},
		{"count negative", testFraction, func(m *Measurements) { m.Intervals[0].Voxels = -1 }},
		{"reference zero", testFraction, func(m *Measurements) { m.ReferenceVoxels = 0 }},
		{"scalar NaN", "scalar:mean", func(m *Measurements) { m.Scalars["mean"] = math.NaN() }},
		{"scalar absent", "scalar:mean", func(m *Measurements) { m.Scalars = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			points := timeline(0.2, 0.2, 0.2)
			for i := range points {
				points[i].Measurements.Scalars = map[string]float64{"mean": 10}
			}
			tt.change(&points[1].Measurements)
			r := compare(t, points, Options{Values: ValuesBoth})
			if got := resultOf(t, r, 1, tt.id); got.Value != nil || got.Basis != BasisNone {
				t.Errorf("got %+v", got)
			}
			if got := resultOf(t, r, 2, tt.id); got.Previous == nil || got.Previous.StudyDate != dateOf(0) {
				t.Errorf("next point %+v", got)
			}
		})
	}
}

// Extreme magnitudes must never reach the output as Inf or NaN.
func TestExtremeValuesMarshal(t *testing.T) {
	extremes := []float64{1e150, -1e150, 1e-150, 5e-324, 0, math.MaxFloat64, math.Inf(-1)}
	for n := 2; n <= len(extremes); n++ {
		points := timeline(make([]float64, n)...)
		for i := range points {
			points[i].Measurements.Scalars = map[string]float64{"mean": extremes[i]}
			points[i].Measurements.Intervals[0].Voxels = math.MaxInt64
			points[i].SliceThickness = math.Abs(extremes[i])
		}
		compare(t, points, Options{Values: ValuesBoth, Floors: Floors{Scalar: 1e-150}})
	}
}
