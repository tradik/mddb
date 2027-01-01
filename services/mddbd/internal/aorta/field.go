package aorta

import (
	"context"
	"fmt"
	"math"

	"mddb/internal/segment"
)

// airValue stands for everything outside the scan.
const airValue = -1000

// affine leads from voxels to places in the patient and back.
type affine struct {
	origin  vec
	steps   [3]vec // of one slice, one row, one column
	inverse [3]vec
}

func newAffine(s Series) (affine, error) {
	a := affine{origin: vec(s.Origin), steps: [3]vec{
		vec(s.SliceDirection).times(s.Spacing.Slice), vec(s.ColumnDirection).times(s.Spacing.Row), vec(s.RowDirection).times(s.Spacing.Column),
	}}
	volume := a.steps[0].dot(a.steps[1].cross(a.steps[2]))
	whole := s.Spacing.Slice * s.Spacing.Row * s.Spacing.Column
	// A gantry tilt leans the slices by up to 30 degrees. Directions closer to
	// one plane than that do not describe a volume.
	solid := whole > 0 && math.Abs(volume) > whole/2 && !math.IsInf(whole, 0)
	if !solid {
		return a, refuse(ReasonGeometry, "the spacing and the directions of the series do not describe a volume")
	}
	for i := range a.inverse {
		a.inverse[i] = a.steps[(i+1)%3].cross(a.steps[(i+2)%3]).times(1 / volume)
	}
	return a, nil
}

func (a *affine) place(slice, row, column float64) vec {
	return a.origin.plus(a.steps[0].times(slice)).plus(a.steps[1].times(row)).plus(a.steps[2].times(column))
}

// voxel is the place in index coordinates.
func (a *affine) voxel(p vec) segment.Point {
	d := p.minus(a.origin)
	return segment.Point{Slice: d.dot(a.inverse[0]), Row: d.dot(a.inverse[1]), Column: d.dot(a.inverse[2])}
}

// field is a part of the series in memory, read at any place between voxels.
type field struct {
	affine
	box           segment.Box
	values        []int16
	rows, columns int // of the box
}

func size(r segment.Range) int { return r.End - r.Start }

func boxVoxels(b segment.Box) int64 {
	return int64(size(b.Slices)) * int64(size(b.Rows)) * int64(size(b.Columns))
}

func readField(ctx context.Context, s Series, a affine, box segment.Box) (*field, error) {
	f := &field{affine: a, box: box, rows: size(box.Rows), columns: size(box.Columns)}
	f.values = make([]int16, boxVoxels(box))
	raw := make([]int16, s.Dims.Rows*s.Dims.Columns)
	out := f.values
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		if err := readSlice(ctx, s, slice, raw); err != nil {
			return nil, err
		}
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			copy(out[:f.columns], raw[row*s.Dims.Columns+box.Columns.Start:])
			out = out[f.columns:]
		}
	}
	return f, nil
}

// readSlice reads a slice and turns what is not a value into air.
func readSlice(ctx context.Context, s Series, slice int, raw []int16) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.Reader.ReadSlice(ctx, slice, raw); err != nil {
		return fmt.Errorf("aorta: read slice %d: %w", slice, err)
	}
	for i, v := range raw {
		if v < airValue || s.Padding != nil && v == *s.Padding {
			raw[i] = airValue
		}
	}
	return nil
}

// voxelAt is the value of a voxel that lies in the box.
func (f *field) voxelAt(slice, row, column int) float64 {
	return float64(f.values[((slice-f.box.Slices.Start)*f.rows+row-f.box.Rows.Start)*f.columns+column-f.box.Columns.Start])
}

// row samples n places from a first one on, a step apart, linear between the 8
// voxels around each and averaged over thick mm on both sides along the vessel.
// It gives the number of places before the first one that is outside the box,
// where values are those of air. One function does it all, since most of the work
// of an analysis is here.
func (f *field) row(out []float64, from, step, along vec) int {
	index := func(d vec) [3]float64 {
		return [3]float64{d.dot(f.inverse[0]), d.dot(f.inverse[1]), d.dot(f.inverse[2])}
	}
	at, move, side := index(from.minus(f.origin)), index(step), index(along)
	at[0], at[1], at[2] = at[0]-float64(f.box.Slices.Start), at[1]-float64(f.box.Rows.Start), at[2]-float64(f.box.Columns.Start)
	slices, plane := float64(size(f.box.Slices)-1), f.rows*f.columns
	rows, columns := float64(f.rows-1), float64(f.columns-1)
	inside := len(out)
	for k := range out {
		var sum float64
		for h := -thick; h <= thick; h++ {
			s := at[0] + float64(k)*move[0] + float64(h)*side[0]
			r := at[1] + float64(k)*move[1] + float64(h)*side[1]
			c := at[2] + float64(k)*move[2] + float64(h)*side[2]
			if !(s >= 0 && r >= 0 && c >= 0 && s < slices && r < rows && c < columns) {
				sum += airValue
				inside = min(inside, k)
				continue
			}
			is, ir, ic := int(s), int(r), int(c)
			s, r, c = s-float64(is), r-float64(ir), c-float64(ic)
			i := is*plane + ir*f.columns + ic
			near, far := f.values[i:i+f.columns+2], f.values[i+plane:i+plane+f.columns+2]
			a, b := float64(near[0])*(1-c)+float64(near[1])*c, float64(near[f.columns])*(1-c)+float64(near[f.columns+1])*c
			d, e := float64(far[0])*(1-c)+float64(far[1])*c, float64(far[f.columns])*(1-c)+float64(far[f.columns+1])*c
			sum += min(metalValue, (a*(1-r)+b*r)*(1-s)+(d*(1-r)+e*r)*s)
		}
		out[k] = sum / (2*thick + 1)
	}
	return inside
}
