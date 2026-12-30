package dicom

import (
	"errors"
	"image"
	"math"
	"runtime"
	"testing"
)

func mustRender(t testing.TB, in *Instance, opts RenderOptions) *image.Gray {
	t.Helper()
	img, err := in.Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// xray is a 12-bit projection image with the given stored values in one row.
func xray(photometric string, values ...int) dataset {
	return picture{rows: 1, columns: len(values), allocated: 16, stored: 12, photometric: photometric}.
		fields(identified("CR"), words(explicitLE, values...))
}

func TestRenderWindow(t *testing.T) {
	// HU is 2v - 1000 here, so stored 500 is 0 HU.
	d := picture{rows: 1, columns: 5, allocated: 16, stored: 16, photometric: "MONOCHROME2"}.
		fields(ctSlice(explicitLE), words(explicitLE, 0, 420, 520, 619, 2000))
	in := mustParse(t, d.file(uidExplicit), loadPixels)

	// The default window 40/400 runs from -160 to 239 HU.
	checkSlice(t, "default", mustRender(t, in, RenderOptions{}).Pix, 0, 0, 128, 254, 255)
	// A threshold: everything above 40 - 0.5.
	checkSlice(t, "width 1", mustRender(t, in, RenderOptions{Window: &Window{40, 1}}).Pix, 0, 0, 255, 255, 255)
	checkSlice(t, "width below 1", mustRender(t, in, RenderOptions{Window: &Window{40, 0.5}}).Pix, 0, 0, 128, 255, 255)

	in.Tech.WindowCenter, in.Tech.WindowWidth = []float64{0, 40}, []float64{4001, 400}
	checkSlice(t, "from the file", mustRender(t, in, RenderOptions{}).Pix, 64, 117, 130, 143, 255)
	in.Tech.WindowWidth[0] = 0
	checkSlice(t, "unusable in the file", mustRender(t, in, RenderOptions{}).Pix, 0, 0, 128, 254, 255)

	for _, w := range []Window{{0, 0}, {0, -1}, {math.NaN(), 1}, {math.Inf(1), 1}, {0, math.Inf(1)}, {0, math.NaN()}} {
		if _, err := in.Render(RenderOptions{Window: &w}); !errors.Is(err, ErrInvalidOption) {
			t.Errorf("window %v: %v", w, err)
		}
	}
	_, err := in.Render(RenderOptions{Frame: 1})
	check(t, "no such frame", errors.Is(err, ErrInvalidOption), true)
}

func TestInversion(t *testing.T) {
	for name, c := range map[string]struct {
		photometric, shape string
		want               []uint8
	}{
		"plain":               {"MONOCHROME2", "", []uint8{0, 255}},
		"identity":            {"MONOCHROME2", "IDENTITY", []uint8{0, 255}},
		"monochrome 1":        {"MONOCHROME1", "", []uint8{255, 0}},
		"inverse shape":       {"MONOCHROME2", "INVERSE", []uint8{255, 0}},
		"both, one inversion": {"MONOCHROME1", "INVERSE", []uint8{255, 0}},
	} {
		in := mustParse(t, xray(c.photometric, 0, 4095).with(0x20500020, "CS", c.shape).file(uidExplicit), loadPixels)
		checkSlice(t, name, mustRender(t, in, RenderOptions{}).Pix, c.want...)
	}
}

func TestWindowFromPixelRange(t *testing.T) {
	// 200 pixels from 1000 up in steps of 10, with one dead pixel at each end.
	values := []int{0, 4095}
	for i := range 198 {
		values = append(values, 1000+10*i)
	}
	d := xray("MONOCHROME2", values...).with(tagVOILUTSequence, "SQ", items{list: [][]field{{}}})
	in := mustParse(t, d.file(uidExplicit), loadPixels)
	check(t, "VOI LUT", in.Tech.HasVOILUT, true)
	check(t, "warnings", len(in.Warnings), 1)
	w, err := in.DefaultWindow(0)
	check(t, "error", err, nil)
	check(t, "window", w, Window{Center: (1010 + 2960 + 1) / 2.0, Width: 2960 - 1010 + 1})

	// The same for a CT image that relies on its VOI LUT.
	in.Tech.Modality = "CT"
	slope, intercept := -1.0, 0.0
	in.Tech.RescaleSlope, in.Tech.RescaleIntercept = &slope, &intercept
	w, _ = in.DefaultWindow(0)
	check(t, "negative slope", w, Window{Center: (-1010 - 2960 + 1) / 2.0, Width: 2960 - 1010 + 1})
	in.Tech.HasVOILUT = false
	w, _ = in.DefaultWindow(0)
	check(t, "CT default", w, defaultCTWindow)

	flat := mustParse(t, xray("MONOCHROME2", 7, 7, 7).file(uidExplicit), loadPixels)
	checkSlice(t, "constant image", mustRender(t, flat, RenderOptions{}).Pix, 0, 0, 0)
}

func TestDownscale(t *testing.T) {
	// Left half black, right half white, 6 x 10, shrunk to 3 x 5.
	p := picture{rows: 6, columns: 10, allocated: 8, stored: 8, photometric: "MONOCHROME2"}
	pixels := make([]byte, 60)
	for i := range pixels {
		if i%10 >= 5 {
			pixels[i] = 255
		}
	}
	in := mustParse(t, p.fields(identified("DX"), pixels).file(uidExplicit), loadPixels)
	window := &Window{Center: 128, Width: 256}
	img := mustRender(t, in, RenderOptions{Window: window, MaxEdge: 5})
	check(t, "size", img.Bounds(), image.Rect(0, 0, 5, 3))
	for y := range 3 {
		checkSlice(t, "row", img.Pix[y*img.Stride:(y+1)*img.Stride], 0, 0, 128, 255, 255)
	}
	check(t, "never enlarged", mustRender(t, in, RenderOptions{Window: window, MaxEdge: 100}).Bounds(), image.Rect(0, 0, 10, 6))
	w, h := fit(10, 1000, 100)
	check(t, "thin image", [2]int{w, h}, [2]int{1, 100})
}

func TestLargeXRayFitsDefaultLimits(t *testing.T) {
	const edge = 4300
	p := picture{rows: edge, columns: edge, allocated: 16, stored: 14, photometric: "MONOCHROME2"}
	in := mustParse(t, p.fields(identified("DX"), make([]byte, 2*edge*edge)).file(uidExplicit), loadPixels)
	check(t, "pixel error", in.PixelError(), nil)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	mustRender(t, in, RenderOptions{MaxEdge: 512})
	runtime.ReadMemStats(&after)
	check(t, "preview needs no full-size buffer", after.TotalAlloc-before.TotalAlloc < 4<<20, true)
}

func TestMeasurementSpacing(t *testing.T) {
	a, b, zero := &[2]float64{0.1, 0.1}, &[2]float64{0.2, 0.2}, &[2]float64{0, 0.1}
	orientation := &[6]float64{1, 0, 0, 0, 1, 0}
	for name, c := range map[string]struct {
		tech Technical
		size *[2]float64
		want SpacingBasis
	}{
		"nothing":           {Technical{Modality: "DX"}, zeroPair, SpacingUnknown},
		"detector only":     {Technical{Modality: "DX", ImagerPixelSpacing: a}, a, SpacingDetector},
		"not calibrated":    {Technical{Modality: "DX", ImagerPixelSpacing: a, PixelSpacing: a}, a, SpacingDetector},
		"corrected":         {Technical{Modality: "DX", ImagerPixelSpacing: b, PixelSpacing: a}, a, SpacingPatient},
		"calibrated":        {Technical{Modality: "CR", PixelSpacing: a, PixelSpacingCalibrationType: "FIDUCIAL"}, a, SpacingPatient},
		"unexplained":       {Technical{Modality: "CR", PixelSpacing: a}, a, SpacingUnknown},
		"CT":                {Technical{Modality: "CT", PixelSpacing: a, ImageOrientationPatient: orientation}, a, SpacingPatient},
		"CT without plane":  {Technical{Modality: "CT", PixelSpacing: a}, a, SpacingUnknown},
		"unusable CT value": {Technical{Modality: "CT", PixelSpacing: zero, ImageOrientationPatient: orientation}, zeroPair, SpacingUnknown},
	} {
		size, basis := c.tech.MeasurementSpacing()
		check(t, name, basis, c.want)
		check(t, name, size, *c.size)
	}
}

var zeroPair = &[2]float64{}
