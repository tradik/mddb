package imgcompare

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestCompareByNumberOfPoints(t *testing.T) {
	stable := []float64{0.2, 0.201, 0.199, 0.2, 0.202, 0.198, 0.2, 0.201, 0.199, 0.2, 0.2, 0.3}
	tests := []struct {
		points     int
		lastBasis  Basis
		firstBasis Basis
		candidates int
	}{
		{1, BasisNone, BasisNone, 0},
		{2, BasisThreshold, BasisNone, 1},
		{3, BasisThreshold, BasisNone, 1},
		{4, BasisThreshold, BasisNone, 1},
		{5, BasisHistory, BasisHistory, 1},
		{12, BasisHistory, BasisHistory, 1},
	}
	for _, tt := range tests {
		// The last point always carries the planted change.
		r := compare(t, timeline(stable[len(stable)-tt.points:]...), Options{})
		last := resultOf(t, r, tt.points-1, testFraction)
		if last.Basis != tt.lastBasis || resultOf(t, r, 0, testFraction).Basis != tt.firstBasis {
			t.Errorf("%d points: basis %s", tt.points, last.Basis)
		}
		if len(r.Summary.Candidates) != tt.candidates || r.Summary.Comparable != tt.points {
			t.Errorf("%d points: summary %+v", tt.points, r.Summary)
		}
		if tt.candidates == 1 && r.Summary.Candidates[0].StudyDate != dateOf(tt.points-1) {
			t.Errorf("%d points: flagged %v", tt.points, candidateDates(r))
		}
	}
}

func TestCompareEmptyInput(t *testing.T) {
	r := compare(t, nil, Options{Baseline: "x"})
	if got := marshal(t, r.Points); got != "[]" {
		t.Errorf("points %s", got)
	}
	if r.Summary.Statement != "There are no points to compare." || r.Summary.Baseline != nil {
		t.Errorf("summary %+v", r.Summary)
	}
}

func TestPlantedChangeFlaggedOnce(t *testing.T) {
	points := timeline(0.2, 0.202, 0.199, 0.29, 0.201, 0.2, 0.198)
	r := compare(t, points, Options{})
	if got := candidateDates(r); !slices.Equal(got, []string{dateOf(3)}) {
		t.Fatalf("flagged %v", got)
	}
	c := r.Summary.Candidates[0]
	if c.Basis != BasisHistory || c.Band.Points != 6 || c.Value != 0.29 || c.Value <= c.Band.High || c.Band.Z <= 3.5 {
		t.Errorf("candidate %+v band %+v", c, c.Band)
	}

	points[3].Kernel = "K70"
	r = compare(t, points, Options{})
	got := resultOf(t, r, 3, testFraction)
	if len(r.Summary.Candidates) != 0 || got.ReviewCandidate || !slices.Equal(got.SuppressedBy, []string{CheckKernel}) {
		t.Errorf("not suppressed: %+v", got)
	}
	if !strings.Contains(got.Statement, "not flagged, because the series differ in: reconstruction kernel.") {
		t.Errorf("statement %q", got.Statement)
	}
	if r.Points[3].Status != StatusFlagSuppressed || r.Summary.FlagSuppressed != 1 || got.Previous == nil {
		t.Errorf("point %+v", r.Points[3])
	}
	// The next point is measured against the last comparable one.
	if next := resultOf(t, r, 4, testFraction); next.Previous.StudyDate != dateOf(2) {
		t.Errorf("previous of the next point: %+v", next.Previous)
	}
}

func TestThresholdBoundary(t *testing.T) {
	tests := []struct {
		last      float64
		threshold float64
		want      bool
	}{
		{0.24, 0, false}, {0.2401, 0, true}, {0.16, 0, false}, {0.1599, 0, true},
		{0.215, 5, true}, {0.29, 50, false}, {0.29, math.NaN(), true}, {0.29, -1, true},
	}
	for _, tt := range tests {
		r := compare(t, timeline(0.2, tt.last), Options{MinChangePercent: tt.threshold})
		got := resultOf(t, r, 1, testFraction)
		if got.ReviewCandidate != tt.want || got.Basis != BasisThreshold || !strings.Contains(got.Statement, "too short") {
			t.Errorf("%v at %v: %+v", tt.last, tt.threshold, got)
		}
	}
}

// Both later series are within the limits of the baseline, but not of each
// other.
func TestThresholdChecksThePreviousPointToo(t *testing.T) {
	points := timeline(0.2, 0.2, 0.3)
	points[1].CoverageMm, points[2].CoverageMm = 275, 325
	r := compare(t, points, Options{})
	got := resultOf(t, r, 2, testFraction)
	if r.Points[2].Status != StatusComparable || !slices.Equal(got.SuppressedBy, []string{CheckCoverage}) || got.ReviewCandidate {
		t.Errorf("got %+v", got)
	}
	// With the statistical band the single previous point does not matter.
	points = append(points, ct("2025-04-01", 0.2), ct("2025-05-01", 0.2))
	if r := compare(t, points, Options{}); !slices.Equal(candidateDates(r), []string{dateOf(2)}) {
		t.Errorf("flagged %v", candidateDates(r))
	}
}

