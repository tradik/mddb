package volume

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestValidateRefuses(t *testing.T) {
	nan, inf, long := math.NaN(), math.Inf(1), strings.Repeat("x", maxTextLength+1)
	for name, change := range map[string]func(m *Manifest){
		"rows":                 func(m *Manifest) { m.Rows = 0 },
		"cols":                 func(m *Manifest) { m.Cols = MaxDimension + 1 },
		"bandRows zero":        func(m *Manifest) { m.BandRows = 0 },
		"bandRows over rows":   func(m *Manifest) { m.BandRows = 5 },
		"band over limit":      func(m *Manifest) { m.Rows, m.Cols, m.BandRows = 3000, 3000, 175 },
		"bitsStored":           func(m *Manifest) { m.BitsStored = 17 },
		"modality":             func(m *Manifest) { m.Modality = "" },
		"photometric":          func(m *Manifest) { m.PhotometricInterpretation = long },
		"pixel spacing":        func(m *Manifest) { m.PixelSpacing.Col = 0 },
		"pixel spacing nan":    func(m *Manifest) { m.PixelSpacing.Row = nan },
		"slice spacing":        func(m *Manifest) { m.SliceSpacing = -1 },
		"slice spacing inf":    func(m *Manifest) { m.SliceSpacing = inf },
		"frame of reference":   func(m *Manifest) { m.FrameOfReferenceUid = long },
		"many issues":          func(m *Manifest) { m.GeometryIssues = make([]string, maxIssues+1) },
		"empty issue":          func(m *Manifest) { m.GeometryIssues = []string{""} },
		"origin":               func(m *Manifest) { m.Geometry.Origin[1] = nan },
		"direction length":     func(m *Manifest) { m.Geometry.ColDirection = Vector{0, 2, 0} },
		"direction nan":        func(m *Manifest) { m.Geometry.RowDirection[0] = nan },
		"directions parallel":  func(m *Manifest) { m.Geometry.ColDirection = m.Geometry.RowDirection },
		"normal reversed":      func(m *Manifest) { m.Geometry.SliceNormal = Vector{0, 0, -1} },
		"no slices":            func(m *Manifest) { m.Slices = nil },
		"many slices":          func(m *Manifest) { m.Slices = make([]Slice, MaxSlices+1) },
		"sopHash":              func(m *Manifest) { m.Slices[0].SopHash = "1.2.3" },
		"digest":               func(m *Manifest) { m.Slices[0].Digest = "" },
		"position":             func(m *Manifest) { m.Slices[0].Position = nan },
		"image position":       func(m *Manifest) { m.Slices[0].ImagePosition[2] = inf },
		"slope":                func(m *Manifest) { m.Slices[0].RescaleSlope = 0 },
		"burned in":            func(m *Manifest) { m.Slices[0].BurnedIn = "maybe" },
		"recognizable":         func(m *Manifest) { m.Recognizable = "maybe" },
		"no series":            func(m *Manifest) { m.SeriesDocId = "" },
		"no subject":           func(m *Manifest) { m.SubjectId = "" },
		"bands":                func(m *Manifest) { m.Slices[0].Bands = 2 },
		"raw bytes":            func(m *Manifest) { m.Slices[0].RawBytes = 33 },
		"stored bytes low":     func(m *Manifest) { m.Slices[0].StoredBytes = 19 },
		"stored bytes high":    func(m *Manifest) { m.Slices[0].StoredBytes = math.MaxInt64 },
		"slice twice":          func(m *Manifest) { m.Slices[1].SopHash = m.Slices[0].SopHash },
		"slice order":          func(m *Manifest) { m.Slices[0].Position = 9 },
		"totals":               func(m *Manifest) { m.Totals.StoredBytes++ },
		"window":               func(m *Manifest) { m.Window.Width = 0 },
		"window center":        func(m *Manifest) { m.Window.Center = nan },
		"statistics nan":       func(m *Manifest) { m.Statistics.StdDev = nan },
		"statistics range":     func(m *Manifest) { m.Statistics.Min = 501 },
		"statistics deviation": func(m *Manifest) { m.Statistics.StdDev = -1 },
		"statistics mean":      func(m *Manifest) { m.Statistics.Mean = 501 },
		"statistics mean low":  func(m *Manifest) { m.Statistics.Mean = -1001 },
		"no bins":              func(m *Manifest) { m.Statistics.Histogram.Counts = nil },
		"many bins":            func(m *Manifest) { m.Statistics.Histogram.Counts = make([]int64, maxHistogramBins+1) },
		"bin width":            func(m *Manifest) { m.Statistics.Histogram.BinWidth = 0 },
		"histogram low":        func(m *Manifest) { m.Statistics.Histogram.Low = nan },
		"histogram range":      func(m *Manifest) { m.Statistics.Histogram.High = 977 },
		"negative count":       func(m *Manifest) { m.Statistics.Histogram.Counts[0] = -1 },
	} {
		m := testManifest(slicesAt(0, 0, 1)...)
		m.Statistics = testStatistics()
		if err := m.Validate(); err != nil {
			t.Fatal(err)
		}
		change(&m)
		if err := m.Validate(); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidateRefusesOtherVersions(t *testing.T) {
	m := testManifest(testSlice(0, 0))
	m.FormatVersion = ManifestVersion + 1
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedVersion) {
		t.Error(err)
	}
}

func TestValidateAcceptsTheMinimum(t *testing.T) {
	m := testManifest(testSlice(0, 0))
	m.Geometry, m.PixelSpacing, m.Window, m.FrameOfReferenceUid = nil, nil, nil, ""
	if err := m.Validate(); err != nil {
		t.Error(err)
	}
	m.Statistics = &Statistics{}
	if err := m.Validate(); err != nil {
		t.Error(err)
	}
}

func TestValidateAcceptsRealChunkSizes(t *testing.T) {
	for _, cols := range []int{1, 8, 512} {
		values := randomBand(cols, cols)
		chunk, err := EncodeBand(values, cols)
		if err != nil {
			t.Fatal(err)
		}
		slice := testSlice(0, 0)
		slice.RawBytes, slice.StoredBytes = int64(2*cols*cols), int64(len(chunk))
		m := testManifest(slice)
		m.Rows, m.Cols, m.BandRows = cols, cols, cols
		if err := m.Validate(); err != nil {
			t.Errorf("%d×%d of noise: %v", cols, cols, err)
		}
	}
}
