package main

import (
	"image"
	"math"
	"net/http"
	"slices"

	"mddb/internal/volume"
)

// The three planes of a series, and where the pixels of an image in one of them
// lie in the stored volume.
//
// The planes are those of the patient: a coronal image runs from side to side
// and a sagittal one from front to back. Which of them follows the columns of the
// slices depends on how these lie: for a patient on the back or the front the
// coronal one does, for one on the side the sagittal one.
//
// Directions: an axial image is the stored slice. The others have from left to
// right the columns or the rows of the slices in the order they are stored. The
// end of the stack that is nearer to the head of the patient is at the top,
// whatever end the slices are counted from.

// Values of dicomImageRequest.Plane and X-Dicom-Plane.
const (
	dicomAxial    = "axial"
	dicomCoronal  = "coronal"
	dicomSagittal = "sagittal"
)

// dicomAxialCosine is how far the slices may lie from the cross-section of the
// patient, 45 degrees: beyond that the names of the planes are wrong.
const dicomAxialCosine = math.Sqrt2 / 2

// dicomVoxelPoint is a place in the stored volume: column, row and slice, each
// counted from 0, where a whole number is the centre of a voxel.
type dicomVoxelPoint [3]float64

// dicomPlaneGrid places the pixels of an image in the stored volume.
type dicomPlaneGrid struct {
	// count is the number of images along the axis across the plane.
	count int
	// size is that of the image.
	size image.Point
	// origin is the centre of the first pixel, stepX and stepY lead to the next
	// one to the right and below.
	origin, stepX, stepY dicomVoxelPoint
	// widthMm and heightMm are the size of a pixel, 0 when it is not known.
	widthMm, heightMm float64
}

// scaled is the grid of the image drawn in another size.
func (g dicomPlaneGrid) scaled(size image.Point) dicomPlaneGrid {
	x, y := float64(g.size.X)/float64(size.X), float64(g.size.Y)/float64(size.Y)
	for i := range g.origin {
		g.origin[i] += (g.stepX[i]*(x-1) + g.stepY[i]*(y-1)) / 2
		g.stepX[i] *= x
		g.stepY[i] *= y
	}
	g.size, g.widthMm, g.heightMm = size, g.widthMm*x, g.heightMm*y
	return g
}

// dicomNoPlane refuses a series that has no other planes than the stored one.
func dicomNoPlane(reason string) error {
	return dicomErrorf(http.StatusConflict, "this series cannot be shown in another plane: %s", reason)
}

// axialGrid is the grid of a stored slice in its own size.
func (d *dicomSeries) axialGrid(index int) dicomPlaneGrid {
	m := d.manifest
	g := dicomPlaneGrid{
		count: len(m.Slices), size: image.Pt(m.Cols, m.Rows),
		origin: dicomVoxelPoint{0, 0, float64(index)}, stepX: dicomVoxelPoint{1}, stepY: dicomVoxelPoint{0, 1},
	}
	if s := m.PixelSpacing; s != nil && s.Anatomical {
		g.widthMm, g.heightMm = s.Col, s.Row
	}
	return g
}

// reformatGrid is the grid of a coronal or sagittal image. Its pixels are
// squares as large as the smaller side of a voxel in the plane, or larger when
// the image would be longer than dicomImageMaxSize.
func (d *dicomSeries) reformatGrid(plane string, index int) (dicomPlaneGrid, error) {
	m := d.manifest
	// Along the columns from left to right, one image per row, or the reverse.
	across, axis, fixed := m.Cols, 0, 1
	g := dicomPlaneGrid{count: m.Rows}
	if dicomFollowsRows(m.Geometry, plane) {
		across, axis, fixed = m.Rows, 1, 0
		g.count = m.Cols
	}
	if index >= g.count {
		return g, dicomInvalid("the series has no %s image with this index", plane)
	}
	step, err := d.sliceStep()
	if err != nil {
		return g, err
	}
	spacing := m.PixelSpacing.Col
	if axis == 1 {
		spacing = m.PixelSpacing.Row
	}
	width, height := float64(across)*spacing, float64(len(m.Slices))*step
	mm := max(min(spacing, step), max(width, height)/dicomImageMaxSize)
	g.size = image.Pt(max(1, int(math.Round(width/mm))), max(1, int(math.Round(height/mm))))
	g.widthMm, g.heightMm = mm, mm
	g.stepX[axis], g.stepY[2] = mm/spacing, mm/step
	g.origin[fixed], g.origin[axis], g.origin[2] = float64(index), (mm/spacing-1)/2, (mm/step-1)/2
	if m.Geometry.SliceNormal[2] > 0 { // the last slice is nearest to the head
		g.origin[2], g.stepY[2] = float64(len(m.Slices)-1)-g.origin[2], -g.stepY[2]
	}
	return g, nil
}

// dicomFollowsRows reports whether an image in the plane has the rows of the
// slices from left to right, rather than the columns. Without a geometry, which
// is refused later, the patient counts as lying on the back.
func dicomFollowsRows(g *volume.Geometry, plane string) bool {
	onTheSide := g != nil && math.Abs(g.RowDirection[1]) > math.Abs(g.RowDirection[0])
	return (plane == dicomSagittal) != onTheSide
}

// sliceStep is the distance in millimetres from one slice to the next. It
// refuses a series whose slices are not one regular axial stack.
func (d *dicomSeries) sliceStep() (float64, error) {
	m, g := d.manifest, d.manifest.Geometry
	last := len(m.Slices) - 1
	switch {
	case g == nil || m.PixelSpacing == nil || !m.PixelSpacing.Anatomical:
		return 0, dicomNoPlane("the place of its pixels in the patient is not known")
	case last < 1:
		return 0, dicomNoPlane("it has only one slice")
	case math.Abs(g.SliceNormal[2]) < dicomAxialCosine:
		return 0, dicomNoPlane("its slices are not axial")
	case slices.Contains(m.GeometryIssues, volume.IssueDuplicatePosition):
		return 0, dicomNoPlane("two of its slices lie in the same place")
	case slices.Contains(m.GeometryIssues, volume.IssueSliceGap):
		return 0, dicomNoPlane("slices are missing")
	case slices.Contains(m.GeometryIssues, volume.IssueIrregularSpacing):
		return 0, errDicomUneven
	}
	first := m.Slices[0].Position
	step := (m.Slices[last].Position - first) / float64(last)
	for i, slice := range m.Slices {
		// Small deviations of the same sign add up over the stack.
		if math.Abs(slice.Position-first-float64(i)*step) > step/2 {
			return 0, errDicomUneven
		}
		if dicomSideShift(g, slice) > min(m.PixelSpacing.Row, m.PixelSpacing.Col)/2 {
			return 0, dicomNoPlane("its slices are shifted against each other, as by a tilted scanner")
		}
	}
	return step, nil
}

var errDicomUneven = dicomNoPlane("the distance between its slices varies")
