package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/mesh"
	"mddb/internal/volume"
)

// The key of the synthetic series of these tests.
const serKey = "dicom/2.25.1/2.25.2"

// Values of the synthetic CT: a box of serDense in serAir, stored with an
// offset of 1024, with two corner pixels of padding per slice.
const (
	serAir     = -1000
	serDense   = 500
	serPadding = 4000
	serRows    = 12
	serCols    = 16
	serSlices  = 6
)

// serSeries is a synthetic series: what an import would store.
type serSeries struct {
	header volume.Manifest
	meta   map[string]string
	slices []volume.Slice
	value  func(slice, row, col int) uint16
}

// serCT is a calibrated CT of 0.5×0.5×2 mm voxels. The box takes up slices
// 1..4, rows 3..8 and columns 4..11: 4·6·8 voxels.
func serCT() *serSeries {
	c := &serSeries{
		header: volumeHeader(serRows, serCols),
		meta: map[string]string{
			metaKind: dicomKindSeries, dicomMetaStudyDate: "2025-01-10", dicomMetaModality: "CT", dicomMetaBurnedIn: "no",
			dicomMetaHasPixels: "true", dicomMetaCalibrated: "true", dicomMetaImportState: dicomImportComplete,
		},
		value: func(slice, row, col int) uint16 {
			switch {
			case row == 0 && col < 2:
				return serPadding
			case slice >= 1 && slice < 5 && row >= 3 && row < 9 && col >= 4 && col < 12:
				return serDense + 1024
			}
			return serAir + 1024
		},
	}
	c.header.PixelSpacing = &volume.PixelSpacing{Row: 0.5, Col: 0.5, Anatomical: true}
	c.header.PaddingValue = new(serPadding)
	c.header.FrameOfReferenceUid = "2.25.9"
	c.place(0, 2, 4, 6, 8, 10)
	return c
}

// serXray is one uncalibrated projection image, bright for low values.
func serXray() *serSeries {
	c := serCT()
	c.header.Modality, c.meta[dicomMetaModality] = "DX", "DX"
	c.header.PhotometricInterpretation = "MONOCHROME1"
	c.header.Geometry, c.header.PixelSpacing = nil, &volume.PixelSpacing{Row: 0.1, Col: 0.1}
	c.meta[dicomMetaCalibrated], c.meta[dicomMetaBurnedIn] = "false", "yes"
	c.slices = []volume.Slice{{SopHash: volume.SopHash("x-ray", 1), RescaleSlope: 1}}
	c.value = func(_, row, col int) uint16 { return uint16(100 * (row*serCols + col)) } // #nosec G115 -- small
	return c
}

// place puts slices at the given millimetres.
func (c *serSeries) place(positions ...float64) {
	c.slices = nil
	for i, z := range positions {
		c.slices = append(c.slices, volume.Slice{
			SopHash: volume.SopHash("synthetic", i), ImagePosition: volume.Vector{-4, -3, z}, RescaleSlope: 1, RescaleIntercept: -1024,
		})
	}
}

// store writes the series as an import does and returns its document ID.
func (c *serSeries) store(t testing.TB, s *Server, collection, key string) string {
	t.Helper()
	meta := map[string][]string{}
	for k, v := range c.meta {
		meta[k] = []string{v}
	}
	doc := addTestDoc(t, s, collection, key, dicomDocumentLang, "A series.", meta)
	c.storePixels(t, s, collection, doc.ID)
	return doc.ID
}

func (c *serSeries) storePixels(t testing.TB, s *Server, collection, docID string) {
	t.Helper()
	w, err := s.newVolumeWriter(collection, docID, c.header)
	if err != nil {
		t.Fatal(err)
	}
	values := make([]uint16, c.header.Rows*c.header.Cols)
	for i, slice := range c.slices {
		for at := range values {
			values[at] = c.value(i, at/c.header.Cols, at%c.header.Cols)
		}
		slice.Hounsfield = c.meta[dicomMetaCalibrated] == "true"
		if state := c.meta[dicomMetaBurnedIn]; state != dicomBurnedInUnknown {
			slice.BurnedIn = state
		}
		if err := w.writeSlice(slice, values); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
}

// serServer is a server with the module on and the synthetic CT in docs.
func serServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	serCT().store(t, s, "docs", serKey)
	return s
}

