package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/mesh"
)

// testDicomImage is a small drawn slice with everything a source can say.
func testDicomImage(burnedIn string) *dicomImageResult {
	img := image.NewGray(image.Rect(0, 0, 4, 2))
	img.SetGray(1, 1, color.Gray{Y: 200})
	data, _ := encodeDicomPNG(img)
	return &dicomImageResult{Image: img, png: data, Info: dicomImageInfo{
		Key: "dicom/1/2", StudyDate: "2025-01-10", Modality: "CT", Index: 3, SliceCount: 9, Rows: 512, Columns: 256,
		WindowCenter: 40.5, WindowWidth: 400, Unit: "HU", SlicePositionMm: new(-12.25), BurnedIn: burnedIn,
	}}
}

func TestWriteDicomImage(t *testing.T) {
	s := &Server{Dicom: defaultDicomConfig()}
	rec := httptest.NewRecorder()
	if err := s.writeDicomImage(rec, testDicomImage("yes")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "X-Dicom-Index": "3", "X-Dicom-Slice-Count": "9",
		"X-Dicom-Rows": "512", "X-Dicom-Columns": "256", "X-Dicom-Window-Center": "40.5", "X-Dicom-Window-Width": "400",
		"X-Dicom-Unit": "HU", "X-Dicom-Slice-Position-Mm": "-12.25", "X-Dicom-Burned-In": "yes",
		"X-Dicom-Warning": dicomBurnedInYesWarning,
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for name := range rec.Header() {
		if strings.HasPrefix(name, "X-Dicom-") && !strings.Contains(rec.Header().Get("Access-Control-Expose-Headers"), name) {
			t.Errorf("%s is not exposed to other origins", name)
		}
	}
	if img, err := png.Decode(rec.Body); err != nil || img.Bounds().Dx() != 4 {
		t.Errorf("body: %v", err)
	}

	plain := testDicomImage("no")
	plain.Info.SlicePositionMm = nil
	rec = httptest.NewRecorder()
	if err := s.writeDicomImage(rec, plain); err != nil {
		t.Fatal(err)
	}
	if rec.Header()["X-Dicom-Warning"] != nil || rec.Header()["X-Dicom-Slice-Position-Mm"] != nil || rec.Header().Get("X-Dicom-Burned-In") != "no" {
		t.Errorf("nothing to warn about: %v", rec.Header())
	}
	if _, err := encodeDicomPNG(image.NewGray(image.Rect(0, 0, 0, 0))); err == nil {
		t.Error("an empty image was encoded")
	}
}

func TestWriteDicomSurface(t *testing.T) {
	surface := &dicomSurfaceResult{
		Mesh: mesh.Mesh{
			Positions: []float32{0, 0, 0, 10, 0, 0, 0, 10, 0}, Normals: []float32{0, 0, 1, 0, 0, 1, 0, 0, 1}, Indices: []uint32{0, 1, 2},
			BoundsMax: [3]float32{10, 10, 0},
		},
		Meta: mesh.Meta{IntervalMin: new(300), IntervalMax: new(3071), Report: &mesh.Report{Triangles: 1, Open: true}},
	}
	rec := httptest.NewRecorder()
	if err := writeDicomSurface(rec, surface); err != nil {
		t.Fatal(err)
	}
	got, meta, err := mesh.ReadGLB(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || len(got.Indices) != 3 || meta.Report == nil || !meta.Report.Open || rec.Header().Get("Content-Type") != "model/gltf-binary" {
		t.Errorf("%v %+v %v", err, meta, rec.Header())
	}
	if err := writeDicomSurface(brokenResponse{httptest.NewRecorder()}, surface); err != nil {
		t.Errorf("a client that went away: %v", err)
	}
	surface.Mesh.Indices = []uint32{0, 1, 7}
	if err := writeDicomSurface(httptest.NewRecorder(), surface); !errors.Is(err, mesh.ErrMalformed) {
		t.Errorf("a malformed mesh: %v", err)
	}
}
