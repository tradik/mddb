package main

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/volume"
)

// layBody is an asymmetric phantom in patient coordinates, in millimetres from
// the middle of a body of 160: a bright organ at the patient's right (-x) near
// the front (-y), a darker one at the left near the back, and a bright spot at
// the front of the upper half.
func layBody(at volume.Vector) uint16 {
	switch x, y, z := at[0], at[1], at[2]; {
	case x < -20 && x > -60 && y < -10 && y > -40:
		return 1524 // 500 HU
	case x > 30 && x < 60 && y > 20 && y < 50:
		return 1124 // 100 HU
	case math.Abs(x) < 10 && y < -50 && z > 0:
		return 1524
	}
	return 24 // -1000 HU
}

// laySide is the number of rows and columns.
const laySide = 16

// laySeries is the phantom scanned with the given directions of rows and
// columns: what the scanner stores, whatever way the patient lay.
func laySeries(row, col volume.Vector) *serSeries {
	normal := volume.Vector{row[1]*col[2] - row[2]*col[1], row[2]*col[0] - row[0]*col[2], row[0]*col[1] - row[1]*col[0]}
	place := func(slice, r, c float64) (at volume.Vector) {
		for i := range at {
			at[i] = 10 * ((c-7.5)*row[i] + (r-7.5)*col[i] + (slice-1.5)*normal[i])
		}
		return at
	}
	return dscSeries(func(c *serSeries) {
		c.header.Rows, c.header.Cols, c.header.PaddingValue = laySide, laySide, nil
		c.header.PixelSpacing = &volume.PixelSpacing{Row: 10, Col: 10, Anatomical: true}
		c.header.Geometry = &volume.Geometry{RowDirection: row, ColDirection: col, SliceNormal: normal}
		c.slices = nil
		for i := range 4 {
			c.slices = append(c.slices, volume.Slice{SopHash: volume.SopHash("body", i), ImagePosition: place(float64(i), 0, 0), RescaleSlope: 1, RescaleIntercept: -1024})
		}
		c.value = func(slice, r, col int) uint16 { return layBody(place(float64(slice), float64(r), float64(col))) }
	})
}

