package imgcompare

import (
	"slices"
	"strings"
	"testing"

	"mddb/internal/stats"
)

// masked is a series measured inside a mask.
func masked(date string, mm3 float64, method string) Series {
	s := ct(date, 0.2)
	s.MaskMethod = method
	s.Measurements.VolumeMm3 = &mm3
	s.Measurements.Scalars = map[string]float64{"meanHu": 40}
	return s
}

func TestCompareMasks(t *testing.T) {
	const grown = "grown over 0 to 100 HU"
	points := []Series{masked("2025-01-01", 1000, grown), masked("2025-02-01", 1400, grown), masked("2025-03-01", 2000, "imported"), ct("2025-04-01", 0.2)}
	points[3].Measurements = Measurements{}
	r := compare(t, points, Options{})

	changed := resultOf(t, r, 1, KindVolume)
	if !changed.ReviewCandidate || changed.Kind != KindVolume || changed.Interval != nil || !strings.HasPrefix(changed.Statement, "The volume of the mask changed by +40 %") {
		t.Errorf("a changed volume: %+v", changed)
	}
	other := resultOf(t, r, 2, KindVolume)
	if other.ReviewCandidate || !slices.Equal(other.SuppressedBy, []string{CheckMaskMethod}) || !strings.Contains(other.Statement, "way the mask was made") {
		t.Errorf("a mask made in another way: %+v", other)
	}
	if none := resultOf(t, r, 3, KindVolume); none.Value != nil || r.Points[3].Status != StatusComparable {
		t.Errorf("a point without a mask: %+v %+v", none, r.Points[3])
	}
	if r.Summary.Caveats[0] != caveatMasks || slices.Contains(r.Summary.Caveats, caveatNotAligned) {
		t.Errorf("caveats: %q", r.Summary.Caveats)
	}
	if got := resultOf(t, r, 1, "scalar:meanHu"); got.Value == nil || *got.Value != 40 {
		t.Errorf("mean: %+v", got)
	}
}

// A change that reaches the threshold but not the errors of the two volumes is
// no candidate.
func TestChangeWithinTheMeasurementError(t *testing.T) {
	series := []Series{masked("2025-01-01", 1000, "regionGrow"), masked("2025-02-01", 1400, "regionGrow")}
	for i := range series {
		series[i].Measurements.Errors = map[string]*stats.Uncertainty{
			KindVolume: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 400}),
		}
	}
	got := resultOf(t, compare(t, series, Options{}), 1, KindVolume)
	if got.ReviewCandidate || !got.WithinError || *got.Previous.Beyond || !strings.HasSuffix(got.Statement, textWithinError) {
		t.Errorf("%+v", got)
	}
}

func TestMaskMethodIsOnlyCheckedBetweenMasks(t *testing.T) {
	a, b := masked("2025-01-01", 1, "imported"), masked("2025-02-01", 1, "IMPORTED")
	if got := checkOf(t, Comparable(a, b), CheckMaskMethod); got.Outcome != OutcomePass {
		t.Errorf("same method: %+v", got)
	}
	b.MaskMethod = ""
	for _, c := range Comparable(a, b) {
		if c.Code == CheckMaskMethod {
			t.Errorf("checked against a series without a mask: %+v", c)
		}
	}
}

func TestMaskVolumeMustBeUsable(t *testing.T) {
	r := compare(t, []Series{masked("2025-01-01", -1, "imported"), masked("2025-02-01", 5, "imported")}, Options{})
	if got := resultOf(t, r, 0, KindVolume); got.Value != nil {
		t.Errorf("a negative volume was compared: %+v", got)
	}
}
