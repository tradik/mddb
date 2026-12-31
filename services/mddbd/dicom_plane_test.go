package main

import (
	"encoding/binary"
	"image"
	"math"
	"strconv"
	"strings"
	"testing"

	"mddb/internal/volume"
)

// plnValue is a field that rises evenly along every axis, so what is
// interpolated linearly is known anywhere between the voxels.
func plnValue(slice, row, col int) uint16 { return uint16(1000*slice + 20*row + col) } // #nosec G115 -- small

// plnSeries is serCT holding that field, with thick slices unless changed.
func plnSeries(change func(*serSeries)) *serSeries {
	c := serCT()
	c.value, c.header.PaddingValue = plnValue, nil
	if change != nil {
		change(c)
	}
	return c
}

// plnServer has the series in docs and leaves no decoded volume behind.
func plnServer(t *testing.T, c *serSeries) *Server {
	t.Helper()
	t.Cleanup(func() { dicomVolumes.forget("") })
	s := dicomTestServer(t)
	c.store(t, s, "docs", serKey)
	return s
}

// plnClamp is the nearest place that has a value.
func plnClamp(v float64, count int) float64 { return min(max(v, 0), float64(count-1)) }

// Every pixel shows the values around the voxel its grid leads to.
func TestDicomPlaneFollowsItsGrid(t *testing.T) {
	headless := func(c *serSeries) { // counted from the head
		c.header.Geometry.ColDirection, c.header.Geometry.SliceNormal = volume.Vector{0, -1, 0}, volume.Vector{0, 0, -1}
		c.place(10, 8, 6, 4, 2, 0)
	}
	side := func(c *serSeries) { // the rows run from front to back
		c.header.Geometry.RowDirection, c.header.Geometry.ColDirection = volume.Vector{0, 1, 0}, volume.Vector{-1, 0, 0}
	}
	thin := func(c *serSeries) { c.place(0, 0.2, 0.4, 0.6, 0.8, 1) }
	long := func(c *serSeries) { c.place(0, 1000, 2000, 3000, 4000, 5000) }
	s, n := dicomTestServer(t), 0
	defer dicomVolumes.forget("")
	for name, c := range map[string]struct {
		change func(*serSeries)
		plane  string
		index  int
		size   image.Point
		mm     float64
		up     bool // the last slice is at the top
	}{
		"coronal":             {nil, dicomCoronal, 11, image.Pt(16, 24), 0.5, true},
		"sagittal":            {nil, dicomSagittal, 15, image.Pt(12, 24), 0.5, true},
		"from the head":       {headless, dicomCoronal, 3, image.Pt(16, 24), 0.5, false},
		"coronal on a side":   {side, dicomCoronal, 15, image.Pt(12, 24), 0.5, true},
		"sagittal on a side":  {side, dicomSagittal, 11, image.Pt(16, 24), 0.5, true},
		"thin slices":         {thin, dicomSagittal, 0, image.Pt(30, 6), 0.2, true},
		"longer than allowed": {long, dicomCoronal, 0, image.Pt(3, 2048), 6000.0 / 2048, true},
	} {
		n++
		key := serKey + strconv.Itoa(n)
		plnSeries(c.change).store(t, s, "docs", key)
		d, err := s.openDicomSeries(t.Context(), "docs", key)
		if err != nil {
			t.Fatal(err)
		}
		g, err := d.reformatGrid(c.plane, c.index)
		if err != nil || g.size != c.size || g.widthMm != c.mm || g.heightMm != c.mm || (g.stepY[2] < 0) != c.up {
			t.Fatalf("%s: %+v, %v", name, g, err)
		}
		if _, err := d.planeInstance(t.Context(), g); err != nil {
			t.Fatal(err)
		}
		for i := range c.size.X * c.size.Y {
			x, y := float64(i%c.size.X), float64(i/c.size.X)
			col := plnClamp(g.origin[0]+x*g.stepX[0]+y*g.stepY[0], serCols)
			row := plnClamp(g.origin[1]+x*g.stepX[1]+y*g.stepY[1], serRows)
			slice := plnClamp(g.origin[2]+x*g.stepX[2]+y*g.stepY[2], serSlices)
			want := 1000*slice + 20*row + col
			if got := float64(binary.LittleEndian.Uint16(d.cells[2*i:])); math.Abs(got-want) > 0.51 {
				t.Fatalf("%s: pixel %v,%v is %v, want %v", name, x, y, got, want)
			}
		}
	}
}

