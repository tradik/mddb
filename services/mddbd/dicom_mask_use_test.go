package main

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/mesh"
)

// s3StoreMask stores the voxels for which in is true as an imported mask.
func s3StoreMask(t *testing.T, s *Server, collection, series, label string, in func(slice, row, col int) bool) string {
	t.Helper()
	return s3StoreMaskAs(t, s, collection, series, &dicomNewMask{label: label, slug: dicomMaskSlug(label), method: dicomMaskImported}, in)
}

// s3StoreMaskAs does it for a mask that was made as n says.
func s3StoreMaskAs(t *testing.T, s *Server, collection, series string, n *dicomNewMask, in func(slice, row, col int) bool) string {
	t.Helper()
	err := s.readDicomSeries(t.Context(), collection, series, func(d *dicomSeries) error {
		n.mask = mskOf(t, dicomDims(d.manifest), in)
		return d.measureMask(t.Context(), n)
	})
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := s.storeDicomMask(t.Context(), collection, series, n)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// s3Sphere is a CT of 24 slices of 48×48 voxels, 0.5×0.5×1 mm, with nothing in
// it but air: what matters is the mask.
const s3Radius = 8.0 // mm

func s3Sphere(t *testing.T, s *Server) string {
	t.Helper()
	c := serCT()
	c.header.Rows, c.header.Cols, c.header.PaddingValue = 48, 48, nil
	positions := make([]float64, 24)
	for i := range positions {
		positions[i] = float64(i)
	}
	c.place(positions...)
	c.store(t, s, "docs", serKey)
	return s3StoreMask(t, s, "docs", serKey, "Ball", func(slice, row, col int) bool {
		z, y, x := float64(slice)-11.5, (float64(row)-23.5)/2, (float64(col)-23.5)/2
		return z*z+y*y+x*x <= s3Radius*s3Radius
	})
}

func TestDicomMeasureInsideAMask(t *testing.T) {
	s := serServer(t)
	key := mskStored(t, s, "docs", serKey, "Box")
	got := serMeasure(t, s, `,"mask":"`+key+`"`)
	if got.Voxels != mskBoxVoxels || got.Padding != 0 || got.Statistics.Min != serDense || got.Statistics.Percentiles.P50 != serDense || got.Slices != (dicomRange{0, serSlices}) {
		t.Errorf("%+v %+v", got, got.Statistics)
	}
	if last := got.Intervals[6]; last.Fraction != 1 || !mskNear(last.VolumeMm3, 96) || got.Intervals[0].Voxels != 0 {
		t.Errorf("%+v", got.Intervals)
	}
	if m := got.Mask; m == nil || m.Key != key || m.Label != "Box" || m.Method != dicomMaskGrown || m.VoxelCount != mskBoxVoxels || !mskNear(m.VolumeMm3, 96) || m.ReviewStatus != dicomReviewCandidate {
		t.Errorf("%+v", m)
	}
	// Only its part in the slices and the box, but the size of all of it.
	got = serMeasure(t, s, `,"mask":"`+key+`","slices":{"start":0,"end":3},"box":{"rows":{"start":4,"end":6},"columns":{"start":10,"end":16}}`)
	if got.Voxels != 2*2*2 || got.Mask.VoxelCount != mskBoxVoxels {
		t.Errorf("a part: %+v", got)
	}
	got = serMeasure(t, s, `,"mask":"`+key+`","slices":{"start":0,"end":1}`)
	if got.Voxels != 0 || got.Statistics != nil {
		t.Errorf("beside the mask: %+v", got)
	}

	// A slice between two parts of a mask holds nothing of it.
	parts := s3StoreMask(t, s, "docs", serKey, "Parts", func(slice, row, col int) bool { return slice%2 == 0 && row == 4 && col == 4 })
	if got = serMeasure(t, s, `,"mask":"`+parts+`"`); got.Voxels != (serSlices+1)/2 {
		t.Errorf("two parts: %+v", got)
	}

	// Padding inside a mask is counted, not measured; the unknown size of a
	// voxel leaves out the volume.
	c := serCT()
	c.header.PixelSpacing = nil
	s = dicomTestServer(t)
	c.store(t, s, "docs", serKey)
	corner := s3StoreMask(t, s, "docs", serKey, "Corner", func(slice, row, col int) bool { return slice == 0 && row == 0 && col < 5 })
	got = serMeasure(t, s, `,"mask":"`+corner+`"`)
	if got.Voxels != 3 || got.Padding != 2 || got.Mask.VoxelCount != 5 || got.Mask.VolumeMm3 != nil || got.Mask.Method != dicomMaskImported {
		t.Errorf("padding: %+v %+v", got, got.Mask)
	}
}

func TestDicomMaskOfAnotherOrAChangedSeries(t *testing.T) {
	s := serServer(t)
	key := mskStored(t, s, "docs", serKey, "Box")
	other := serKey + "9"
	serCT().store(t, s, "docs", other)
	refusals := func(series, mask string, status int, text string) {
		t.Helper()
		_, err := s.dicomMeasure(t.Context(), &dicomMeasureRequest{Collection: "docs", Key: series, Mask: mask})
		serWant(t, "measure", err, status, text)
		_, err = s.dicomImage(t.Context(), &dicomImageRequest{Collection: "docs", Key: series, Mask: mask, MaxSize: 64})
		serWant(t, "image", err, status, text)
		_, err = s.dicomSurface(t.Context(), &dicomSurfaceRequest{Collection: "docs", Key: series, Mask: mask, MaxTriangles: 10_000})
		serWant(t, "surface", err, status, text)
	}
	refusals(other, key, http.StatusBadRequest, "belongs to another series")
	refusals(serKey, serKey+"/masks/none", http.StatusNotFound, "no such mask")

	// A mask loaded before an import changed the series does not fit any more.
	mask, err := s.loadDicomMask(t.Context(), "docs", key)
	if err != nil {
		t.Fatal(err)
	}
	c := serCT()
	c.value = func(_, _, _ int) uint16 { return 1 }
	c.store(t, s, "docs", serKey)
	refusals(serKey, key, http.StatusConflict, "changed after this mask")
	series, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	_, err = series.measure(t.Context(), &dicomMeasureRequest{}, mask)
	serWant(t, "between: measure", err, http.StatusConflict, "changed after this mask")
	_, err = series.surface(t.Context(), &dicomSurfaceRequest{}, mask)
	serWant(t, "between: surface", err, http.StatusConflict, "changed after this mask")
	if _, err := series.maskedInstance(99, nil); err == nil {
		t.Error("a slice that is not there")
	}

	long := strings.Repeat("k", dicomMaxMaskKeyLength+1)
	for name, req := range map[string]interface{ validate() error }{
		"measure": &dicomMeasureRequest{Collection: "docs", Key: serKey, Mask: long},
		"image":   &dicomImageRequest{Collection: "docs", Key: serKey, Mask: long},
		"surface": &dicomSurfaceRequest{Collection: "docs", Key: serKey, Mask: long},
	} {
		serWant(t, name, req.validate(), http.StatusBadRequest, "mask is longer")
	}
}

// Without a mask the file is, byte for byte, the drawn slice.
func TestDicomImageWithoutAMaskIsUnchanged(t *testing.T) {
	s := serServer(t)
	mskStored(t, s, "docs", serKey, "Box")
	series, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	in, err := series.instance(2, dicomRange{End: serRows}, dicomRange{End: serCols})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := in.Render(dicom.RenderOptions{Window: &dicom.Window{Center: 40, Width: 400}, MaxEdge: 1024})
	if err != nil {
		t.Fatal(err)
	}
	want, err := encodeDicomPNG(drawn)
	if err != nil {
		t.Fatal(err)
	}
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/image?collection=docs&index=2&key="+serKey, nil, nil)
	if !bytes.Equal(rec.Body.Bytes(), want) || rec.Header()["X-Dicom-Mask"] != nil {
		t.Errorf("%d, %d bytes, want %d: %v", rec.Code, rec.Body.Len(), len(want), rec.Header())
	}
}

func TestDicomImageWithAnOutline(t *testing.T) {
	s := serServer(t)
	mask := "&mask=" + url.QueryEscape(mskStored(t, s, "docs", serKey, "Box"))
	rec, img := serImage(t, s, "&index=2"+mask)
	if rec.Header().Get("X-Dicom-Mask") != dicomMaskOutline {
		t.Fatalf("%v", rec.Header())
	}
	// The box is rows 3..8 and columns 4..11: a white line on its outermost
	// voxels with black inside of it, where the box is white, and outside.
	for at, want := range map[[2]int]uint8{{4, 3}: 255, {11, 8}: 255, {7, 3}: 255, {5, 4}: 0, {10, 7}: 0, {7, 5}: 255, {3, 5}: 0} {
		if got := img.GrayAt(at[0], at[1]).Y; got != want {
			t.Errorf("pixel %v: %d, want %d", at, got, want)
		}
	}
	_, plain := serImage(t, s, "&index=0")
	rec, img = serImage(t, s, "&index=0"+mask)
	if rec.Header().Get("X-Dicom-Mask") != dicomMaskNone || !slices.Equal(img.Pix, plain.Pix) {
		t.Errorf("a slice beside the mask: %v", rec.Header())
	}
}

// The line follows the picture when that is made smaller, and is seen on
// bright and on dark ground.
func TestDicomOutlineIsScaled(t *testing.T) {
	s := dicomTestServer(t)
	mask := "&index=11&maxSize=16&mask=" + url.QueryEscape(s3Sphere(t, s))
	for name, window := range map[string]string{"dark": "&center=1000&width=10", "bright": "&center=-3000&width=10"} {
		_, img := serImage(t, s, mask+window)
		if img.Rect.Dx() != 16 {
			t.Fatalf("%v", img.Rect)
		}
		// The circle of radius 16 around 23.5 spans columns 8..39: 2..13 of 16.
		for _, x := range []int{2, 13} {
			if img.GrayAt(x, 7).Y != 255 || img.GrayAt(x-1, 7).Y != 0 || img.GrayAt(x+1, 7).Y != 0 {
				t.Errorf("%s: around %d: %v", name, x, img.Pix[7*16:8*16])
			}
		}
	}
}

func TestDicomSurfaceOfAMask(t *testing.T) {
	s := dicomTestServer(t)
	key := s3Sphere(t, s)
	query := "&mask=" + url.QueryEscape(key)
	m, meta := serGLB(t, s, query+"&huMin=5&huMax=1") // the interval is not used
	r := meta.Report
	if meta.IntervalMin != nil || meta.IntervalMax != nil || meta.MaskKey != key || meta.MaskLabel != "Ball" || meta.SeriesKey != serKey {
		t.Errorf("%+v", meta)
	}
	if r.Open || r.InPlaneFactor != 1 || r.SliceFactor != 1 {
		t.Errorf("%+v", r)
	}
	// The centre is at voxel 23.5, 23.5, 11.5 from the origin (-4, -3, 0).
	for i, centre := range [3]float64{-4 + 11.75, -3 + 11.75, 11.5} {
		voxel := [3]float64{0.5, 0.5, 1}[i]
		if low, high := float64(m.BoundsMin[i]), float64(m.BoundsMax[i]); math.Abs(low-centre+s3Radius) > voxel || math.Abs(high-centre-s3Radius) > voxel {
			t.Errorf("axis %d: %g to %g around %g", i, low, high, centre)
		}
	}
	if ball := 4 * math.Pi / 3 * s3Radius * s3Radius * s3Radius; math.Abs(r.MeshVolumeMm3-ball) > ball*0.03 || math.Abs(r.VoxelVolumeMm3-ball) > ball*0.03 {
		t.Errorf("%g and %g mm³, want about %g", r.MeshVolumeMm3, r.VoxelVolumeMm3, ball)
	}
	if edges := s3OpenEdges(m); edges != 0 {
		t.Errorf("%d edges belong to one triangle", edges)
	}

	if _, meta = serGLB(t, s, query+"&box=0,12,0,48,0,48"); !meta.Report.Open || meta.Report.Voxels*2 != r.Voxels {
		t.Errorf("half of it: %+v", meta.Report)
	}
	if m, _ = serGLB(t, s, query+"&box=0,2,0,48,0,48"); len(m.Indices) != 0 {
		t.Errorf("beside it: %d", len(m.Indices))
	}
	if rec := serSurface(s, query+"&box=0,99,0,48,0,48"); rec.Code != http.StatusBadRequest {
		t.Errorf("a box outside: %d", rec.Code)
	}
}

// s3OpenEdges counts the edges that are not shared by two triangles.
func s3OpenEdges(m mesh.Mesh) int {
	uses := map[[2]uint32]int{}
	for i := 0; i < len(m.Indices); i += 3 {
		for j := range 3 {
			a, b := m.Indices[i+j], m.Indices[i+(j+1)%3]
			uses[[2]uint32{min(a, b), max(a, b)}]++
		}
	}
	open := 0
	for _, n := range uses {
		if n%2 != 0 {
			open++
		}
	}
	return open
}

// A structure that is thin next to the image keeps its shape: only the box
// around it is sampled. One wider than the limit is averaged, and still has
// nearly its volume.
func TestDicomSurfaceOfAThinAndAWideMask(t *testing.T) {
	s := dicomTestServer(t)
	c := serCT()
	c.header.Rows, c.header.Cols, c.header.PaddingValue = 16, 1100, nil
	c.store(t, s, "docs", serKey)
	thin := s3StoreMask(t, s, "docs", serKey, "Thin", func(slice, row, col int) bool { return slice > 0 && slice < 5 && row == 7 && col > 500 && col < 560 })
	wide := s3StoreMask(t, s, "docs", serKey, "Wide", func(slice, row, col int) bool {
		return slice > 0 && slice < 5 && row > 3 && row < 12 && col > 100 && col < 1000
	})
	if _, meta := serGLB(t, s, "&mask="+url.QueryEscape(thin)); meta.Report.InPlaneFactor != 1 || meta.Report.Triangles == 0 {
		t.Errorf("thin: %+v", meta.Report)
	}
	_, meta := serGLB(t, s, "&mask="+url.QueryEscape(wide))
	if r := meta.Report; r.InPlaneFactor != 2 || math.Abs(r.MeshVolumeMm3-r.VoxelVolumeMm3) > r.VoxelVolumeMm3*0.1 {
		t.Errorf("wide: %+v", r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (maskSlices{}).ReadSlice(ctx, 0, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}
