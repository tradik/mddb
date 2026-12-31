package main

import (
	"errors"
	"image"
	"math"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/volume"
)

// An image through all slices is as burned in as the worst of them.
func TestDicomPlaneTool(t *testing.T) {
	s := plnServer(t, serCT())
	args := map[string]any{"collection": "docs", "key": serKey, "plane": dicomSagittal, "index": 15}
	call := func() (bool, string) {
		result := mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_image", args)["result"].(map[string]any)
		return result["isError"] == true, result["content"].([]map[string]any)[0]["text"].(string)
	}
	if failed, text := call(); failed || !strings.Contains(text, `"plane":"sagittal","index":15,"indexCount":16`) || !strings.Contains(text, `"voxelStepY":[0,0,-0.25]`) {
		t.Errorf("%v %s", failed, text)
	}
	marked := serCT()
	marked.slices[4].BurnedIn = volume.StatedYes
	marked.meta[dicomMetaBurnedIn] = "unknown"
	marked.store(t, s, "docs", serKey)
	if failed, text := call(); !failed || !strings.Contains(text, dicomBurnedInEnv) {
		t.Errorf("one slice is marked: %v %s", failed, text)
	}
	args["plane"] = "coronal"
	args["index"] = 12
	if failed, _ := call(); !failed {
		t.Error("beyond the rows")
	}
}

func TestDicomPlaneWithAnOutline(t *testing.T) {
	s := plnServer(t, serCT())
	// Slices 1..4, rows 3..8 and columns 4..11, as the box.
	mask := "&mask=" + mskStored(t, s, "docs", serKey, "Box")
	at := func(query string, want map[image.Point]uint8) {
		t.Helper()
		rec, img := serImage(t, s, query+mask)
		if rec.Header().Get("X-Dicom-Mask") != dicomMaskOutline {
			t.Fatalf("%s: %d %v", query, rec.Code, rec.Header())
		}
		for p, tone := range want {
			if got := img.GrayAt(p.X, p.Y).Y; got != tone {
				t.Errorf("%s: %v is %d, want %d", query, p, got, tone)
			}
		}
	}
	at("&plane=coronal&index=5", map[image.Point]uint8{{4, 4}: 255, {11, 19}: 255, {7, 4}: 255, {7, 3}: 0, {7, 5}: 0, {3, 10}: 0, {7, 20}: 0})
	at("&plane=sagittal&index=6", map[image.Point]uint8{{3, 4}: 255, {8, 19}: 255, {5, 5}: 0, {2, 10}: 0, {9, 10}: 0})
	at("&plane=sagittal&index=6&maxSize=16", map[image.Point]uint8{{2, 3}: 255, {5, 12}: 255, {1, 6}: 0, {6, 6}: 0})

	_, plain := serImage(t, s, "&plane=coronal&index=0")
	rec, img := serImage(t, s, "&plane=coronal&index=0"+mask)
	if rec.Header().Get("X-Dicom-Mask") != dicomMaskNone || string(img.Pix) != string(plain.Pix) {
		t.Errorf("beside the mask: %v", rec.Header())
	}
	serCT().store(t, s, "docs", serKey+"1")
	if rec, _ := serImage(t, s, "1&plane=coronal"+mask); rec.Code != http.StatusBadRequest {
		t.Errorf("a mask of another series: %d", rec.Code)
	}
	changed := serCT()
	changed.place(0, 2, 4, 6, 8, 10, 12)
	changed.store(t, s, "docs", serKey)
	if rec, _ := serImage(t, s, "&plane=coronal"+mask); rec.Code != http.StatusConflict {
		t.Errorf("a mask of an earlier state: %d", rec.Code)
	}
}

