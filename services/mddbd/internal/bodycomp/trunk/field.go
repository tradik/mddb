package trunk

import (
	"context"
	"fmt"

	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// AirHu stands for everything outside the scanned field.
const AirHu = -1000

// voidHu is the value at which, and below which, a voxel counts as outside the
// scanned field.
const voidHu = -1024

// void reports whether a value is the filling around the scanned field.
func void(s *spine.Series, v int16) bool { return v <= voidHu || s.Padding != nil && v == *s.Padding }

// Field is a part of a series in memory, read at any place between voxels.
type Field struct {
	*Geometry
	Part *register.Part
	// rows and columns are the sizes of the box.
	slices, rows, columns int
}

// FieldBytes is the memory a field of the box takes, reading included.
func FieldBytes(g *Geometry, b segment.Box) int64 {
	return 2*boxVoxels(b) + 2*int64(g.Dims.Rows)*int64(g.Dims.Columns)
}

func size(r segment.Range) int { return r.End - r.Start }

func boxVoxels(b segment.Box) int64 {
	return int64(size(b.Slices)) * int64(size(b.Rows)) * int64(size(b.Columns))
}

// NewField reads a box of the series.
func NewField(ctx context.Context, s spine.Series, g *Geometry, box segment.Box) (*Field, error) {
	part, err := register.LoadPart(ctx, s.Reader, s.Dims, box)
	if err != nil {
		return nil, fmt.Errorf("read a part of the series: %w", err)
	}
	for i, v := range part.Values {
		if void(&s, v) {
			part.Values[i] = AirHu
		}
	}
	return &Field{Geometry: g, Part: part, slices: size(box.Slices), rows: size(box.Rows), columns: size(box.Columns)}, nil
}

// At is the value at a place, linear between the 8 voxels around it. ok is false
// where the field has no voxels around the place.
func (f *Field) At(p Vec) (hu float64, ok bool) {
	v := f.Voxel(p)
	b := f.Part.Box
	s, r, c := v.Slice-float64(b.Slices.Start), v.Row-float64(b.Rows.Start), v.Column-float64(b.Columns.Start)
	const slack = 1e-6 // of a voxel, for places on the border
	if s < -slack || r < -slack || c < -slack ||
		s > float64(f.slices-1)+slack || r > float64(f.rows-1)+slack || c > float64(f.columns-1)+slack {
		return AirHu, false
	}
	at := func(v float64, n int) (int, int, float64) {
		low := max(0, min(n-1, int(v)))
		return low, min(n-1, low+1), max(0, v-float64(low))
	}
	s0, s1, ds := at(s, f.slices)
	r0, r1, dr := at(r, f.rows)
	c0, c1, dc := at(c, f.columns)
	line := func(slice, row int) float64 {
		i := (slice*f.rows + row) * f.columns
		low, high := float64(f.Part.Values[i+c0]), float64(f.Part.Values[i+c1])
		return low + dc*(high-low)
	}
	near := line(s0, r0)
	near += dr * (line(s0, r1) - near)
	far := line(s1, r0)
	far += dr * (line(s1, r1) - far)
	return near + ds*(far-near), true
}
