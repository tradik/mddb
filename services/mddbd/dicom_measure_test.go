package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"

	"mddb/internal/dicom"
	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

func serMeasure(t *testing.T, s *Server, more string) *dicomMeasureResponse {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/dicom/measure",
		strings.NewReader(`{"collection":"docs","key":"`+serKey+`"`+more+`}`), nil)
	resp := &dicomMeasureResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return resp
}

func serNear(a, b float64) bool { return math.Abs(a-b) <= 1e-9*(1+math.Abs(b)) }

func TestDicomMeasureOfAWholeCT(t *testing.T) {
	got := serMeasure(t, serServer(t), "")
	const (
		dense   = 4 * 6 * 8
		padding = 2 * serSlices
		voxels  = serSlices*serRows*serCols - padding
	)
	if got.Key != serKey || got.StudyDate != "2025-01-10" || got.Modality != "CT" || got.Unit != "HU" || !got.Calibrated ||
		got.Slices != (dicomRange{0, serSlices}) || *got.Box.Rows != (dicomRange{0, serRows}) || *got.Box.Columns != (dicomRange{0, serCols}) {
		t.Errorf("%+v", got)
	}
	if got.Voxels != voxels || got.Padding != padding || !serNear(*got.VoxelVolumeMm3, 0.5) || got.GeometryIssues == nil {
		t.Errorf("%+v", got)
	}
	share := float64(dense) / voxels
	st := got.Statistics
	if st.Min != serAir || st.Max != serDense || !serNear(st.Mean, serAir+1500*share) || !serNear(st.StdDev, 1500*math.Sqrt(share*(1-share))) {
		t.Errorf("%+v", st)
	}
	if want := (dicomPercentiles{serAir, serAir, serAir, serAir, serAir, serDense, serDense}); st.Percentiles != want {
		t.Errorf("%+v", st.Percentiles)
	}
	h := st.Histogram // 1501 levels, six in a bin
	if h.Low != serAir || h.BinWidth != 6 || len(h.Counts) != 251 || h.High != serAir+6*251 || h.Counts[0] != voxels-dense || h.Counts[250] != dense {
		t.Errorf("%+v", h)
	}
	if len(got.Intervals) != 7 {
		t.Fatalf("%+v", got.Intervals)
	}
	air, last := got.Intervals[0], got.Intervals[6]
	if air.Voxels != voxels-dense || last.Min != 300 || last.Max != 3071 || last.Voxels != dense || !serNear(last.Fraction, share) || !serNear(*last.VolumeMm3, dense*0.5) {
		t.Errorf("%+v %+v", air, last)
	}
}

func TestDicomMeasureOfAPart(t *testing.T) {
	s := serServer(t)
	got := serMeasure(t, s, `,"slices":{"start":1,"end":3},"box":{"columns":{"start":4,"end":6}},
		"intervals":[{"min":500,"max":501},{"min":499,"max":500},{"min":-1000,"max":501}]`)
	if got.Slices != (dicomRange{1, 3}) || *got.Box.Rows != (dicomRange{0, serRows}) || *got.Box.Columns != (dicomRange{4, 6}) || got.Voxels != 2*serRows*2 || got.Padding != 0 {
		t.Errorf("%+v", got)
	}
	// The upper end is outside.
	for i, want := range []int64{2 * 6 * 2, 0, got.Voxels} {
		if got.Intervals[i].Voxels != want {
			t.Errorf("interval %d: %+v, want %d", i, got.Intervals[i], want)
		}
	}
	padding := serMeasure(t, s, `,"box":{"rows":{"start":0,"end":1},"columns":{"start":0,"end":2}}`)
	if padding.Voxels != 0 || padding.Padding != 2*serSlices || padding.Statistics != nil || padding.Intervals[0].Fraction != 0 {
		t.Errorf("only padding: %+v", padding)
	}
}

func TestDicomMeasureOfAnXray(t *testing.T) {
	s := dicomTestServer(t)
	c := serXray()
	c.header.PaddingValue = nil
	c.store(t, s, "docs", serKey)
	got := serMeasure(t, s, "")
	if got.Unit != "" || got.Calibrated || got.VoxelVolumeMm3 != nil || got.Intervals == nil || len(got.Intervals) != 0 || got.Voxels != serRows*serCols {
		t.Errorf("%+v", got)
	}
	if p := got.Statistics.Percentiles; p.P50 != 9500 || p.P1 != 100 || p.P99 != 19000 {
		t.Errorf("%+v", p)
	}
	got = serMeasure(t, s, `,"intervals":[{"min":0,"max":1000}]`)
	if got.Intervals[0].Voxels != 10 || got.Intervals[0].VolumeMm3 != nil {
		t.Errorf("%+v", got.Intervals)
	}
}

// Millimetres only where the stored geometry supports them.
func TestDicomVoxelVolume(t *testing.T) {
	for name, change := range map[string]func(*volume.Manifest){
		"no spacing":       func(m *volume.Manifest) { m.PixelSpacing = nil },
		"detector spacing": func(m *volume.Manifest) { m.PixelSpacing.Anatomical = false },
		"one slice":        func(m *volume.Manifest) { m.SliceSpacing = 0 },
		"doubled slices":   func(m *volume.Manifest) { m.GeometryIssues = []string{volume.IssueDuplicatePosition} },
	} {
		m := &volume.Manifest{PixelSpacing: &volume.PixelSpacing{Row: 0.5, Col: 0.25, Anatomical: true}, SliceSpacing: 2}
		if v := dicomVoxelVolume(m); v == nil || *v != 0.25 {
			t.Fatalf("known: %v", v)
		}
		change(m)
		if v := dicomVoxelVolume(m); v != nil {
			t.Errorf("%s: %g", name, *v)
		}
	}
}