// layPicture turns a PNG into text, a character a pixel.
func layPicture(t *testing.T, raw []byte) string {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	gray := img.(*image.Gray)
	var b strings.Builder
	for i, v := range gray.Pix {
		b.WriteByte(".-#"[min(2, int(v)/100)])
		if (i+1)%gray.Stride == 0 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// However the patient lay, the model gets the same side of the body on the same
// side of the picture, and is told the order of the slices.
func TestDescribeShowsTheSameSide(t *testing.T) {
	s, m := dscServer(t)
	describe := func(name string, c *serSeries) (pictures []string, prompt, orientation string) {
		t.Helper()
		key := "dicom/2.25.1/" + name
		c.store(t, s, "docs", key)
		m.bodies = nil
		made := mskDecode[dicomDescribeResponse](t, dscCallKey(s, key, `,"window":{"center":0,"width":1000}`), http.StatusOK).Description
		if doc, err := s.loadDocByRef("docs", made.Key, dicomDocumentLang); err != nil || first(doc.Meta[dicomMetaOrientation]) != made.Orientation {
			t.Errorf("%s: %+v %v", name, doc, err)
		}
		texts, images := dscSent(t, m.bodies[0])
		for _, raw := range images {
			pictures = append(pictures, layPicture(t, raw))
		}
		return pictures, texts[1], made.Orientation
	}
	x, y, back, down := volume.Vector{1, 0, 0}, volume.Vector{0, 1, 0}, volume.Vector{-1, 0, 0}, volume.Vector{0, -1, 0}
	supine, prompt, orientation := describe("supine", laySeries(x, y))
	rows := strings.Split(supine[3], "\n")
	// The bright organ is left of the middle and above it, the darker one right
	// and below, the spot at the top.
	if orientation != "standard" || rows[5][2:6] != "####" || rows[5][8:] != "........" || rows[11][:8] != "........" || !strings.Contains(rows[11][8:], "-") || !strings.Contains(rows[0], "#") {
		t.Fatalf("%s\n%s", orientation, supine[3])
	}
	const up, headFirst, feetLast = "Anterior is at the top; the patient's right is on the left of each image. ", "from the feet to the head", "from the head to the feet"
	if !strings.Contains(prompt, up) || !strings.Contains(prompt, headFirst) {
		t.Errorf("supine: %s", prompt)
	}
	small := math.Sin(math.Pi / 36) // 5 degrees
	for name, c := range map[string]struct {
		row, col volume.Vector
		order    string
	}{
		"prone":            {back, down, headFirst},
		"feet-first":       {back, y, feetLast},
		"feet-first-prone": {x, down, feetLast},
		"on-the-side":      {y, back, headFirst},
		"on-other-side":    {down, back, feetLast},
	} {
		pictures, prompt, orientation := describe(name, laySeries(c.row, c.col))
		if c.order == feetLast {
			slices.Reverse(pictures)
		}
		if !slices.Equal(pictures, supine) || orientation != "standard" {
			t.Errorf("%s, %s:\n%s\nwant\n%s", name, orientation, strings.Join(pictures, "\n"), strings.Join(supine, "\n"))
		}
		if !strings.Contains(prompt, up) || !strings.Contains(prompt, c.order) {
			t.Errorf("%s: %s", name, prompt)
		}
	}
	tilted := laySeries(volume.Vector{math.Sqrt(1 - small*small), small, 0}, volume.Vector{-small, math.Sqrt(1 - small*small), 0})
	if _, prompt, orientation := describe("tilted", tilted); orientation != "standard" || !strings.Contains(prompt, up) {
		t.Errorf("5 degrees off: %s %s", orientation, prompt)
	}

	// Not known, or too far off: as stored, and the model must not name a side.
	half := math.Sqrt(0.5)
	flat := laySeries(back, down)
	flat.header.Geometry = nil
	for name, c := range map[string]*serSeries{"oblique": laySeries(volume.Vector{half, half, 0}, volume.Vector{-half, half, 0}), "unknown": flat} {
		pictures, prompt, orientation := describe(name, c)
		if orientation != "unknown" || !strings.Contains(prompt, "Do not name a side") || strings.Contains(prompt, "on the left of") {
			t.Errorf("%s: %s %s", name, orientation, prompt)
		}
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/image?collection=docs&key=dicom/2.25.1/"+name+"&index=0&center=0&width=1000", nil, nil)
		if layPicture(t, rec.Body.Bytes()) != pictures[0] {
			t.Errorf("%s: not as stored", name)
		}
	}
}

// Coronal and sagittal series have the head at the top.
func TestReadingLayoutOfOtherPlanes(t *testing.T) {
	x, y, z := volume.Vector{1, 0, 0}, volume.Vector{0, 1, 0}, volume.Vector{0, 0, 1}
	down := volume.Vector{0, 0, -1}
	for name, c := range map[string]struct {
		row, col, normal volume.Vector
		want             dicomReadingLayout
		text             string
	}{
		"coronal": {x, down, y, dicomReadingLayout{slices: dicomPatientAxis{patientBack, false}},
			"The head is at the top; the patient's right is on the left of each image. The images follow in order from the front to the back"},
		"coronal, turned": {z, x, y, dicomReadingLayout{transpose: true, flipY: true, slices: dicomPatientAxis{patientBack, false}}, "from the front to the back"},
		"sagittal": {y, down, volume.Vector{-1, 0, 0}, dicomReadingLayout{slices: dicomPatientAxis{patientLeft, true}},
			"The head is at the top; anterior is on the left of each image. The images follow in order from the patient's left to the patient's right"},
		"sagittal, head down": {y, z, x, dicomReadingLayout{flipY: true, slices: dicomPatientAxis{patientLeft, false}}, "from the patient's right to the patient's left"},
	} {
		got := readingLayout(&volume.Geometry{RowDirection: c.row, ColDirection: c.col, SliceNormal: c.normal})
		if got == nil || *got != c.want || !strings.Contains(got.sentence(), c.text) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Not square, and cut out of a larger picture.
	img := image.NewGray(image.Rect(0, 0, 4, 2))
	copy(img.Pix, []byte{0, 1, 2, 3, 0, 4, 5, 6})
	part := img.SubImage(image.Rect(1, 0, 4, 2)).(*image.Gray)
	out := (&dicomReadingLayout{transpose: true, flipY: true}).turn(part)
	if out.Bounds() != image.Rect(0, 0, 2, 3) || !bytes.Equal(out.Pix, []byte{3, 6, 2, 5, 1, 4}) {
		t.Errorf("%v %v", out.Bounds(), out.Pix)
	}
}
