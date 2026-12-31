package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

// cmpManifest is a series of 100 whole values from -1024 to 976 in bins of 20,
// all in the bin of -24, unless changed.
func cmpManifest(change func(*volume.Manifest)) *volume.Manifest {
	m := &volume.Manifest{Rows: 10, Cols: 10, Slices: []volume.Slice{{RescaleSlope: 1, RescaleIntercept: -1024}}, Statistics: &volume.Statistics{
		Min: -1000, Max: 900, Histogram: &volume.Histogram{Low: -1024, High: 976, BinWidth: 20, Counts: make([]int64, 100)},
	}}
	m.Statistics.Histogram.Counts[50] = 100 // -24 <= value < -4
	if change != nil {
		change(m)
	}
	return m
}

func TestDicomCountsFromHistogram(t *testing.T) {
	r := func(low, high float64) []imgcompare.Interval { return []imgcompare.Interval{{Min: low, Max: high}} }
	fraction := func(m *volume.Manifest) { m.Slices[0].RescaleSlope = 0.5 }
	shifted := func(m *volume.Manifest) { h := m.Statistics.Histogram; h.Low, h.High = -1024.5, 975.5 }
	for name, c := range map[string]struct {
		change func(*volume.Manifest)
		ranges []imgcompare.Interval
		want   int64 // -1: the slices have to be read
	}{
		"both on edges":            {nil, r(-24, -4), 100},
		"an empty range":           {nil, r(-4, 16), 0},
		"beyond the values":        {nil, r(-1500, math.Inf(1)), 100},
		"the end between bins":     {nil, r(-24, 0), -1},
		"the start between bins":   {nil, r(-23, 976), -1},
		"between whole values":     {nil, r(-24.5, -4.25), 100},
		"the same, with fractions": {fraction, r(-24.5, -4.25), -1},
		"edges, with fractions":    {fraction, r(-24, -4), 100},
		"bins around the values":   {shifted, r(-24, -4), 100},
		"a fractional intercept":   {func(m *volume.Manifest) { m.Slices[0].RescaleIntercept = 0.5; shifted(m) }, r(-24, -4), -1},
		"another rescale":          {func(m *volume.Manifest) { m.Slices = append(m.Slices, volume.Slice{RescaleSlope: 2}) }, r(-24, -4), -1},
		"no statistics":            {func(m *volume.Manifest) { m.Statistics = nil }, r(-24, -4), -1},
		"no histogram":             {func(m *volume.Manifest) { m.Statistics.Histogram = nil }, r(-24, -4), -1},
		"values below the bins":    {func(m *volume.Manifest) { m.Statistics.Min = -1025 }, r(-24, -4), -1},
		"values above the bins":    {func(m *volume.Manifest) { m.Statistics.Max = 977 }, r(-24, -4), -1},
		"the end of the last bin":  {func(m *volume.Manifest) { m.Statistics.Max = 976 }, r(-24, 976), -1},
		"counts are missing":       {func(m *volume.Manifest) { m.Statistics.Histogram.Counts[50] = 99 }, r(-24, -4), -1},
		"padding is missing":       {func(m *volume.Manifest) { m.Statistics.Histogram.Counts[50] = 99; m.PaddingValue = new(0) }, r(-24, -4), 99},
		"too many counts":          {func(m *volume.Manifest) { m.Statistics.Histogram.Counts[50] = 101; m.PaddingValue = new(0) }, r(-24, -4), -1},
	} {
		got := countsFromHistogram(cmpManifest(c.change), c.ranges)
		if c.want < 0 && got != nil || c.want >= 0 && !slices.Equal(got, []int64{c.want}) {
			t.Errorf("%s: %v, want %d", name, got, c.want)
		}
	}
}

// The histogram and the slices give the same counts, and the last default
// interval includes its end.
func TestDicomCountsAgree(t *testing.T) {
	s := dicomTestServer(t)
	values := make([]uint16, 100)
	for i, hu := range []int{-1024, -901, -900, -501, -500, -151, -150, -21, -20, 99, 100, 299, 300, 3070, 3071, 3072} {
		values[i] = uint16(hu + 1024) // #nosec G115 -- a synthetic value from 0
	}
	for i := 16; i < 100; i++ {
		values[i] = 1024
	}
	m := cmpStoredVolume(t, s, "agree", cmpHeader(nil), values)
	reader, err := s.openVolume(cmpCollection, "agree")
	if err != nil {
		t.Fatal(err)
	}
	ranges := newDicomCountRanges(nil).ranges
	part, _ := newDicomSeriesPart(&reader.manifest, nil, nil)
	counted, err := (&comparedVolume{reader: reader, part: part}).countSlices(context.Background(), ranges)
	if err != nil || !slices.Equal(counted.ranges, []int64{2, 2, 2, 2, 86, 2, 3, 96}) {
		t.Fatalf("%v %v", counted, err)
	}
	h := &volume.Histogram{Low: -1024, High: 3072 + 1024, BinWidth: 1, Counts: make([]int64, 5120)}
	for _, v := range values {
		h.Counts[v]++
	}
	m.Statistics = &volume.Statistics{Min: -1024, Max: 3072, Histogram: h}
	if got := countsFromHistogram(&m, ranges); !slices.Equal(got, counted.ranges) {
		t.Errorf("histogram %v, slices %v", got, counted)
	}
}

// Each slice has its own rescale, values may be negative as stored, and
// padding is not part of the image.
func TestDicomCountSlices(t *testing.T) {
	s := dicomTestServer(t)
	header := cmpHeader(func(m *volume.Manifest) { m.Signed = true; m.PaddingValue = new(-2000) })
	w, err := s.newVolumeWriter(cmpCollection, "signed", header)
	if err != nil {
		t.Fatal(err)
	}
	for i, slope := range []float64{1, 1, 2} {
		slice := volumeSliceAt(i)
		slice.RescaleSlope, slice.RescaleIntercept = slope, 0
		values := make([]uint16, 100)
		for v := range values {
			values[v] = 0xffce // -50
		}
		values[0] = 0xf830 // -2000
		if err := w.writeSlice(slice, values); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	reader, err := s.openVolume(cmpCollection, "signed")
	if err != nil {
		t.Fatal(err)
	}
	part, _ := newDicomSeriesPart(&reader.manifest, nil, nil)
	m := &comparedVolume{reader: reader, part: part}
	ranges := []imgcompare.Interval{{Min: -50, Max: -49}, {Min: -100, Max: -99}, {Min: -5000, Max: 0}}
	if got, err := m.countSlices(context.Background(), ranges); err != nil || !slices.Equal(got.ranges, []int64{198, 99, 297}) {
		t.Errorf("%v %v", got, err)
	}
}

// Without the volume of a voxel only the fractions are compared.
func TestDicomCompareWithoutVoxelVolume(t *testing.T) {
	s := dicomTestServer(t)
	for n := 1; n < 3; n++ {
		cmpStoredSeries(t, s, cmpSeries{study: n, series: 1, date: "2025-01-10", soft: 20, slices: 1})
	}
	r := cmpResult(t, s, "")
	if len(r.Summary.NotMeasured) != 7 || cmpMeasure(t, r, 1, cmpFraction).Value == nil {
		t.Errorf("%+v", r.Summary)
	}
}

// A comparison that uses the stored histogram reads no slice.
func TestDicomCompareUsesTheHistogram(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	docID := genID(cmpCollection, keys[1], dicomDocumentLang)
	reader, err := s.openVolume(cmpCollection, docID)
	if err != nil {
		t.Fatal(err)
	}
	m := reader.manifest
	h := &volume.Histogram{Low: -1024, High: 1024, BinWidth: 4, Counts: make([]int64, 512)}
	h.Counts[(40+1024)/4], h.Counts[(200+1024)/4] = 160, 240
	m.Statistics = &volume.Statistics{Min: 40, Max: 200, Mean: 136, Histogram: h}
	if err := s.putVolumeStatistics(cmpCollection, docID, m); err != nil {
		t.Fatal(err)
	}
	if r := cmpResult(t, s, ""); *cmpMeasure(t, r, 1, cmpFraction).Value != 0.4 || *cmpMeasure(t, r, 0, cmpFraction).Value != 0.2 {
		t.Errorf("%+v", r.Points)
	}
}

func TestDicomCompareWorkLimit(t *testing.T) {
	s := dicomTestServer(t)
	cmpHistory(t, s, 20)
	key := cmpStoredSeries(t, s, cmpSeries{study: 2, series: 1, date: "2025-02-10", noPixels: true})
	// Only the manifest is written: the size is refused before a slice is read.
	m := volumeHeader(1024, 1024)
	bandRows, bands, err := volume.Plan(m.Rows, m.Cols)
	if err != nil {
		t.Fatal(err)
	}
	m.BandRows = bandRows
	for i := range 2100 {
		slice := volumeSliceAt(i)
		slice.Bands, slice.RawBytes, slice.StoredBytes, slice.Hounsfield = bands, 2<<20, 1<<20, true
		slice.Digest = volume.SliceDigest([]uint16{0})
		m.Slices = append(m.Slices, slice)
	}
	m.Finalize()
	ref := volumeRef{cmpCollection, genID(cmpCollection, key, dicomDocumentLang)}
	m.SeriesDocId = ref.docID
	if _, err := s.updateVolumeManifest(ref, func(volume.Manifest, error) (volume.Manifest, error) { return m, nil }); err != nil {
		t.Fatal(err)
	}
	const series = `{"collection":"docs","series":["dicom/1.1/2.1.1","dicom/1.2/2.2.1"]`
	cmpCall(t, s, http.StatusBadRequest, series+`}`)
	// Fewer slices are few enough; that they are not stored is found then.
	cmpCall(t, s, http.StatusConflict, series+`,"regions":[{"key":"dicom/1.2/2.2.1","slices":{"start":0,"end":10}}]}`)
}

func TestDicomCompareSeesAnImport(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20)
	docID := genID(cmpCollection, keys[0], dicomDocumentLang)
	reader, err := s.openVolume(cmpCollection, docID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.checkUnchanged(reader); err != nil {
		t.Errorf("nothing changed: %v", err)
	}
	cmpStoredVolume(t, s, docID, cmpHeader(nil), cmpSoftSlice(70))
	if err := s.checkUnchanged(reader); !errors.Is(err, errVolumeChanged) {
		t.Errorf("a slice was replaced: %v", err)
	}
	s.deleteVolume(cmpCollection, docID)
	if err := s.checkUnchanged(reader); !errors.Is(err, errVolumeNotFound) {
		t.Errorf("deleted: %v", err)
	}
	for _, e := range []error{errVolumeNotFound, errVolumeIncomplete, errVolumeChanged} {
		if detail := dicomErrorDetail(dicomPixelError("series[0]", e)); detail["status"] != http.StatusConflict {
			t.Errorf("%v: %v", e, detail)
		}
	}
}
