package main

import (
	"image"
	"math"
	"slices"

	"mddb/internal/volume"
)

// The layout pictures of the body are read in, whatever way they are stored:
// the patient's right on the left and anterior or the head at the top; in a
// sagittal picture anterior on the left. The panel turns its pictures the same
// way (reading-layout.js).

// The axes of the patient, as DICOM counts them: from right to left, from front
// to back, from feet to head.
const (
	patientLeft = iota
	patientBack
	patientHead
)

// dicomObliqueCosine is the cosine of 10 degrees: an axis of the volume that is
// further from one of the patient's is oblique.
var dicomObliqueCosine = math.Cos(math.Pi / 18)

// dicomPatientAxis is the axis of the patient that one of the volume runs along,
// and whether it runs the other way.
type dicomPatientAxis struct {
	axis     int
	reversed bool
}

// dicomReadingLayout says how to turn the stored slices of a series: swap rows
// and columns first, then mirror. slices is the axis the slices follow.
type dicomReadingLayout struct {
	transpose, flipX, flipY bool
	slices                  dicomPatientAxis
}

// readingLayout works out the layout of a series from the directions of its
// rows, columns and slices. It is nil when they are not known or oblique.
func readingLayout(g *volume.Geometry) *dicomReadingLayout {
	if g == nil {
		return nil
	}
	across, down, through := patientAxisOf(g.RowDirection), patientAxisOf(g.ColDirection), patientAxisOf(g.SliceNormal)
	if across == nil || down == nil || through == nil {
		return nil
	}
	l := &dicomReadingLayout{slices: *through, transpose: across.axis > down.axis}
	// Left to right is right to left of the patient, or front to back.
	if l.transpose {
		across, down = down, across
	}
	l.flipX = across.reversed
	// Top to bottom is front to back, or head to feet.
	l.flipY = down.reversed != (down.axis == patientHead)
	return l
}

// patientAxisOf is nil for an oblique direction.
func patientAxisOf(direction volume.Vector) *dicomPatientAxis {
	axis := slices.IndexFunc(direction[:], func(part float64) bool { return math.Abs(part) >= dicomObliqueCosine })
	if axis < 0 {
		return nil
	}
	return &dicomPatientAxis{axis: axis, reversed: direction[axis] < 0}
}

// turn returns a picture of a slice in the layout; without one, as it is.
func (l *dicomReadingLayout) turn(img *image.Gray) *image.Gray {
	if l == nil || !l.transpose && !l.flipX && !l.flipY {
		return img
	}
	from := img.Bounds()
	size := from.Size()
	if l.transpose {
		size.X, size.Y = size.Y, size.X
	}
	out := image.NewGray(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			fromX, fromY := l.source(x, y, size)
			out.Pix[out.PixOffset(x, y)] = img.Pix[img.PixOffset(from.Min.X+fromX, from.Min.Y+fromY)]
		}
	}
	return out
}

// source is the pixel of the slice that is shown at x, y of a picture of that size.
func (l *dicomReadingLayout) source(x, y int, size image.Point) (fromX, fromY int) {
	if l.flipX {
		x = size.X - 1 - x
	}
	if l.flipY {
		y = size.Y - 1 - y
	}
	if l.transpose {
		return y, x
	}
	return x, y
}

// dicomSideText is what a reader of pictures without letters has to be told,
// by the axis the slices follow.
var dicomSideText = [...]struct{ sides, start, end string }{
	patientLeft: {"The head is at the top; anterior is on the left of each image.", "the patient's right", "the patient's left"},
	patientBack: {"The head is at the top; the patient's right is on the left of each image.", "the front", "the back"},
	patientHead: {"Anterior is at the top; the patient's right is on the left of each image.", "the feet", "the head"},
}

// sentence says how the pictures lie and in which order they come.
func (l *dicomReadingLayout) sentence() string {
	if l == nil {
		return "The orientation of the images is unknown: the patient's left and right may be on either side. " +
			"Do not name a side of the body. The images follow in the order they are stored in"
	}
	text := dicomSideText[l.slices.axis]
	if l.slices.reversed {
		text.start, text.end = text.end, text.start
	}
	return text.sides + " The images follow in order from " + text.start + " to " + text.end
}

// Values of the orientation of a description.
const (
	dicomOrientationStandard = "standard"
	dicomOrientationUnknown  = "unknown"
)

// orientation says whether the pictures are in the layout.
func (l *dicomReadingLayout) orientation() string {
	if l == nil {
		return dicomOrientationUnknown
	}
	return dicomOrientationStandard
}