// serPrepareCT stores the synthetic CT for one call of the output schema test
// and lets the module be used without authentication.
func serPrepareCT(t *testing.T, s *Server) func() {
	allowed, features := s.Dicom.AllowNoAuth, s.Features
	s.Dicom.AllowNoAuth = true
	switchModules(t, s, FeatureDicom)
	serCT().store(t, s, "gold", serKey)
	return func() {
		s.Dicom.AllowNoAuth, s.Features = allowed, features
		if err := s.deleteDocumentInternal("gold", serKey, dicomDocumentLang); err != nil {
			t.Error(err)
		}
	}
}

// serWant requires a refusal with a status and a text, and no part of the key
// in it.
func serWant(t *testing.T, name string, err error, status int, text string) {
	t.Helper()
	detail := dicomErrorDetail(err)
	if detail["status"] != status || !strings.Contains(err.Error(), text) || strings.Contains(err.Error(), "2.25") {
		t.Errorf("%s: %v, want %d %q", name, err, status, text)
	}
}

func TestOpenDicomSeriesRefusesWhatCannotBeRead(t *testing.T) {
	s := dicomTestServer(t)
	for _, c := range []struct {
		name   string
		change func(*serSeries)
		status int
		text   string
	}{
		{"a study", func(c *serSeries) { c.meta[metaKind] = dicomKindStudy }, http.StatusNotFound, "no such series"},
		{"no kind", func(c *serSeries) { delete(c.meta, metaKind) }, http.StatusNotFound, "no such series"},
		{"unfinished", func(c *serSeries) { c.meta[dicomMetaImportState] = dicomImportPartial }, http.StatusConflict, "not finished"},
		{"metadata only", func(c *serSeries) { c.meta[dicomMetaHasPixels] = "false" }, http.StatusConflict, "no stored pixels"},
	} {
		series := serCT()
		c.change(series)
		series.store(t, s, "docs", serKey)
		_, err := s.openDicomSeries(t.Context(), "docs", serKey)
		serWant(t, c.name, err, c.status, c.text)
	}
	for _, at := range [][2]string{{"docs", "dicom/2.25.1/2.25.3"}, {"nothing", serKey}} {
		_, err := s.openDicomSeries(t.Context(), at[0], at[1])
		serWant(t, "unknown", err, http.StatusNotFound, "no such series")
	}

	docID := serCT().store(t, s, "docs", serKey)
	changeVolumeValue(t, s, volumeRef{"docs", docID}, volume.ManifestKey, nil)
	_, err := s.openDicomSeries(t.Context(), "docs", serKey)
	serWant(t, "no manifest", err, http.StatusConflict, "no stored pixels")
}

func TestOpenDicomSeriesHidesTheCauseOfAFailedRead(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.openDicomSeries(t.Context(), "docs", serKey); !errors.Is(err, errDicomDocumentRead) {
		t.Error(err)
	}
}

func TestOpenDicomSeriesRefusesHugeSlices(t *testing.T) {
	s := serServer(t)
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	const side = 8193
	bandRows, bands, err := volume.Plan(side, side)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.updateVolumeManifest(volumeRef{"docs", doc.ID}, func(m volume.Manifest, err error) (volume.Manifest, error) {
		m.Rows, m.Cols, m.BandRows = side, side, bandRows
		for i := range m.Slices {
			m.Slices[i].Bands, m.Slices[i].RawBytes, m.Slices[i].StoredBytes = bands, 2*side*side, 1<<20
		}
		m.Finalize()
		return m, err
	}); err != nil {
		t.Fatal(err)
	}
	_, err = s.openDicomSeries(t.Context(), "docs", serKey)
	serWant(t, "huge slices", err, http.StatusConflict, "more than 67108864 pixels")
}

