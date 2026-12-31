package volume

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// testSlice is a 4×4 slice at the given height; the number is its identity.
func testSlice(number int, z float64) Slice {
	return Slice{
		SopHash: SopHash("1.2.3", number), ImagePosition: Vector{-100, -100, z},
		RescaleSlope: 1, RescaleIntercept: -1024,
		Bands: 1, RawBytes: 32, StoredBytes: 40, Digest: SliceDigest([]uint16{1}),
	}
}

func testManifest(list ...Slice) Manifest {
	m := Manifest{
		SeriesDocId: "docs|series|en", SubjectId: "S1", Modality: "CT", Rows: 4, Cols: 4, BandRows: 4, BitsStored: 12,
		PhotometricInterpretation: "MONOCHROME2",
		PixelSpacing:              &PixelSpacing{Row: 0.7, Col: 0.7, Anatomical: true},
		Geometry:                  &Geometry{RowDirection: Vector{1, 0, 0}, ColDirection: Vector{0, 1, 0}, SliceNormal: Vector{0, 0, 1}},
		FrameOfReferenceUid:       "1.2.3.4",
		Slices:                    list,
		Window:                    &Window{Center: 40, Width: 400},
	}
	m.Finalize()
	return m
}

func testStatistics() *Statistics {
	return &Statistics{Min: -1000, Max: 500, Mean: 10, StdDev: 90,
		Histogram: &Histogram{Low: -1024, High: 976, BinWidth: 1000, Counts: []int64{3, 13}}}
}

// slicesAt returns one slice per height, numbered from first.
func slicesAt(first int, heights ...float64) []Slice {
	var list []Slice
	for i, z := range heights {
		list = append(list, testSlice(first+i, z))
	}
	return list
}

func TestFinalizeOrdersAndMeasures(t *testing.T) {
	input := slicesAt(0, 5, 0, 2.5)
	given := slices.Clone(input)
	m := testManifest(input...)
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input, given) {
		t.Error("Finalize changed the caller's list")
	}
	if m.Slices[0].Position != 0 || m.Slices[2].Position != 5 || m.SliceSpacing != 2.5 {
		t.Errorf("positions %v, %v, spacing %v", m.Slices[0].Position, m.Slices[2].Position, m.SliceSpacing)
	}
	if m.Geometry.Origin != (Vector{-100, -100, 0}) || m.GeometryIssues != nil {
		t.Errorf("origin %v, issues %v", m.Geometry.Origin, m.GeometryIssues)
	}
	if m.Totals != (Totals{Slices: 3, RawBytes: 96, StoredBytes: 120}) {
		t.Errorf("totals %+v", m.Totals)
	}
}

func TestFinalizeFindsIssues(t *testing.T) {
	for _, tc := range []struct {
		name    string
		heights []float64
		spacing float64
		want    []string
	}{
		{"single", []float64{1}, 0, nil},
		{"rounded positions", []float64{0, 0.6, 1.3, 1.9, 2.5}, 0.6, nil},
		{"gap", []float64{0, 1, 2, 5, 6}, 1, []string{IssueSliceGap}},
		{"irregular", []float64{0, 2, 4, 6.5, 8.5}, 2, []string{IssueIrregularSpacing}},
		{"duplicate", []float64{0, 1, 1, 2}, 1, []string{IssueDuplicatePosition}},
		{"all in one place", []float64{3, 3}, 0, []string{IssueDuplicatePosition}},
	} {
		m := testManifest(slicesAt(0, tc.heights...)...)
		if !slices.Equal(m.GeometryIssues, tc.want) || math.Abs(m.SliceSpacing-tc.spacing) > 1e-9 {
			t.Errorf("%s: issues %v, spacing %v", tc.name, m.GeometryIssues, m.SliceSpacing)
		}
	}
}

func TestFinalizeWithoutGeometryKeepsPositions(t *testing.T) {
	list := slicesAt(0, 0, 0)
	list[0].Position, list[1].Position = 2, 1
	m := testManifest()
	m.Geometry, m.Slices, m.GeometryIssues = nil, list, []string{"noGeometry", IssueSliceGap}
	m.Finalize()
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if m.Slices[0].Position != 1 || m.SliceSpacing != 0 || !slices.Equal(m.GeometryIssues, []string{"noGeometry"}) {
		t.Errorf("%+v", m)
	}
}

func TestManifestJSON(t *testing.T) {
	m := testManifest(slicesAt(0, 0, 1)...)
	m.Statistics = testStatistics()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeManifest(data)
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, got, m)
	}
	for _, key := range []string{`"formatVersion":1`, `"sopHash":`, `"frameOfReferenceUid":`, `"storedBytes":`, `"sliceNormal":[0,0,1]`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("no %s in %s", key, data)
		}
	}
	extended := strings.Replace(string(data), `{"sopHash"`, `{"later":[1],"sopHash"`, 1)
	extended = strings.Replace(extended, `{`, `{"alsoLater":{"a":null},`, 1)
	got, err = DecodeManifest([]byte(extended))
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Errorf("unknown fields: %v", err)
	}
}

func TestDecodeManifestRefuses(t *testing.T) {
	for name, data := range map[string]string{
		"nothing": "", "text": "x", "null": "null", "a list": "[]",
		"too much": strings.Repeat(" ", MaxManifestBytes+1),
	} {
		if _, err := DecodeManifest([]byte(data)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLargestManifestFits(t *testing.T) {
	list := make([]Slice, MaxSlices)
	for i := range list {
		list[i] = testSlice(i, -1234.5678901234567+float64(i)*0.62512345678901)
		list[i].ImagePosition[0], list[i].ImagePosition[1] = -123.45678901234567, -123.45678901234567
		list[i].RescaleSlope, list[i].RescaleIntercept = 1.2345678901234567, -1024.1234567890123
	}
	m := testManifest(list...)
	m.Statistics = &Statistics{Histogram: &Histogram{High: maxHistogramBins, BinWidth: 1, Counts: make([]int64, maxHistogramBins)}}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeManifest(data); err != nil || len(data) > MaxManifestBytes/2 {
		t.Errorf("%d bytes: %v", len(data), err)
	}
}

func FuzzDecodeManifest(f *testing.F) {
	m := testManifest(slicesAt(0, 0, 1, 3)...)
	m.Statistics = testStatistics()
	data, err := json.Marshal(m)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte(`{"formatVersion":1,"slices":[{}]}`))
	f.Add([]byte(`{"formatVersion":1e9,"later":true}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := DecodeManifest(data)
		if err != nil {
			return
		}
		if _, err := json.Marshal(m); err != nil {
			t.Fatalf("an accepted manifest cannot be encoded: %v", err)
		}
		merged, err := m.Merge(m)
		if errors.Is(err, ErrMergeMismatch) {
			t.Fatalf("a manifest does not match itself: %v", err)
		}
		if err == nil && len(merged.Slices) != len(m.Slices) {
			t.Fatalf("merging with itself made %d of %d slices", len(merged.Slices), len(m.Slices))
		}
	})
}
