package main

import (
	"context"

	"mddb/internal/mesh"
	"mddb/internal/segment"
)

// The surface of a mask: package mesh gets a volume of 0 and 1 and encloses
// the ones. Its threshold is half way between, so the surface runs midway
// between the voxels of the mask and their neighbours.

// dicomMaskMaxInPlane is the number of samples along a side up to which a mask
// is not averaged. An average of zeros and ones is cut at one half, which
// loses whatever is thinner than half a block, so a mask gets more samples
// than a range of values. Only the box around the mask counts, not the image.
const dicomMaskMaxInPlane = 512

// maskSlices delivers a mask as values for package mesh.
type maskSlices struct{ mask *segment.Mask }

// ReadSlice implements mesh.SliceReader.
func (m maskSlices) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clear(dst)
	for _, run := range m.mask.Slice(index) {
		row := dst[run.Row*m.mask.Dims().Columns:]
		for column := run.Start; column < run.End; column++ {
			row[column] = 1
		}
	}
	return nil
}

// maskSurfaceSource is the mask inside the requested box.
func (d *dicomSeries) maskSurfaceSource(asked mesh.Box, mask *dicomMask) (dicomSurfaceSource, error) {
	source := dicomSurfaceSource{reader: maskSlices{mask.Mask}, low: 1, high: 1, maxInPlane: dicomMaskMaxInPlane}
	if err := mask.fits(d.manifest); err != nil {
		return source, err
	}
	dims := mask.Mask.Dims()
	if asked == (mesh.Box{}) {
		asked = mesh.Box{Slices: mesh.Range{End: dims.Slices}, Rows: mesh.Range{End: dims.Rows}, Cols: mesh.Range{End: dims.Columns}}
	} else if err := d.checkBoxRange(asked); err != nil {
		return source, err
	}
	bounds, _ := mask.Mask.Bounds()
	source.box = mesh.Box{
		Slices: aroundRange(bounds.Slices, asked.Slices), Rows: aroundRange(bounds.Rows, asked.Rows), Cols: aroundRange(bounds.Columns, asked.Cols),
	}
	return source, nil
}

// aroundRange is a range of the mask with one more index on both sides, so
// that the surface closes around it, inside what was asked for. When the mask
// lies outside of that, it is what was asked for, where there is nothing.
func aroundRange(mask segment.Range, asked mesh.Range) mesh.Range {
	around := mesh.Range{Start: max(mask.Start-1, asked.Start), End: min(mask.End+1, asked.End)}
	if around.Start >= around.End {
		return asked
	}
	return around
}
