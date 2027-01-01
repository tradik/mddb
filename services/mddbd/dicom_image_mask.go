package main

import (
	"image"
	"math"

	"mddb/internal/segment"
)

// The outline of a mask on a drawn image.

// Values of dicomImageInfo.Mask and X-Dicom-Mask.
const (
	dicomMaskOutline = "outline"
	dicomMaskNone    = "none"
)

// The two tones of the line. White with black on both sides can be seen on any
// background and keeps the image a grayscale one.
const (
	dicomOutlineLine = 0xff
	dicomOutlineSide = 0x00
)

// drawMaskOutline draws the outline of the mask on img, the slice at index in
// its own or a smaller size, and says whether the mask reaches that slice.
// The line is one pixel of img wide whatever the scale, and lies on the
// outermost voxels of the mask.
func drawMaskOutline(img *image.Gray, mask *segment.Mask, index int) string {
	size, dims := img.Bounds().Size(), mask.Dims()
	line := make([]bool, size.X*size.Y)
	for _, run := range mask.Outline(index) {
		// The mapping of dicom.Instance.Render.
		y := run.Row * size.Y / dims.Rows
		for column := run.Start; column < run.End; column++ {
			line[y*size.X+column*size.X/dims.Columns] = true
		}
	}
	return paintDicomLine(img, line)
}

// drawPlaneMaskOutline is drawMaskOutline for a coronal or sagittal image with
// the grid g: the line lies on the outermost pixels that show the mask.
func drawPlaneMaskOutline(img *image.Gray, mask *segment.Mask, g dicomPlaneGrid) string {
	inside := make([]bool, g.size.X*g.size.Y)
	dims := mask.Dims()
	size := dicomVoxelPoint{float64(dims.Columns), float64(dims.Rows), float64(dims.Slices)}
	across := 0
	if g.stepX[0] == 0 {
		across = 1
	}
	voxel := [3]int{int(g.origin[0]), int(g.origin[1])} // the part across the plane stays
	for y := range g.size.Y {
		firstSlice, endSlice := dicomCovered(g.origin[2]+float64(y)*g.stepY[2], g.stepY[2], size[2])
		for x := range g.size.X {
			first, end := dicomCovered(g.origin[across]+float64(x)*g.stepX[across], g.stepX[across], size[across])
			for voxel[2] = firstSlice; voxel[2] < endSlice; voxel[2]++ {
				for voxel[across] = first; voxel[across] < end; voxel[across]++ {
					inside[y*g.size.X+x] = inside[y*g.size.X+x] || mask.At(voxel[2], voxel[1], voxel[0])
				}
			}
		}
	}
	return paintDicomLine(img, outermostPixels(dicomPixels{inside, g.size}, g.size))
}

// outermostPixels are the set pixels with a neighbour that is not set.
func outermostPixels(at dicomPixels, size image.Point) []bool {
	line := make([]bool, size.X*size.Y)
	for y := range size.Y {
		for x := range size.X {
			line[y*size.X+x] = at.set(x, y) && (!at.set(x-1, y) || !at.set(x+1, y) || !at.set(x, y-1) || !at.set(x, y+1))
		}
	}
	return line
}

// dicomCovered returns the voxels first <= i < end whose centres lie under a
// pixel, at least the nearest one, of size voxels along an axis. The pixel is
// at place and as long as step.
func dicomCovered(place, step, size float64) (first, end int) {
	half := math.Abs(step) / 2
	from, to := math.Round(place), math.Round(place)+1
	if half > 0.5 {
		from, to = math.Ceil(place-half), math.Ceil(place+half)
	}
	from = min(max(from, 0), size-1)
	return int(from), int(min(max(to, from+1), size))
}

// dicomPixels is a set of pixels of an image, empty outside of it.
type dicomPixels struct {
	in   []bool
	size image.Point
}

func (p dicomPixels) set(x, y int) bool {
	return x >= 0 && x < p.size.X && y >= 0 && y < p.size.Y && p.in[y*p.size.X+x]
}

// paintDicomLine draws the pixels of line and the sides of it, and says whether
// there are any.
func paintDicomLine(img *image.Gray, line []bool) string {
	at := dicomPixels{line, img.Bounds().Size()}
	drawn := dicomMaskNone
	for y := range at.size.Y {
		for x := range at.size.X {
			switch {
			case at.set(x, y):
				img.Pix[img.PixOffset(x, y)] = dicomOutlineLine
				drawn = dicomMaskOutline
			case at.set(x-1, y) || at.set(x+1, y) || at.set(x, y-1) || at.set(x, y+1):
				img.Pix[img.PixOffset(x, y)] = dicomOutlineSide
			}
		}
	}
	return drawn
}