// Slices of their own rescale and signed values come out as rescaled values of
// the first slice.
func TestDicomPlaneOfRescaledSlices(t *testing.T) {
	s := plnServer(t, plnSeries(func(c *serSeries) {
		c.header.Signed = true
		c.value = func(slice, _, _ int) uint16 { return uint16(int16(-100 / (slice + 1))) } // #nosec G115 -- a pattern
		for i := range c.slices {
			c.slices[i].RescaleSlope, c.slices[i].RescaleIntercept = 2*float64(i+1), 10
		}
	}))
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	g, err := d.reformatGrid(dicomCoronal, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.planeInstance(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	for i := range g.size.X * g.size.Y {
		// 100, 50, 33, 25, 20 and 16 times 1 to 6.
		if got := int16(binary.LittleEndian.Uint16(d.cells[2*i:])); got < -100 || got > -96 { // #nosec G115 -- a pattern
			t.Fatalf("pixel %d is %d", i, got)
		}
	}
}

func TestDicomPlaneAnswers(t *testing.T) {
	s := plnServer(t, serCT())
	rec, img := serImage(t, s, "&plane=coronal&index=5")
	serHeaders(t, "coronal", rec.Header(), map[string]string{
		"X-Dicom-Plane": "coronal", "X-Dicom-Index": "5", "X-Dicom-Index-Count": "12", "X-Dicom-Slice-Count": "6",
		"X-Dicom-Rows": "12", "X-Dicom-Columns": "16", "X-Dicom-Pixel-Width-Mm": "0.5", "X-Dicom-Pixel-Height-Mm": "0.5",
		"X-Dicom-Voxel-Origin": "0,5,5.375", "X-Dicom-Voxel-Step-X": "1,0,0", "X-Dicom-Voxel-Step-Y": "0,0,-0.25",
		"X-Dicom-Window-Center": "40", "X-Dicom-Window-Width": "400", "X-Dicom-Unit": "HU", "X-Dicom-Burned-In": "no",
	})
	if _, given := rec.Header()["X-Dicom-Slice-Position-Mm"]; given || !strings.Contains(rec.Header().Get("Access-Control-Expose-Headers"), "X-Dicom-Voxel-Step-Y") {
		t.Errorf("%v", rec.Header())
	}
	// The box is slices 1..4, so rows 4..19 of 24, and columns 4..11.
	if img.Rect.Size() != image.Pt(16, 24) || img.GrayAt(5, 12).Y != 255 || img.GrayAt(3, 12).Y != 0 || img.GrayAt(5, 0).Y != 0 || img.GrayAt(5, 23).Y != 0 {
		t.Errorf("%v", img)
	}

	// Made smaller, the headers still lead from a pixel to its voxels.
	rec, img = serImage(t, s, "&plane=sagittal&index=6&maxSize=16")
	serHeaders(t, "smaller", rec.Header(), map[string]string{
		"X-Dicom-Index-Count": "16", "X-Dicom-Pixel-Width-Mm": "0.75", "X-Dicom-Pixel-Height-Mm": "0.75",
		"X-Dicom-Voxel-Origin": "6,0.25,5.3125", "X-Dicom-Voxel-Step-X": "0,1.5,0", "X-Dicom-Voxel-Step-Y": "0,0,-0.375",
	})
	if img.Rect.Size() != image.Pt(8, 16) {
		t.Errorf("%v", img.Rect)
	}

	rec, _ = serImage(t, s, "&plane=axial&index=2")
	serHeaders(t, "axial", rec.Header(), map[string]string{
		"X-Dicom-Plane": "axial", "X-Dicom-Index-Count": "6", "X-Dicom-Pixel-Width-Mm": "0.5",
		"X-Dicom-Voxel-Origin": "0,0,2", "X-Dicom-Voxel-Step-X": "1,0,0", "X-Dicom-Voxel-Step-Y": "0,1,0",
	})
	serXray().store(t, s, "docs", serKey+"1")
	if rec, _ = serImage(t, s, "1"); rec.Header()["X-Dicom-Pixel-Width-Mm"] != nil {
		t.Error("the spacing at the detector is not that in the patient")
	}
}

func TestDicomPlaneRefusals(t *testing.T) {
	s, n := dicomTestServer(t), 0
	for name, c := range map[string]struct {
		change func(*serSeries)
		query  string
		status int
		text   string
	}{
		"no such plane":   {nil, "&plane=oblique", 400, "plane must be"},
		"row":             {nil, "&plane=coronal&index=12", 400, "no coronal image with this index"},
		"column":          {nil, "&plane=sagittal&index=16", 400, "no sagittal image with this index"},
		"beyond any":      {nil, "&plane=sagittal&index=65535", 400, "index must be 0 to 65534"},
		"one slice":       {func(c *serSeries) { c.place(1) }, "&plane=coronal", 409, "only one slice"},
		"no geometry":     {func(c *serSeries) { c.header.Geometry = nil }, "&plane=coronal", 409, "not known"},
		"no spacing":      {func(c *serSeries) { c.header.PixelSpacing = nil }, "&plane=coronal", 409, "not known"},
		"at the detector": {func(c *serSeries) { c.header.PixelSpacing.Anatomical = false }, "&plane=coronal", 409, "not known"},
		"a gap":           {func(c *serSeries) { c.place(0, 2, 4, 8, 10, 12) }, "&plane=coronal", 409, "slices are missing"},
		"the same place":  {func(c *serSeries) { c.place(0, 2, 2, 4, 6, 8) }, "&plane=coronal", 409, "same place"},
		"uneven":          {func(c *serSeries) { c.place(0, 2, 4, 5, 7, 9) }, "&plane=coronal", 409, "varies"},
		"drifting":        {plnDrift, "&plane=coronal", 409, "varies"},
		"tilted": {func(c *serSeries) {
			for i := range c.slices {
				c.slices[i].ImagePosition[1] += float64(i)
			}
		}, "&plane=coronal", 409, "tilted"},
		"coronal slices": {func(c *serSeries) {
			c.header.Geometry.ColDirection, c.header.Geometry.SliceNormal = volume.Vector{0, 0, -1}, volume.Vector{0, 1, 0}
			for i := range c.slices {
				c.slices[i].ImagePosition = volume.Vector{0, float64(i), 0}
			}
		}, "&plane=sagittal", 409, "not axial"},
	} {
		n++
		plnSeries(c.change).store(t, s, "docs", serKey+strconv.Itoa(n))
		if rec, _ := serImage(t, s, strconv.Itoa(n)+c.query); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.text) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

// plnDrift has two halves of slightly different steps, each within what counts
// as regular, that end up more than half a step from their places.
func plnDrift(c *serSeries) {
	positions := make([]float64, 40)
	for i := range positions[1:] {
		step := 2.0
		if i >= 20 {
			step = 1.81
		}
		positions[i+1] = positions[i] + step
	}
	c.place(positions...)
}