// An import that finishes while a request reads makes it read again, once.
func TestReadDicomSeriesNoticesAnImport(t *testing.T) {
	s := serServer(t)
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	reimport := func(value uint16) {
		c := serCT()
		c.slices = c.slices[:1]
		c.value = func(int, int, int) uint16 { return value }
		c.storePixels(t, s, "docs", doc.ID)
	}
	read := func(ctx context.Context, changes int, result error) (int, error) {
		calls := 0
		err := s.readDicomSeries(ctx, "docs", serKey, func(d *dicomSeries) error {
			if calls++; calls <= changes {
				reimport(uint16(10*changes + calls)) // #nosec G115 -- small
			}
			return result
		})
		return calls, err
	}
	ctx := context.Background()
	if calls, err := read(ctx, 0, nil); calls != 1 || err != nil {
		t.Errorf("undisturbed: %d calls, %v", calls, err)
	}
	if calls, err := read(ctx, 1, nil); calls != 2 || err != nil {
		t.Errorf("one import: %d calls, %v", calls, err)
	}
	calls, err := read(ctx, 2, nil)
	if calls != 2 {
		t.Errorf("two imports: %d calls", calls)
	}
	serWant(t, "two imports", err, http.StatusConflict, "try again")
	if calls, err := read(ctx, 0, mesh.ErrOptions); calls != 1 || !errors.Is(err, mesh.ErrOptions) {
		t.Errorf("failed: %d calls, %v", calls, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if calls, err := read(cancelled, 1, nil); calls != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %d calls, %v", calls, err)
	}
	err = s.readDicomSeries(ctx, "docs", serKey, func(*dicomSeries) error {
		return s.deleteDocumentInternal("docs", serKey, dicomDocumentLang)
	})
	serWant(t, "deleted meanwhile", err, http.StatusNotFound, "no such series")
}

func TestDicomSeriesChecksTheWork(t *testing.T) {
	d := &dicomSeries{manifest: &volume.Manifest{Rows: 8192, Cols: 8192}}
	if err := d.checkWork(dicomRange{Start: 10, End: 18}); err != nil {
		t.Error(err)
	}
	serWant(t, "too many slices", d.checkWork(dicomRange{End: 9}), http.StatusBadRequest, "at most 8 slices")
}

func TestDicomSliceReader(t *testing.T) {
	s := dicomTestServer(t)
	c := serCT()
	c.header.Signed, c.header.PaddingValue = true, nil
	c.slices[1].RescaleSlope, c.slices[1].RescaleIntercept = 0.5, 0.2
	c.slices[2].RescaleSlope = 100
	c.value = func(_, row, col int) uint16 { return uint16(int16(col - 8)) } // #nosec G115 -- two's complement on purpose
	c.store(t, s, "docs", serKey)
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const size = serRows * serCols
	r := &dicomSliceReader{series: d, budget: 4 * size}
	dst := make([]int16, size)
	for index, want := range [][]int16{{-1032, -1031, -1025, -1024}, {-4, -3, 0, 0}, {-1824, -1724, -1124, -1024}, {-1032, -1031, -1025, -1024}} {
		if err := r.ReadSlice(ctx, index, dst); err != nil {
			t.Fatal(err)
		}
		if got := []int16{dst[0], dst[1], dst[7], dst[8]}; !slices.Equal(got, want) {
			t.Errorf("slice %d: %v, want %v", index, got, want)
		}
	}
	serWant(t, "over the budget", r.ReadSlice(ctx, 0, dst), http.StatusConflict, "too much work")
	r.budget = 4 * size
	if err := r.ReadSlice(ctx, serSlices, dst); !errors.Is(err, errVolumeSliceRange) {
		t.Errorf("beyond the series: %v", err)
	}
	r.rescale(1e6, 0)
	if r.table[1] != math.MaxInt16 || r.table[math.MaxUint16] != math.MinInt16 {
		t.Errorf("not limited: %d %d", r.table[1], r.table[math.MaxUint16])
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.ReadSlice(cancelled, 0, dst); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestDicomSeriesError(t *testing.T) {
	for cause, want := range map[error]int{
		errVolumeNotFound: http.StatusConflict, errVolumeIncomplete: http.StatusConflict,
		errVolumeCorrupt: http.StatusInternalServerError,
		errVolumeChanged: http.StatusConflict, errVolumeSliceRange: http.StatusBadRequest,
	} {
		if detail := dicomErrorDetail(dicomSeriesError(errors.Join(errors.New("slice 1"), cause))); detail["status"] != want {
			t.Errorf("%v: %v", cause, detail)
		}
	}
	for _, err := range []error{dicomSeriesError(dicom.ErrLimit), dicomPixelError("series[0]", dicom.ErrLimit), dicomEntryError("series[0]", dicom.ErrLimit)} {
		if err != dicom.ErrLimit {
			t.Error(err)
		}
	}
	serWant(t, "damage", dicomPixelError("series[0]", errVolumeCorrupt), http.StatusInternalServerError,
		"series[0]: the stored pixels of this series are damaged")
	serWant(t, "an import", dicomPixelError("series[0]", errVolumeChanged), http.StatusConflict,
		"series[0]: an import is changing this series: try again")
}
