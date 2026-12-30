package imgcompare

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const referenceVoxels = 1_000_000

// testInterval is the interval whose value the tests plant.
var testInterval = Interval{-20, 100}

const testFraction = "fraction:-20..100"

// ct returns a complete, calibrated series whose test interval holds the given
// fraction of the reference voxels.
func ct(date string, fraction float64) Series {
	voxels := int64(fraction * referenceVoxels)
	return Series{
		StudyDate: date, Key: "series/" + date, Modality: "CT", BodyPart: "PART-A", Calibrated: true,
		Kernel: "K40", Contrast: ContrastNo, SliceThickness: 1, PixelSpacing: [2]float64{0.8, 0.8},
		CoverageMm: 300, Orientation: [6]float64{1, 0, 0, 0, 1, 0}, FrameOfReferenceUID: "frame/" + date,
		Measurements: Measurements{
			Intervals:       []IntervalMeasurement{{Interval: testInterval, Voxels: voxels, VolumeMm3: float64(voxels) * 0.64}},
			ReferenceVoxels: referenceVoxels,
		},
	}
}

func dateOf(i int) string { return fmt.Sprintf("2025-%02d-01", i+1) }

// timeline returns one series per fraction, a month apart.
func timeline(fractions ...float64) []Series {
	points := make([]Series, len(fractions))
	for i, f := range fractions {
		points[i] = ct(dateOf(i), f)
	}
	return points
}

func resultOf(t *testing.T, r Result, point int, id string) MeasureResult {
	t.Helper()
	measures := r.Points[point].Measures
	i := slices.IndexFunc(measures, func(m MeasureResult) bool { return m.Measure == id })
	if i < 0 {
		t.Fatalf("point %d has no measure %s", point, id)
	}
	return measures[i]
}

func candidateDates(r Result) []string {
	dates := []string{}
	for _, c := range r.Summary.Candidates {
		dates = append(dates, c.StudyDate)
	}
	return dates
}

var forbidden = []string{
	"diagnos", "normal", "lesion", "tumor", "tumour", "cancer", "disease", "patholog", "tissue", "organ",
	"bone", "lung", "liver", "muscle", "blood", "fat ", "water", "air ", "soft", "nodule", "finding", "clinical",
}

// marshal encodes a result and holds every result of the test suite to the
// wording rule.
func marshal(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	lower := strings.ToLower(string(data))
	for _, word := range forbidden {
		if strings.Contains(lower, word) {
			t.Errorf("output contains %q: %s", word, lower)
		}
	}
	return string(data)
}

func compare(t *testing.T, points []Series, opts Options) Result {
	t.Helper()
	r := Compare(points, opts)
	marshal(t, r)
	return r
}

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }
