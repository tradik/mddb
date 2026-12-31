package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	"mddb/internal/segment"
	"mddb/internal/stats"
	"mddb/internal/volume"
)

// s3Rows stores a mask of the first rows of slices 1 and 2 of a series of
// cmpStoredSeries: 20 voxels of 0.5 mm³ per row.
func s3Rows(t *testing.T, s *Server, series, label string, rows int) string {
	t.Helper()
	return s3StoreMaskAs(t, s, cmpCollection, series, &dicomNewMask{label: label, slug: dicomMaskSlug(label), method: dicomMaskImported,
		errors: s3Exact()}, s3FirstRows(rows))
}

// s3Exact is a small error: of these masks every voxel lies at the surface, so
// that the one that is measured hides any change.
func s3Exact() dicomMaskErrors {
	return dicomMaskErrors{volumeMm3: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 4})}
}

func s3FirstRows(rows int) func(int, int, int) bool {
	return func(slice, row, _ int) bool { return (slice == 1 || slice == 2) && row < rows }
}

// s3Grown is s3Rows for a mask grown over a range of values.
func s3Grown(t *testing.T, s *Server, series string, rows, low, high, radius int) {
	t.Helper()
	s3StoreMaskAs(t, s, cmpCollection, series, &dicomNewMask{label: "Body", slug: "body", method: dicomMaskGrown,
		report: &segment.Report{Min: low, Max: high}, openingRadius: radius, errors: s3Exact()}, s3FirstRows(rows))
}

func TestDicomCompareMasks(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20, 20, 20)
	s3Rows(t, s, keys[0], "Body", 4)
	s3Rows(t, s, keys[1], "Body", 4)
	s3Rows(t, s, keys[2], "Body", 8)
	s3Rows(t, s, keys[3], "Another", 8)

	for name, more := range map[string]string{
		"by subject": `,"label":" Body\n"`,
		"by keys":    `{"collection":"docs","label":"Body","series":["` + strings.Join(keys, `","`) + `"]}`,
	} {
		r := cmpResult(t, s, more)
		if len(r.Points) != 4 || r.Summary.Baseline.SeriesKey != keys[0] || r.Points[0].StudyDate != "2025-01-10" {
			t.Fatalf("%s: %+v", name, r)
		}
		changed := cmpMeasure(t, r, 2, imgcompare.KindVolume)
		if *changed.Value != 80 || *changed.Previous.Percent != 100 || !changed.ReviewCandidate {
			t.Errorf("%s: %+v", name, changed)
		}
		if u := changed.Previous.Uncertainty; u == nil || changed.Uncertainty.PlusMinus != 4 || !*changed.Previous.Beyond || u.PlusMinus < 5.6 {
			t.Errorf("%s: %+v", name, changed.Previous)
		}
		if same := cmpMeasure(t, r, 1, imgcompare.KindVolume); *same.Value != 40 || same.ReviewCandidate {
			t.Errorf("%s: %+v", name, same)
		}
		// 20 of the 40 voxels of a slice are 40 HU, the others 200; then 20 of 80.
		if mean := cmpMeasure(t, r, 1, "scalar:meanHu"); *mean.Value != 120 {
			t.Errorf("%s: %+v", name, mean)
		}
		if share := cmpMeasure(t, r, 2, cmpFraction); *share.Value != 0.25 {
			t.Errorf("%s: %+v", name, share)
		}
		none := r.Points[3]
		if none.Comparability == nil || none.Measures == nil || cmpMeasure(t, r, 3, imgcompare.KindVolume).Value != nil {
			t.Errorf("%s: a series without the mask: %+v", name, none)
		}
		for _, m := range none.Measures {
			if m.Value != nil {
				t.Errorf("%s: %s has a value", name, m.Measure)
			}
		}
		if !cmpHasCaveat(r, "Nothing was measured in points[3]:") || !cmpHasCaveat(r, "made separately for each date") || !cmpHasCaveat(r, dicomCaveatMaskReference) ||
			cmpHasCaveat(r, dicomCaveatMethods) || cmpHasCaveat(r, dicomCaveatReference) {
			t.Errorf("%s: %q", name, r.Summary.Caveats)
		}
	}
}

// Masks made in different ways give no candidate, by the mechanism that a
// different kernel has.
func TestDicomCompareMasksMadeInDifferentWays(t *testing.T) {
	for name, last := range map[string]func(*testing.T, *Server, string){
		"range":    func(t *testing.T, s *Server, key string) { s3Grown(t, s, key, 8, 0, 90, 1) },
		"radius":   func(t *testing.T, s *Server, key string) { s3Grown(t, s, key, 8, 0, 100, 2) },
		"imported": func(t *testing.T, s *Server, key string) { s3Rows(t, s, key, "Body", 8) },
		"the same": func(t *testing.T, s *Server, key string) { s3Grown(t, s, key, 8, 0, 100, 1) },
	} {
		s := dicomTestServer(t)
		keys := cmpHistory(t, s, 20, 20)
		s3Grown(t, s, keys[0], 4, 0, 100, 1)
		last(t, s, keys[1])
		r := cmpResult(t, s, `,"label":"Body"`)
		m, same := cmpMeasure(t, r, 1, imgcompare.KindVolume), name == "the same"
		if m.ReviewCandidate != same || (len(m.SuppressedBy) == 0) != same || cmpHasCaveat(r, dicomCaveatMethods) == same || *m.Value != 80 {
			t.Errorf("%s: %+v %q", name, m, r.Summary.Caveats)
		}
		if !same && m.SuppressedBy[0] != imgcompare.CheckMaskMethod {
			t.Errorf("%s: %v", name, m.SuppressedBy)
		}
	}
}

func TestDicomCompareChoosesMasks(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20, 20)
	// The first study has a second series, which alone has the mask, although
	// the first fits better by its slices.
	second := cmpStoredSeries(t, s, cmpSeries{study: 1, series: 2, date: "2025-01-10", soft: 20, slices: 3})
	s3Rows(t, s, second, "Body", 4)
	s3Rows(t, s, keys[1], "Body", 2)
	n := &dicomNewMask{label: "Body", slug: "body-2", method: dicomMaskImported}
	s3StoreMaskAs(t, s, cmpCollection, keys[1], n, s3FirstRows(4))
	r := cmpResult(t, s, `,"label":"Body"`)
	if r.Points[0].SeriesKey != second || r.Summary.Baseline.SeriesKey != second || *cmpMeasure(t, r, 1, imgcompare.KindVolume).Value != 40 {
		t.Errorf("%+v", r.Summary)
	}
	if !cmpHasCaveat(r, "points[1] has 2 masks") || !cmpHasCaveat(r, "body-2.") || !cmpHasCaveat(r, dicomCaveatPickedMask) {
		t.Errorf("%q", r.Summary.Caveats)
	}

	// The baseline must have a mask: by default the first one that has.
	third := cmpStoredSeries(t, s, cmpSeries{study: 4, series: 1, date: "2024-01-10", soft: 20})
	if r = cmpResult(t, s, `,"label":"Body"`); r.Points[0].SeriesKey != third || r.Summary.Baseline.SeriesKey != second {
		t.Errorf("%+v", r.Summary)
	}
	if r = cmpResult(t, s, `,"label":"Body","baseline":"2025-02-10"`); r.Summary.Baseline.SeriesKey != keys[1] {
		t.Errorf("%+v", r.Summary.Baseline)
	}
	cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`,"label":"Body","baseline":"2024-01-10"}`)
}

