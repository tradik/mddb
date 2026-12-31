package main

import (
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"slices"

	"mddb/internal/dicom"
	"mddb/internal/segment"
)

// The values of an opened series, in the forms its readers need: as stored,
// as an image of package dicom, and rescaled for package mesh.

// slice returns the stored values of a slice. They are valid until the next
// call.
func (d *dicomSeries) slice(index int) ([]uint16, error) {
	values, err := d.reader.readSlice(index, d.values)
	if err == nil {
		d.values = values
	}
	return values, err
}

// instance returns a cut-out of a slice in the form package dicom draws and
// measures. It is valid until the next call.
func (d *dicomSeries) instance(index int, rows, columns dicomRange) (*dicom.Instance, error) {
	values, err := d.slice(index)
	if err != nil {
		return nil, err
	}
	rowCount, columnCount := rows.End-rows.Start, columns.End-columns.Start
	d.cells = slices.Grow(d.cells[:0], 2*rowCount*columnCount)
	for row := rows.Start; row < rows.End; row++ {
		d.addCells(values[row*d.manifest.Cols+columns.Start : row*d.manifest.Cols+columns.End])
	}
	return d.cellImage(index, rowCount, columnCount)
}

// maskedInstance returns the values of a slice inside runs as an image of one
// row, for measuring only. runs hold at least one pixel. It is valid until the
// next call.
func (d *dicomSeries) maskedInstance(index int, runs []segment.Run) (*dicom.Instance, error) {
	values, err := d.slice(index)
	if err != nil {
		return nil, err
	}
	d.cells = d.cells[:0]
	for _, run := range runs {
		d.addCells(values[run.Row*d.manifest.Cols+run.Start : run.Row*d.manifest.Cols+run.End])
	}
	return d.cellImage(index, 1, len(d.cells)/2)
}

func (d *dicomSeries) addCells(values []uint16) {
	for _, v := range values {
		d.cells = binary.LittleEndian.AppendUint16(d.cells, v)
	}
}

// cellImage is the image of d.cells, which come from the slice at index.
func (d *dicomSeries) cellImage(index, rowCount, columnCount int) (*dicom.Instance, error) {
	m := d.manifest
	representation := 0
	if m.Signed {
		representation = 1
	}
	stored := &m.Slices[index]
	tech := dicom.Technical{
		Modality: d.modality, Rows: &rowCount, Columns: &columnCount, PixelRepresentation: &representation,
		PhotometricInterpretation: m.PhotometricInterpretation, PixelPaddingValue: m.PaddingValue,
		RescaleSlope: &stored.RescaleSlope, RescaleIntercept: &stored.RescaleIntercept,
		RescaleType: "US", // unspecified: a CT without a type would count as HU
	}
	if d.calibrated {
		tech.RescaleType = dicomUnitHU
	}
	if w := m.Window; w != nil {
		tech.WindowCenter, tech.WindowWidth = []float64{w.Center}, []float64{w.Width}
	}
	return dicom.NewInstance(tech, d.cells)
}

// dicomSliceReader delivers the slices of a series as rounded values for
// package mesh, limited to the range of int16.
type dicomSliceReader struct {
	series *dicomSeries
	// budget is how many values may still be read: a build that starts again
	// with coarser samples reads the series again.
	budget int64
	// padding replaces the pixels the source marks as padding, which are not
	// image data; nil leaves them as they are.
	padding *int16
	// table maps a stored value to its rescaled one, for the slope and
	// intercept given.
	table            []int16
	slope, intercept float64
}

// ReadSlice implements mesh.SliceReader.
func (r *dicomSliceReader) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.budget -= int64(len(dst)); r.budget < 0 {
		return dicomErrorf(http.StatusConflict,
			"building this surface takes too much work: choose fewer slices, a narrower range or more triangles")
	}
	values, err := r.series.slice(index)
	if err != nil {
		return err
	}
	stored := &r.series.manifest.Slices[index]
	r.rescale(stored.RescaleSlope, stored.RescaleIntercept)
	for i, v := range values {
		dst[i] = r.table[v]
	}
	return nil
}

// rescale prepares the table, which slices of one series usually share.
func (r *dicomSliceReader) rescale(slope, intercept float64) {
	if r.table != nil && slope == r.slope && intercept == r.intercept {
		return
	}
	if r.table == nil {
		r.table = make([]int16, math.MaxUint16+1)
	}
	r.slope, r.intercept = slope, intercept
	for v := range r.table {
		stored := dicomStoredValue(uint16(v), r.series.manifest.Signed) // #nosec G115 -- the table has one entry per uint16
		r.table[v] = int16(min(max(math.Round(stored*slope+intercept), math.MinInt16), math.MaxInt16))
		if p := r.series.manifest.PaddingValue; p != nil && r.padding != nil && stored == float64(*p) {
			r.table[v] = *r.padding
		}
	}
}

// dicomStoredValue is the number a stored 16-bit pattern stands for.
func dicomStoredValue(pattern uint16, signed bool) float64 {
	if signed {
		return float64(int16(pattern)) // #nosec G115 -- the pattern is two's complement
	}
	return float64(pattern)
}
