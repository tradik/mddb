package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/internal/volume"
)

// The whole of what leaves the server, word for word. A change here is a change
// of what a provider learns about a person.
func TestDescribeSendsNothingElse(t *testing.T) {
	s, m := dscServer(t)
	made := dscMade(t, s, `,"slices":[4,1],"language":"pl","focus":" the\n box\u0000 ","window":{"center":100,"width":2000}`)
	if len(m.bodies) != 1 {
		t.Fatalf("%d requests", len(m.bodies))
	}
	noneOf(t, "the request", m.bodies[0], dscSecrets...)
	texts, images := dscSent(t, m.bodies[0])
	want := []string{dicomDescribeRules,
		"Modality: CT\nBody part: ABDOMEN\nDistance between neighbouring slices: 2 mm\n" +
			"Write in the language with this BCP 47 tag: pl\nThe reader asks for attention to: the box\n" +
			"Anterior is at the top; the patient's right is on the left of each image. " +
			"The images follow in order from the feet to the head, each after its slice number.",
		"Slice 2:", "Slice 5:"}
	if !slices.Equal(texts, want) || len(images) != 2 {
		t.Errorf("%d images with\n%q\nwant\n%q", len(images), texts, want)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m.bodies[0]), &fields); err != nil || len(fields) != 2 {
		t.Errorf("fields of the request: %v %v", fields, err)
	}
	for name, values := range m.header {
		noneOf(t, "header "+name, strings.Join(values, " "), dscSecrets...)
	}
	if m.header.Get("Authorization") != "Bearer describe-key" {
		t.Error("the key is missing")
	}
	for _, picture := range images {
		dscOnlyPixels(t, picture)
	}
	// The picture is what GET /v1/dicom/image shows for this window.
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/image?collection=docs&key="+serKey+"&index=1&center=100&width=2000", nil, nil)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), images[0]) {
		t.Errorf("another picture than the image endpoint gives: %d", rec.Code)
	}
	if made.Window != (dicomWindowAnswer{100, 2000}) || !slices.Equal(made.SliceIndexes, []int{1, 4}) {
		t.Errorf("%+v", made)
	}
}

// What the source does not state is left out, not sent as empty.
func TestDescribeSendsWhatIsKnown(t *testing.T) {
	s, m := dscServer(t)
	dscSeries(func(c *serSeries) {
		c.header.Geometry = nil
		c.meta[dicomMetaBodyPart] = "Mr. Phantom, ward 3" // nobody checks an edited one
	}).store(t, s, "docs", "dicom/2.25.1/2.25.7")
	if rec := dscCallKey(s, "dicom/2.25.1/2.25.7", `,"count":1`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	texts, images := dscSent(t, m.bodies[0])
	if want := "Modality: CT\nWrite in the language with this BCP 47 tag: en\n" + (*dicomReadingLayout)(nil).sentence() + ", each after its slice number."; texts[1] != want || len(images) != 1 {
		t.Errorf("%q", texts)
	}
}

// Images are made smaller than a provider needs to recognise fine print, and
// hold nothing but pixels.
func TestDescribeSendsSmallImages(t *testing.T) {
	s, m := dscServer(t)
	dscSeries(func(c *serSeries) { c.header.Rows, c.header.Cols = 700, 1400 }).store(t, s, "docs", "dicom/2.25.1/2.25.7")
	rec := dscCallKey(s, "dicom/2.25.1/2.25.7", `,"count":2`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	_, images := dscSent(t, m.bodies[0])
	for _, picture := range images {
		if size := dscOnlyPixels(t, picture).Bounds().Size(); size != (image.Point{X: 512, Y: 256}) {
			t.Errorf("size %v", size)
		}
	}
}

// dscOnlyPixels requires a grayscale PNG of the header, the pixels and the end,
// without any other chunk.
func dscOnlyPixels(t *testing.T, picture []byte) image.Image {
	t.Helper()
	var chunks []string
	for at := 8; at < len(picture); {
		chunks = append(chunks, string(picture[at+4:at+8]))
		at += 12 + int(binary.BigEndian.Uint32(picture[at:]))
	}
	if chunks = slices.Compact(chunks); !slices.Equal(chunks, []string{"IHDR", "IDAT", "IEND"}) {
		t.Errorf("chunks %v", chunks)
	}
	img, err := png.Decode(bytes.NewReader(picture))
	if _, gray := img.(*image.Gray); err != nil || !gray {
		t.Fatalf("%T %v", img, err)
	}
	return img
}

func TestSpreadSlices(t *testing.T) {
	for _, c := range []struct {
		within dicomRange
		count  int
		want   []int
	}{
		{dicomRange{0, 100}, 4, []int{12, 37, 62, 87}}, {dicomRange{0, 7}, 1, []int{3}}, {dicomRange{10, 13}, 8, []int{10, 11, 12}},
		{dicomRange{5, 9}, 4, []int{5, 6, 7, 8}}, {dicomRange{0, volume.MaxSlices}, 2, []int{volume.MaxSlices / 4, volume.MaxSlices * 3 / 4}},
	} {
		if got := spreadSlices(c.within, c.count); !slices.Equal(got, c.want) {
			t.Errorf("%v in %d: %v, want %v", c.within, c.count, got, c.want)
		}
	}
}

// With a mask the images are those it reaches; it is not drawn or named.
func TestDescribeWithinAMask(t *testing.T) {
	s, m := dscServer(t)
	mask := mskSegment(t, s, mskBox)
	if made := dscMade(t, s, `,"mask":"`+mask.Key+`"`); !slices.Equal(made.SliceIndexes, []int{1, 2, 3, 4}) {
		t.Errorf("%v", made.SliceIndexes)
	}
	noneOf(t, "the request", m.bodies[0], append(dscSecrets, "Box", "mask")...)
	dscMade(t, s, `,"slices":[1,2,3,4]`)
	_, with := dscSent(t, m.bodies[0])
	_, without := dscSent(t, m.bodies[1])
	if !slices.EqualFunc(with, without, bytes.Equal) {
		t.Error("the mask changes the pictures")
	}
}

// Nothing is sent of a series that cannot be read or drawn as a whole.
func TestDescribeDrawsAllOrNothing(t *testing.T) {
	s, m := dscServer(t)
	draw := func(ctx context.Context, width float64) error {
		return s.readDicomSeries(t.Context(), "docs", serKey, func(d *dicomSeries) error {
			return (&dicomOutgoing{indexes: []int{0, 1}}).draw(ctx, d, &dicomImageRequest{Center: new(1.0), Width: &width})
		})
	}
	if err := draw(t.Context(), 1); err != nil {
		t.Error(err)
	}
	if draw(t.Context(), 0) == nil {
		t.Error("a window of no width")
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := draw(gone, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("the client left: %v", err)
	}
	// Slice 3 is drawn first, for its window.
	for _, damaged := range []int{0, 3} {
		key := fmt.Sprintf("dicom/2.25.1/damaged-%d", damaged)
		c := dscSeries(nil)
		docID := c.store(t, s, "docs", key)
		suffix, err := volume.ChunkKey(c.slices[damaged].SopHash, 0)
		if err != nil {
			t.Fatal(err)
		}
		changeVolumeValue(t, s, volumeRef{"docs", docID}, suffix, []byte("damaged"))
		dscRefused(t, key, m, dscCallKey(s, key, ""), http.StatusInternalServerError, "", "damaged")
	}
}
