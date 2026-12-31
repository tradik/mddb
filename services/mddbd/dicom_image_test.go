package main

import (
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/volume"
)

func serImage(t *testing.T, s *Server, query string) (*httptest.ResponseRecorder, *image.Gray) {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/image?collection=docs&key="+serKey+query, nil, nil)
	if rec.Code != http.StatusOK {
		return rec, nil
	}
	img, err := png.Decode(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	return rec, img.(*image.Gray)
}

func serHeaders(t *testing.T, name string, h http.Header, want map[string]string) {
	t.Helper()
	for header, value := range want {
		if got := h.Get(header); got != value {
			t.Errorf("%s: %s %q, want %q", name, header, got, value)
		}
	}
}

func TestDicomImageOfACT(t *testing.T) {
	s := serServer(t)
	rec, img := serImage(t, s, "&index=2")
	serHeaders(t, "defaults", rec.Header(), map[string]string{
		"X-Dicom-Index": "2", "X-Dicom-Slice-Count": "6", "X-Dicom-Rows": "12", "X-Dicom-Columns": "16", "X-Dicom-Window-Center": "40",
		"X-Dicom-Window-Width": "400", "X-Dicom-Unit": "HU", "X-Dicom-Slice-Position-Mm": "4", "X-Dicom-Burned-In": "no", "X-Dicom-Warning": "",
	})
	if img.Rect.Dx() != serCols || img.Rect.Dy() != serRows || img.GrayAt(5, 4).Y != 255 || img.GrayAt(3, 4).Y != 0 {
		t.Errorf("%v, box %v, outside %v", img.Rect, img.GrayAt(5, 4), img.GrayAt(3, 4))
	}
	// Half way up the window is mid grey.
	rec, img = serImage(t, s, "&index=2&center=500.5&width=1001")
	serHeaders(t, "a window", rec.Header(), map[string]string{"X-Dicom-Window-Center": "500.5", "X-Dicom-Window-Width": "1001"})
	if y := img.GrayAt(5, 4).Y; y != 128 {
		t.Errorf("gray %d", y)
	}

	c := serCT()
	c.header.Rows, c.header.Cols = 40, 20
	c.header.Window = &volume.Window{Center: -600, Width: 1500}
	c.meta[dicomMetaBurnedIn] = "unknown"
	c.store(t, s, "docs", serKey+"9")
	rec, img = serImage(t, s, "9&maxSize=16")
	serHeaders(t, "the window of the series", rec.Header(), map[string]string{
		"X-Dicom-Window-Center": "-600", "X-Dicom-Window-Width": "1500", "X-Dicom-Rows": "40", "X-Dicom-Slice-Position-Mm": "0",
		"X-Dicom-Burned-In": "unknown", "X-Dicom-Warning": dicomBurnedInUnknownWarning,
	})
	if img.Rect.Dx() != 8 || img.Rect.Dy() != 16 {
		t.Errorf("scaled to %v", img.Rect)
	}
}

func TestDicomImageOfAnXray(t *testing.T) {
	s := dicomTestServer(t)
	serXray().store(t, s, "docs", serKey)
	rec, img := serImage(t, s, "")
	serHeaders(t, "x-ray", rec.Header(), map[string]string{
		"X-Dicom-Unit": "", "X-Dicom-Slice-Count": "1", "X-Dicom-Burned-In": "yes", "X-Dicom-Warning": dicomBurnedInYesWarning,
		// From the 1st to the 99th percentile of 0, 100, … 19100.
		"X-Dicom-Window-Center": "9550.5", "X-Dicom-Window-Width": "18901",
	})
	if _, given := rec.Header()["X-Dicom-Slice-Position-Mm"]; given {
		t.Error("a projection image has no slice position")
	}
	if img.GrayAt(0, 0).Y != 255 || img.GrayAt(serCols-1, serRows-1).Y != 0 {
		t.Error("the inverse interpretation is ignored")
	}
}

func TestDicomImageRefusals(t *testing.T) {
	s := serServer(t)
	for _, c := range []struct {
		query  string
		status int
		text   string
	}{
		{"&index=6", http.StatusBadRequest, "no slice with this index"},
		{"0", http.StatusNotFound, "no such series"},
	} {
		if rec, _ := serImage(t, s, c.query); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.text) {
			t.Errorf("%s: %d %s", c.query, rec.Code, rec.Body.String())
		}
	}
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	suffix, err := volume.ChunkKey(serCT().slices[0].SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := volumeRef{"docs", doc.ID}
	changeVolumeValue(t, s, ref, suffix, nil)
	if rec, _ := serImage(t, s, ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "incomplete") {
		t.Errorf("a missing chunk: %d %s", rec.Code, rec.Body.String())
	}
	changeVolumeValue(t, s, ref, suffix, []byte("damaged"))
	if rec, _ := serImage(t, s, ""); rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "damaged") {
		t.Errorf("a damaged chunk: %d %s", rec.Code, rec.Body.String())
	}

	odd := serXray()
	odd.header.PhotometricInterpretation = "RGB"
	odd.store(t, s, "docs", serKey+"1")
	if rec, _ := serImage(t, s, "1"); rec.Code != http.StatusInternalServerError {
		t.Errorf("not grayscale: %d %s", rec.Code, rec.Body.String())
	}
	vast := serXray()
	vast.slices[0].RescaleSlope = 1e305
	vast.store(t, s, "docs", serKey+"2")
	if rec, _ := serImage(t, s, "2"); rec.Code != http.StatusInternalServerError {
		t.Errorf("no window for the values: %d %s", rec.Code, rec.Body.String())
	}
}

// The tool answers with the text about the image and the image itself, or with
// neither when the policy refuses it.
func TestDicomImageTool(t *testing.T) {
	s := serServer(t)
	alice := &JWTClaims{Username: "alice"}
	args := map[string]any{"collection": "docs", "key": serKey, "index": 3, "maxSize": 16}
	result := mcpCallAs(s, alice, "dicom_image", args)["result"].(map[string]any)
	content := result["content"].([]map[string]any)
	if len(content) != 2 || content[1]["type"] != "image" || content[1]["mimeType"] != "image/png" || !strings.Contains(content[0]["text"].(string), `"windowWidth":400`) {
		t.Errorf("%v", content)
	}
	marked := serCT()
	marked.meta[dicomMetaBurnedIn] = "yes"
	marked.store(t, s, "docs", serKey)
	result = mcpCallAs(s, alice, "dicom_image", args)["result"].(map[string]any)
	content = result["content"].([]map[string]any)
	if result["isError"] != true || len(content) != 1 || !strings.Contains(content[0]["text"].(string), dicomBurnedInEnv) {
		t.Errorf("marked as burned in: %v", result)
	}
	args["index"] = 99
	if result = mcpCallAs(s, alice, "dicom_image", args)["result"].(map[string]any); result["isError"] != true {
		t.Errorf("beyond the series: %v", result)
	}
}
