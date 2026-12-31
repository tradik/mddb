package register

import (
	"context"
	"fmt"

	"mddb/internal/segment"
)

// Part is a box of a series in memory.
type Part struct {
	Box segment.Box
	// Values run along the columns first, then the rows, then the slices.
	Values []int16
}

func size(r segment.Range) int { return r.End - r.Start }

// PartBytes is the memory LoadPart needs, one slice of the series included.
func PartBytes(dims segment.Dims, box segment.Box) int64 {
	return 2 * (int64(size(box.Slices))*int64(size(box.Rows))*int64(size(box.Columns)) + int64(dims.Rows)*int64(dims.Columns))
}

// LoadPart reads a box, which must lie in the series.
func LoadPart(ctx context.Context, reader segment.SliceReader, dims segment.Dims, box segment.Box) (*Part, error) {
	rows, columns := size(box.Rows), size(box.Columns)
	p := &Part{Box: box, Values: make([]int16, size(box.Slices)*rows*columns)}
	raw := make([]int16, dims.Rows*dims.Columns)
	for i := range size(box.Slices) {
		if err := reader.ReadSlice(ctx, box.Slices.Start+i, raw); err != nil {
			return nil, fmt.Errorf("register: read slice %d: %w", box.Slices.Start+i, err)
		}
		for row := range rows {
			from := (box.Rows.Start+row)*dims.Columns + box.Columns.Start
			copy(p.Values[(i*rows+row)*columns:], raw[from:from+columns])
		}
	}
	return p, nil
}

// Index is where the value of a voxel of the series, which must lie in the box,
// is in Values.
func (p *Part) Index(slice, row, column int) int {
	slice, row, column = slice-p.Box.Slices.Start, row-p.Box.Rows.Start, column-p.Box.Columns.Start
	return (slice*size(p.Box.Rows)+row)*size(p.Box.Columns) + column
}

// At is the value of a voxel of the series.
func (p *Part) At(slice, row, column int) int16 { return p.Values[p.Index(slice, row, column)] }

// Voxel is the inverse of Index.
func (p *Part) Voxel(i int) segment.Voxel {
	rows, columns := size(p.Box.Rows), size(p.Box.Columns)
	return segment.Voxel{
		Slice: p.Box.Slices.Start + i/(rows*columns), Row: p.Box.Rows.Start + i/columns%rows, Column: p.Box.Columns.Start + i%columns,
	}
}

// Around is a box with a margin in mm, inside the series.
func (f *Frame) Around(b segment.Box, mm float64) segment.Box {
	wider := func(r segment.Range, step Vec, count int) segment.Range {
		by := int(mm/length(step)) + 1
		return segment.Range{Start: max(0, r.Start-by), End: min(count, r.End+by)}
	}
	return segment.Box{
		Slices: wider(b.Slices, f.Steps[2], f.Dims.Slices), Rows: wider(b.Rows, f.Steps[1], f.Dims.Rows),
		Columns: wider(b.Columns, f.Steps[0], f.Dims.Columns),
	}
}

// Spacing is the size of a voxel in mm along the slices, rows and columns.
func (f *Frame) Spacing() (slice, row, column float64) {
	return length(f.Steps[2]), length(f.Steps[1]), length(f.Steps[0])
}