func TestFloors(t *testing.T) {
	scalar := func(values ...float64) []Series {
		points := timeline(make([]float64, len(values))...)
		for i, v := range values {
			points[i].Measurements.Scalars = map[string]float64{"mean": v}
		}
		return points
	}
	tests := []struct {
		name   string
		values []float64
		floors Floors
		want   bool
		mad    float64
	}{
		{"identical history, inside 1 % floor", []float64{100, 100, 100, 100, 105}, Floors{}, false, 1},
		{"identical history, outside 1 % floor", []float64{100, 100, 100, 100, 106}, Floors{}, true, 1},
		{"negative median inside", []float64{-100, -100, -100, -100, -105}, Floors{}, false, 1},
		{"negative median outside", []float64{-100, -100, -100, -100, -94}, Floors{}, true, 1},
		{"zero median inside", []float64{0, 0, 0, 0, 5}, Floors{}, false, 1},
		{"zero median outside", []float64{0, 0, 0, 0, 6}, Floors{}, true, 1},
		{"zero median, own floor", []float64{0, 0, 0, 0, 6}, Floors{Scalar: 2}, false, 2},
		{"spread above floor", []float64{90, 95, 105, 110, 130}, Floors{}, false, 7.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resultOf(t, compare(t, scalar(tt.values...), Options{Floors: tt.floors}), 4, "scalar:mean")
			if got.ReviewCandidate != tt.want || !near(got.Band.MAD, tt.mad) || got.Band.FloorApplied != (tt.mad < 7) {
				t.Errorf("got %+v band %+v", got, got.Band)
			}
		})
	}
}

func TestZeroReferenceHasNoPercent(t *testing.T) {
	r := compare(t, timeline(0, 0.1, 0.1), Options{Values: ValuesBoth})
	got := resultOf(t, r, 1, testFraction)
	if got.Previous.Percent != nil || got.FromBaseline.Percent != nil || got.Previous.Difference != 0.1 || got.Basis != BasisNone {
		t.Errorf("got %+v", got)
	}
	want := "The volume in -20..100 HU was 0 on 2025-01-01, so there is no percent change and the threshold is not applied; the difference is +64000 mm³. The history is too short for a statistical band."
	if got := resultOf(t, r, 1, "volumeMm3:-20..100").Statement; got != want {
		t.Errorf("statement %q", got)
	}
}

func TestGapLeavesPointOut(t *testing.T) {
	points := timeline(0.2, 0.9, 0.2)
	points[1].GeometryIssues = []string{IssueGap}
	r := compare(t, points, Options{})
	if r.Points[1].Status != StatusLeftOut || len(r.Summary.LeftOut) != 1 || r.Summary.LeftOut[0].Reasons[0].Code != CheckSliceGaps {
		t.Errorf("summary %+v", r.Summary)
	}
	got := resultOf(t, r, 1, testFraction)
	if *got.Value != 0.9 || got.Previous != nil || got.FromBaseline != nil || got.Basis != BasisNone {
		t.Errorf("left out point %+v", got)
	}
	if next := resultOf(t, r, 2, testFraction); next.Previous.StudyDate != dateOf(0) {
		t.Errorf("previous %+v", next.Previous)
	}
}

func TestUnusablePoints(t *testing.T) {
	points := timeline(0.2, 0.2, 0.2)
	points[1].StudyDate = "20250201"
	points[2].Key = points[0].Key
	r := compare(t, points, Options{})
	if len(r.Points) != 1 || len(r.Summary.LeftOut) != 2 {
		t.Fatalf("result %+v", r.Summary)
	}
	if a, b := r.Summary.LeftOut[0].Reasons[0].Code, r.Summary.LeftOut[1].Reasons[0].Code; a != ReasonDuplicateKey || b != ReasonInvalidDate {
		t.Errorf("reasons %s, %s", a, b)
	}
	want := "0 candidates for review; 1 of 3 points comparable, 0 shown without flags, 2 left out."
	if r.Summary.Statement != want {
		t.Errorf("statement %q", r.Summary.Statement)
	}
}