func TestDicomCompareMasksRefusals(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	s3Rows(t, s, keys[0], "Body", 4)
	if text := cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`,"label":"Body"}`); !strings.Contains(text, "1 of the 2 series have one") {
		t.Error(text)
	}
	if text := cmpCall(t, s, http.StatusBadRequest, `{`+cmpSubject+`,"label":"\u0007"}`); !strings.Contains(text, "no printable text") {
		t.Error(text)
	}
	cmpCall(t, s, http.StatusBadRequest, `{`+cmpSubject+`,"label":"Body","regions":[{"key":"`+keys[0]+`"}]}`)

	// A mask made before the series changed counts as none.
	s3Rows(t, s, keys[1], "Body", 4)
	docID := genID(cmpCollection, keys[1], dicomDocumentLang)
	cmpStoredVolume(t, s, docID, cmpHeader(nil), cmpSoftSlice(50))
	cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`,"label":"Body"}`)

	// What goes wrong after the masks were found names the series, not its key.
	s = dicomTestServer(t)
	keys = cmpHistory(t, s, 20, 20)
	masks := []string{s3Rows(t, s, keys[0], "Body", 4), s3Rows(t, s, keys[1], "Body", 4)}
	compared := func() []*dicomCompared {
		q := &dicomCompareRequest{Collection: cmpCollection, Label: "Body", Series: keys}
		selected, err := s.selectDicomSeries(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		return selected.series
	}
	measure := func(series []*dicomCompared) error {
		return s.measureDicomMasks(t.Context(), cmpCollection, series, newDicomCountRanges(nil))
	}
	series := compared()
	mskSetSlice(t, s, cmpCollection, genID(cmpCollection, masks[0], dicomDocumentLang), 1, []byte("damaged"))
	if err := measure(series); err == nil || !strings.HasPrefix(err.Error(), "series[0]") {
		t.Errorf("a damaged mask: %v", err)
	}
	cut := series[1:]
	cut[0].point.Modality = "DX"
	if err := measure(cut); err != nil || cut[0].point.Measurements.VolumeMm3 != nil {
		t.Errorf("a projection was measured: %v", err)
	}
	series = compared()[1:]
	chunk, err := volume.ChunkKey(volumeSliceAt(2).SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := volumeRef{cmpCollection, genID(cmpCollection, keys[1], dicomDocumentLang)}
	changeVolumeValue(t, s, ref, chunk, nil)
	if err := measure(series); err == nil || !strings.HasPrefix(err.Error(), "series[1]") {
		t.Errorf("a missing slice: %v", err)
	}
	s.deleteVolume(cmpCollection, genID(cmpCollection, keys[1], dicomDocumentLang))
	if err := measure(series); err == nil {
		t.Error("pixels that are gone")
	}
	if _, err := s.selectDicomSeries(t.Context(), &dicomCompareRequest{Collection: cmpCollection, Label: "Body", Series: keys}); err == nil {
		t.Error("masks without pixels")
	}
	if text := cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`,"label":"Body"}`); strings.Contains(text, "dicom/") {
		t.Error(text)
	}
	cmpBreakDoc(t, s, masks[1], dicomDocumentLang)
	if err := s.attachMasks(&dicomCompareRequest{Collection: cmpCollection, Label: "Body"}, series); !errors.Is(err, errDicomComparedRead) {
		t.Errorf("a mask document that cannot be read: %v", err)
	}
	if err := checkComparedVoxels(dicomMaxComparedVoxels + 1); err == nil {
		t.Error("too much work")
	}
}

// Padding inside a mask is no value: the mean leaves it out.
func TestDicomMaskMeasurements(t *testing.T) {
	r := newDicomCountRanges(nil)
	counted := &dicomCounted{ranges: make([]int64, len(r.ranges))}
	stored := &dicomStoredCounts{slope: 1}
	stored.patterns[7], stored.patterns[30], stored.patterns[50] = 100, 1, 1
	stored.addTo(counted, r.ranges, &volume.Manifest{PaddingValue: new(7)})
	m := r.maskMeasurements(counted, &dicomUsedMask{VoxelCount: 102}, -1)
	if m.Scalars[dicomScalarMean] != 40 || m.ReferenceVoxels != 102 || m.VolumeMm3 != nil {
		t.Errorf("%+v", m)
	}
	if m = r.maskMeasurements(&dicomCounted{ranges: counted.ranges}, &dicomUsedMask{VoxelCount: 1}, 1); m.Scalars != nil {
		t.Errorf("no value has no mean: %+v", m.Scalars)
	}
	if got := (&dicomMaskInfo{Method: dicomMaskGrown}).howMade(); got != dicomMaskGrown {
		t.Errorf("unknown parameters: %s", got)
	}
}

// A mask of a few voxels changes by less than the error of its outline.
func TestDicomCompareWithinTheError(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	s3StoreMask(t, s, cmpCollection, keys[0], "Body", s3FirstRows(4))
	s3StoreMask(t, s, cmpCollection, keys[1], "Body", s3FirstRows(6))
	m := cmpMeasure(t, cmpResult(t, s, `,"label":"Body"`), 1, imgcompare.KindVolume)
	if m.ReviewCandidate || !m.WithinError || *m.Previous.Beyond || *m.Previous.Percent != 50 || !strings.Contains(m.Statement, "within the measurement error") {
		t.Errorf("%+v", m)
	}
}
