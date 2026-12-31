package main

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/mesh"
)

func serSurface(s *Server, query string) *httptest.ResponseRecorder {
	return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/surface?collection=docs&key="+serKey+query, nil, nil)
}

func serGLB(t *testing.T, s *Server, query string) (mesh.Mesh, mesh.Meta) {
	t.Helper()
	rec := serSurface(s, query)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "model/gltf-binary" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	m, meta, err := mesh.ReadGLB(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return m, meta
}

func TestDicomSurfaceOfACT(t *testing.T) {
	s := serServer(t)
	m, meta := serGLB(t, s, "&huMin=300&huMax=3071")
	r := meta.Report
	if *meta.IntervalMin != 300 || *meta.IntervalMax != 3071 || meta.SeriesKey != serKey || meta.StudyDate != "2025-01-10" || meta.FrameOfReferenceUID != "2.25.9" {
		t.Errorf("%+v", meta)
	}
	if r.Voxels != 4*6*8 || !serNear(r.VoxelVolumeMm3, 4*6*8*0.5) || r.Open || r.TriangleLimitActed || r.Triangles == 0 || len(r.Gaps) != 0 {
		t.Errorf("%+v", r)
	}
	// The box starts beside the origin (-4, -3, 0) at column 4, row 3, slice 1.
	for i, want := range [3]float64{-2, -1.5, 2} {
		if low := float64(m.BoundsMin[i]); math.Abs(low-want) > 1 {
			t.Errorf("axis %d starts at %g, want about %g", i, low, want)
		}
	}
	if _, meta = serGLB(t, s, "&huMin=300&huMax=3071&box=2,4,0,12,0,16"); !meta.Report.Open || meta.Report.Voxels != 2*6*8 {
		t.Errorf("a part: %+v", meta.Report)
	}
	if m, meta = serGLB(t, s, "&huMin=2000&huMax=3071"); len(m.Indices) != 0 || meta.Report.Voxels != 0 {
		t.Errorf("nothing in the interval: %+v", meta.Report)
	}
}

// Padding is not image data: the pixels in the corner are never enclosed.
func TestDicomOutside(t *testing.T) {
	for _, c := range []struct{ low, high, want int }{{300, 3071, 299}, {math.MinInt16, -500, -499}} {
		if got := dicomOutside(c.low, c.high); got == nil || int(*got) != c.want {
			t.Errorf("%d..%d: %v", c.low, c.high, got)
		}
	}
	if got := dicomOutside(math.MinInt16, math.MaxInt16); got != nil {
		t.Errorf("every value: %d", *got)
	}
}

// A missing slice is never bridged, also when most distances are large.
func TestDicomSurfaceKeepsGapsOpen(t *testing.T) {
	s := dicomTestServer(t)
	const query = "&huMin=300&huMax=3071"
	for name, positions := range map[string][]float64{
		"one slice missing": {0, 2, 4, 8, 10, 12}, "a step of exactly 1.5": {0, 2, 4, 7, 9, 11}, "uneven steps": {0, 2, 4, 6, 9.2, 12, 14.8},
	} {
		c := serCT()
		c.place(positions...)
		c.store(t, s, "docs", serKey)
		_, meta := serGLB(t, s, query)
		if gaps := meta.Report.Gaps; len(gaps) != 1 || !gaps[0].Cut || !meta.Report.Open {
			t.Errorf("%s: %+v", name, meta.Report)
		}
		if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
			t.Fatal(err)
		}
	}
	c := serCT()
	c.place(0, 2, 10)
	c.store(t, s, "docs", serKey)
	if rec := serSurface(s, query); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "slices are missing") {
		t.Errorf("mostly gaps: %d %.200q", rec.Code, rec.Body.String())
	}
}

func TestDicomSurfaceRefusesASeriesWithoutAPlace(t *testing.T) {
	s := dicomTestServer(t)
	for _, c := range []struct {
		text   string
		change func(*serSeries)
	}{
		{"not calibrated", func(c *serSeries) { c.meta[dicomMetaCalibrated] = "false" }},
		{"place of its pixels", func(c *serSeries) { c.header.Geometry = nil }},
		{"place of its pixels", func(c *serSeries) { c.header.PixelSpacing = nil }},
		{"place of its pixels", func(c *serSeries) { c.header.PixelSpacing.Anatomical = false }},
		{"fewer than two slices", func(c *serSeries) { c.place(3) }},
		{"tilted", func(c *serSeries) {
			for i := range c.slices {
				c.slices[i].ImagePosition[1] += 0.06 * float64(i)
			}
		}},
		{"do not form a volume", func(c *serSeries) { c.place(0, 2, 2, 4, 6, 8) }},
	} {
		series := serCT()
		c.change(series)
		series.store(t, s, "docs", serKey)
		rec := serSurface(s, "&huMin=300&huMax=3071")
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), c.text) || strings.Contains(rec.Body.String(), "2.25") {
			t.Errorf("%s: %d %.200q", c.text, rec.Code, rec.Body.String())
		}
		if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDicomSurfaceRefusals(t *testing.T) {
	s := serServer(t)
	for box, text := range map[string]string{
		"0,7,0,12,0,16": "box slices must satisfy 0 \\u003c= start \\u003c end \\u003c= 6",
		"0,6,0,13,0,16": "box rows must satisfy 0 \\u003c= start \\u003c end \\u003c= 12",
		"0,6,0,12,0,17": "box columns must satisfy 0 \\u003c= start \\u003c end \\u003c= 16",
	} {
		if rec := serSurface(s, "&huMin=300&huMax=3071&box="+box); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), text) {
			t.Errorf("%s: %d %s, want %s", box, rec.Code, rec.Body.String(), text)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := &dicomSurfaceRequest{Collection: "docs", Key: serKey, HuMin: new(300), HuMax: new(3071), MaxTriangles: mesh.DefaultMaxTriangles}
	if res, err := s.dicomSurface(ctx, req); res != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	series, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := series.surface(ctx, req, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("the build does not stop: %v", err)
	}
}

// Every gap closes the surface, so many of them need many triangles however
// coarse the samples are.
func TestDicomSurfaceOfTooManyTriangles(t *testing.T) {
	s := dicomTestServer(t)
	c := serCT()
	c.header.Rows, c.header.Cols = 2, 2
	var positions []float64
	for pair := range 200 {
		positions = append(positions, 3*float64(pair), 3*float64(pair)+1)
	}
	c.place(positions...)
	c.value = func(int, int, int) uint16 { return serDense + 1024 }
	c.store(t, s, "docs", serKey)
	rec := serSurface(s, "&huMin=300&huMax=3071&maxTriangles=1000")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "more than 1000 triangles") {
		t.Errorf("%d %.200q", rec.Code, rec.Body.String())
	}
}