func TestDicomMeasureRefusals(t *testing.T) {
	s := serServer(t)
	ctx := context.Background()
	measure := func(ctx context.Context, change func(*dicomMeasureRequest)) error {
		req := &dicomMeasureRequest{Collection: "docs", Key: serKey}
		change(req)
		resp, err := s.dicomMeasure(ctx, req)
		if (resp == nil) == (err == nil) {
			t.Errorf("%v with %v", resp, err)
		}
		return err
	}
	for text, change := range map[string]func(*dicomMeasureRequest){
		"slices must satisfy 0 <= start < end <= 6":       func(q *dicomMeasureRequest) { q.Slices = &dicomRange{0, 7} },
		"box.rows must satisfy 0 <= start < end <= 12":    func(q *dicomMeasureRequest) { q.Box = &dicomBox{Rows: &dicomRange{12, 13}} },
		"box.columns must satisfy 0 <= start < end <= 16": func(q *dicomMeasureRequest) { q.Box = &dicomBox{Columns: &dicomRange{0, 17}} },
	} {
		serWant(t, text, measure(ctx, change), http.StatusBadRequest, text)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := measure(cancelled, func(*dicomMeasureRequest) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}

	large := &dicomSeries{manifest: &volume.Manifest{Rows: 4096, Cols: 4096, Slices: make([]volume.Slice, 33)}}
	_, err := large.measure(ctx, &dicomMeasureRequest{}, nil)
	serWant(t, "too many slices", err, http.StatusBadRequest, "at most 32 slices")

	odd := serCT()
	odd.slices[3].RescaleSlope = 1e300
	odd.store(t, s, "docs", serKey)
	serWant(t, "huge values", measure(ctx, func(*dicomMeasureRequest) {}), http.StatusConflict, "no usable values")
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	suffix, err := volume.ChunkKey(odd.slices[0].SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	changeVolumeValue(t, s, volumeRef{"docs", doc.ID}, suffix, nil)
	serWant(t, "a missing chunk", measure(ctx, func(q *dicomMeasureRequest) { q.Slices = &dicomRange{0, 1} }), http.StatusConflict, "incomplete")
}

func TestDicomMeasureIntervals(t *testing.T) {
	hu := &dicomSeries{calibrated: true}
	asked, closed := hu.measureIntervals(nil)
	if !reflect.DeepEqual(asked, imgcompare.DefaultIntervals()) || closed[6].High != 3071 || closed[5].High >= 300 || closed[5].High < 299.999 {
		t.Errorf("%v %v", asked, closed)
	}
	if _, closed = hu.measureIntervals([]imgcompare.Interval{{Min: 300, Max: 3071}}); closed[0].High >= 3071 {
		t.Errorf("an interval asked for includes its max: %v", closed)
	}
}

// Slices of different rescale share one histogram.
func TestDicomBins(t *testing.T) {
	d := &dicomSeries{manifest: &volume.Manifest{Signed: true, Slices: []volume.Slice{
		{RescaleSlope: 1}, {RescaleSlope: -2, RescaleIntercept: 10}, {RescaleSlope: 1e200},
	}}}
	bins := d.measureBins(dicomRange{0, 2})
	if !bins.usable() || bins.low != -2*math.MaxInt16+10 || !serNear(bins.low+65535*bins.width, 65546) {
		t.Errorf("%+v", bins)
	}
	if d.measureBins(dicomRange{0, 3}).usable() {
		t.Error("values beyond the limit are usable")
	}
	counts := make([]int64, dicomFineBins)
	counts[100], counts[101], counts[400] = 1, 97, 2
	st := dicomBins{low: -100, width: 1}.statistics(dicom.Summary{Count: 100, Min: 0, Max: 300, Histogram: counts})
	if want := (dicomPercentiles{0, 1, 1, 1, 1, 1, 300}); st.Percentiles != want {
		t.Errorf("%+v", st.Percentiles)
	}
	if h := st.Histogram; h.BinWidth != 2 || len(h.Counts) != 151 || h.High != 302 || h.Counts[0] != 98 || h.Counts[150] != 2 || slices.Max(h.Counts[1:150]) != 0 {
		t.Errorf("%+v", h)
	}
}

func TestDicomMeasureOfSignedValues(t *testing.T) {
	s := dicomTestServer(t)
	c := serCT()
	c.header.Signed, c.header.PaddingValue = true, new(-2000)
	for i := range c.slices {
		c.slices[i].RescaleIntercept = 0
	}
	c.value = func(_, row, _ int) uint16 {
		return uint16([]int16{-2000, -1000, 40}[min(row, 2)]) // #nosec G115 -- two's complement on purpose
	}
	c.store(t, s, "docs", serKey)
	got := serMeasure(t, s, "")
	if st := got.Statistics; got.Padding != serSlices*serCols || st.Min != -1000 || st.Max != 40 || st.Percentiles.P50 != 40 {
		t.Errorf("%+v %+v", got, st)
	}
}
