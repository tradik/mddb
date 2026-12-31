package main

import (
	"context"
	"encoding/binary"
	"math"

	"mddb/internal/dicom"
)

// Resampling the stored volume to a coronal or sagittal image.

// planeInstance returns the resampled image of a grid from reformatGrid in the
// form package dicom draws. It is valid until the next call.
func (d *dicomSeries) planeInstance(ctx context.Context, g dicomPlaneGrid) (*dicom.Instance, error) {
	values, release, err := d.volume(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	lines := d.planeLines(values, g)
	d.cells = d.cells[:0]
	for y := range g.size.Y {
		at := newDicomBlend(g.origin[2]+float64(y)*g.stepY[2], len(d.manifest.Slices))
		low, high := lines[at.low*g.size.X:], lines[at.high*g.size.X:]
		for x := range g.size.X {
			d.cells = binary.LittleEndian.AppendUint16(d.cells, d.storedPattern(at.mix(low[x], high[x])))
		}
	}
	return d.cellImage(0, g.size.Y, g.size.X)
}

// planeLines is the line every slice contributes to the image, resampled to the
// width of the image: in stored values of the first slice, whose rescale stands
// for all of them in the image.
func (d *dicomSeries) planeLines(values []uint16, g dicomPlaneGrid) []float32 {
	m := d.manifest
	// The place in a slice of the first pixel of the line and the way to the next.
	start, stride, count := int(g.origin[1])*m.Cols, 1, m.Cols
	axis := 0
	if g.stepX[0] == 0 {
		start, stride, count, axis = int(g.origin[0]), m.Cols, m.Rows, 1
	}
	across := make([]dicomBlend, g.size.X)
	for x := range across {
		across[x] = newDicomBlend(g.origin[axis]+float64(x)*g.stepX[axis], count)
	}
	lines := make([]float32, 0, g.size.X*len(m.Slices))
	first := &m.Slices[0]
	for i := range m.Slices {
		slope := m.Slices[i].RescaleSlope / first.RescaleSlope
		offset := (m.Slices[i].RescaleIntercept - first.RescaleIntercept) / first.RescaleSlope
		slice := values[i*m.Rows*m.Cols:]
		at := func(n int) float32 {
			return float32(dicomStoredValue(slice[start+n*stride], m.Signed)*slope + offset)
		}
		for _, b := range across {
			lines = append(lines, b.mix(at(b.low), at(b.high)))
		}
	}
	return lines
}

// storedPattern is the stored 16-bit pattern nearest to a value.
func (d *dicomSeries) storedPattern(v float32) uint16 {
	rounded := math.Round(float64(v))
	if d.manifest.Signed {
		return uint16(int16(min(max(rounded, math.MinInt16), math.MaxInt16))) // #nosec G115 -- the pattern is two's complement
	}
	return uint16(min(max(rounded, 0), math.MaxUint16))
}

// dicomBlend is a place between two neighbours, for linear interpolation.
type dicomBlend struct {
	low, high int
	share     float32 // of high
}

// newDicomBlend finds the neighbours of a place among count values. Up to half
// a value beyond the first and the last one those values continue.
func newDicomBlend(place float64, count int) dicomBlend {
	place = min(max(place, 0), float64(count-1))
	low := int(place)
	return dicomBlend{low: low, high: min(low+1, count-1), share: float32(place - float64(low))}
}

func (b dicomBlend) mix(low, high float32) float32 { return low + (high-low)*b.share }