// For a patient lying on the side the planes follow the other stored axis, and
// so do the count, the headers and the mask.
func TestDicomPlaneOfAPatientOnTheSide(t *testing.T) {
	c := serCT()
	c.header.Geometry.RowDirection, c.header.Geometry.ColDirection = volume.Vector{0, 1, 0}, volume.Vector{-1, 0, 0}
	s := plnServer(t, c)
	mask := "&mask=" + mskStored(t, s, "docs", serKey, "Box")
	rec, img := serImage(t, s, "&plane=coronal&index=6"+mask)
	serHeaders(t, "coronal", rec.Header(), map[string]string{
		"X-Dicom-Plane": "coronal", "X-Dicom-Index-Count": "16", "X-Dicom-Mask": dicomMaskOutline,
		"X-Dicom-Voxel-Origin": "6,0,5.375", "X-Dicom-Voxel-Step-X": "0,1,0", "X-Dicom-Voxel-Step-Y": "0,0,-0.25",
	})
	if img.Rect.Size() != image.Pt(12, 24) || img.GrayAt(3, 4).Y != 255 || img.GrayAt(8, 19).Y != 255 || img.GrayAt(2, 10).Y != 0 {
		t.Errorf("%v", img)
	}
	rec, _ = serImage(t, s, "&plane=sagittal&index=5")
	serHeaders(t, "sagittal", rec.Header(), map[string]string{
		"X-Dicom-Index-Count": "12", "X-Dicom-Voxel-Origin": "0,5,5.375", "X-Dicom-Voxel-Step-X": "1,0,0",
	})
	if rec, _ = serImage(t, s, "&plane=sagittal&index=12"); rec.Code != http.StatusBadRequest {
		t.Errorf("beyond the rows: %d", rec.Code)
	}
}

func TestDicomCovered(t *testing.T) {
	for _, c := range []struct {
		place, step float64
		first, end  int
	}{{-0.4, 0.2, 0, 1}, {3.4, -0.2, 3, 4}, {9.4, 0.2, 9, 10}, {0.5, 2, 0, 2}, {2.5, -2, 2, 4}, {9.9, 3, 9, 10}} {
		if first, end := dicomCovered(c.place, c.step, 10); first != c.first || end != c.end {
			t.Errorf("%v by %v: %d to %d", c.place, c.step, first, end)
		}
	}
}

// What cannot be drawn is refused as for a stored slice.
func TestDicomPlaneThatCannotBeDrawn(t *testing.T) {
	c := plnSeries(func(c *serSeries) { c.header.PhotometricInterpretation = "RGB" })
	s := plnServer(t, c)
	if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	plnSeries(func(c *serSeries) { // no window for values like these
		c.meta[dicomMetaCalibrated] = "false"
		for i := range c.slices {
			c.slices[i].RescaleSlope = 1e305
		}
	}).store(t, s, "docs", serKey+"1")
	if rec, _ := serImage(t, s, "1&plane=coronal"); rec.Code != http.StatusInternalServerError {
		t.Errorf("no window: %d %s", rec.Code, rec.Body)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	// An import came after the mask was loaded.
	if _, err := d.sliceImage(&dicomImageRequest{}, &dicomMask{}); !errors.Is(err, errDicomMaskStale) {
		t.Errorf("a slice with the mask of other slices: %v", err)
	}
	if _, err := d.planeImage(t.Context(), &dicomImageRequest{Plane: dicomCoronal}, &dicomMask{}); !errors.Is(err, errDicomMaskStale) {
		t.Errorf("a plane with the mask of other slices: %v", err)
	}
	d.manifest.Rows = 1 << 24
	if _, _, err := d.volume(t.Context()); err == nil || dicomErrorStatus(err) != http.StatusConflict {
		t.Errorf("too large: %v", err)
	}
}

// BenchmarkDicomPlane draws images of a series of 512×512×600 as scrolling
// does; "first" includes decoding it.
func BenchmarkDicomPlane(b *testing.B) {
	c := plnSeries(func(c *serSeries) {
		c.header.Rows, c.header.Cols = 512, 512
		positions := make([]float64, 600)
		for i := range positions {
			positions[i] = float64(i) * 0.8
		}
		c.place(positions...)
		c.value = func(slice, row, col int) uint16 {
			return uint16(1000 + 400*math.Sin(float64(row+slice)/40) + float64(row*col*slice%23)) // #nosec G115 -- small
		}
	})
	s, cleanup := newHandlerTestServer(b)
	defer cleanup()
	c.store(b, s, "docs", serKey)
	defer dicomVolumes.forget("")
	draw := func(b *testing.B, plane string, index int) {
		req := &dicomImageRequest{Collection: "docs", Key: serKey, Plane: plane, Index: index, MaxSize: 1024}
		if _, err := s.dicomImagePNG(b.Context(), req); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("first", func(b *testing.B) {
		for b.Loop() {
			dicomVolumes.forget("")
			draw(b, dicomCoronal, 256)
		}
	})
	for _, plane := range []string{dicomCoronal, dicomSagittal} {
		b.Run(plane, func(b *testing.B) {
			for i := 0; b.Loop(); i++ {
				draw(b, plane, i%512)
			}
		})
	}

}