func TestBaseline(t *testing.T) {
	points := timeline(0.2, 0.2, 0.3)
	points[0].GeometryIssues = []string{IssueGap}
	twin := ct(dateOf(2), 0.3)
	twin.Key += "/b"
	points = append(points, twin)
	tests := []struct {
		name, wanted string
		want         int
		found        bool
	}{
		{"default skips a gap", "", 1, true},
		{"by key", "series/2025-03-01/b", 3, true},
		{"by date takes the first key", "2025-03-01", 2, true},
		{"unusable baseline is honoured", "2025-01-01", 0, true},
		{"unknown", "nope", 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := compare(t, points, Options{Baseline: tt.wanted})
			if !r.Points[tt.want].Baseline || r.Summary.Baseline.SeriesKey != r.Points[tt.want].SeriesKey {
				t.Errorf("baseline %+v", r.Summary.Baseline)
			}
			if slices.Contains(r.Summary.Caveats, caveatBaseline) == tt.found {
				t.Errorf("caveats %v", r.Summary.Caveats)
			}
		})
	}
	r := compare(t, points, Options{Baseline: "2025-03-01"})
	got := resultOf(t, r, 1, testFraction)
	if got.FromBaseline.Difference != -0.1 || got.Previous != nil {
		t.Errorf("point before the baseline %+v", got)
	}
}

func TestProjectionHasNoNumbers(t *testing.T) {
	points := timeline(0.2, 0.9, 0.2)
	for i := range points {
		points[i].Modality = "DX"
	}
	points[1].Kernel = "K70"
	points[2].BodyPart = "PART-B"
	r := compare(t, points, Options{})
	if r.Summary.ValuesCompared || len(r.Summary.Candidates) != 0 || !slices.Contains(r.Summary.Caveats, caveatProjection) {
		t.Errorf("summary %+v", r.Summary)
	}
	if r.Points[1].Status != StatusTechnicalOnly || len(r.Points[1].Measures) != 0 || checkOf(t, r.Points[1].Comparability, CheckKernel).Value != "K70" {
		t.Errorf("point %+v", r.Points[1])
	}
	if len(r.Summary.LeftOut) != 1 || r.Summary.LeftOut[0].StudyDate != dateOf(2) {
		t.Errorf("left out %+v", r.Summary.LeftOut)
	}
	if r.Summary.Statement != "3 points listed; no numbers are compared." {
		t.Errorf("statement %q", r.Summary.Statement)
	}

	// Next to a CT series the projection is left out, whatever comes first.
	r = compare(t, []Series{points[0], ct("2025-06-01", 0.2)}, Options{})
	if !r.Points[1].Baseline || r.Points[0].Status != StatusLeftOut || len(r.Points[0].Measures) != 0 {
		t.Errorf("mixed input %+v", r.Points)
	}
}

func TestDeterminism(t *testing.T) {
	points := timeline(0.2, 0.21, 0.19, 0.35, 0.2, 0.2, 0.2)
	for i := range points {
		points[i].Measurements.Scalars = map[string]float64{"p95": float64(i), "mean": -40, "sd": 3}
	}
	points[2].Kernel = "K70"
	sameDay := ct(dateOf(3), 0.2)
	sameDay.Key = "series/a"
	sameKey := ct(dateOf(3), 0.5) // same date and key as points[3], other content
	noDate := ct("", 0.2)
	points = append(points, sameDay, sameKey, noDate)
	want := marshal(t, Compare(points, Options{Values: ValuesBoth}))
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- a repeatable shuffle
	for range 50 {
		random.Shuffle(len(points), func(i, j int) { points[i], points[j] = points[j], points[i] })
		before := points[0].Key
		if got := marshal(t, Compare(points, Options{Values: ValuesBoth})); got != want {
			t.Fatalf("output depends on input order:\n%s\n%s", got, want)
		}
		if points[0].Key != before {
			t.Fatal("input was reordered")
		}
	}
}

// Scaling every volume by a constant changes neither fractions nor flags.
func TestScalingProperty(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- a repeatable sequence
	for range 200 {
		points := timeline(make([]float64, 2+random.IntN(8))...)
		scale := 2 + random.Int64N(50)
		scaled := make([]Series, len(points))
		for i := range points {
			voxels := 1 + random.Int64N(referenceVoxels)
			points[i].Measurements.Intervals[0].Voxels = voxels
			points[i].Measurements.Intervals[0].VolumeMm3 = float64(voxels)
			scaled[i] = points[i]
			scaled[i].Measurements = Measurements{
				Intervals:       []IntervalMeasurement{{testInterval, voxels * scale, float64(voxels * scale)}},
				ReferenceVoxels: referenceVoxels * scale,
			}
		}
		if a, b := marshal(t, Compare(points, Options{})), marshal(t, Compare(scaled, Options{})); a != b {
			t.Fatalf("fractions changed with scale %d:\n%s\n%s", scale, a, b)
		}
		both := Options{Values: ValuesBoth}
		a, b := Compare(points, both).Summary.Candidates, Compare(scaled, both).Summary.Candidates
		if !slices.EqualFunc(a, b, func(x, y Candidate) bool { return x.PointRef == y.PointRef && x.Measure == y.Measure }) {
			t.Fatalf("flags changed with scale %d", scale)
		}
	}
}
