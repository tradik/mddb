package spine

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
	origin  Vec
	steps   [3]Vec // of one slice, one row, one column
	inverse [3]Vec
}

func newAffine(s Series) (affine, error) {
	a := affine{origin: s.Origin, steps: [3]Vec{
		s.SliceDirection.times(s.Spacing.Slice), s.ColumnDirection.times(s.Spacing.Row), s.RowDirection.times(s.Spacing.Column),
	}}
	volume := a.steps[0].dot(a.steps[1].cross(a.steps[2]))
	whole := s.Spacing.Slice * s.Spacing.Row * s.Spacing.Column
	// A gantry tilt leans the slices by up to 30 degrees. Directions closer to
	// one plane than that do not describe a volume.
	unknown := math.IsNaN(whole) || math.IsNaN(volume)
	if unknown || whole <= 0 || math.Abs(volume) <= whole/2 || math.IsInf(whole, 0) {
		return a, refuse(ReasonGeometry, "the spacing and the directions of the series do not describe a volume")
	}
	for i := range a.inverse {
		a.inverse[i] = a.steps[(i+1)%3].cross(a.steps[(i+2)%3]).times(1 / volume)
	}
	return a, nil
}

// alongColumn is the larger of the distance and the thickness of the voxels from
// the head to the feet. Endplates are told apart in that direction, so sagittal
// slices may be any distance from each other.
func (a *affine) alongColumn(s Series) float64 {
	return max(
		math.Abs(a.steps[0][2]), math.Abs(a.steps[1][2]), math.Abs(a.steps[2][2]),
		s.SliceThicknessMm*math.Abs(s.SliceDirection[2]))
}

func (a *affine) place(slice, row, column float64) Vec {
	return a.origin.plus(a.steps[0].times(slice)).plus(a.steps[1].times(row)).plus(a.steps[2].times(column))
}

// voxel is the place in index coordinates.
func (a *affine) voxel(p Vec) segment.Point {
	d := p.minus(a.origin)
	return segment.Point{Slice: d.dot(a.inverse[0]), Row: d.dot(a.inverse[1]), Column: d.dot(a.inverse[2])}
}

// field is a part of the series in memory, read at any place between voxels.
type field struct {
	affine
	box    segment.Box
	values []int16
	// rows and columns are the sizes of the box.
	rows, columns int
	// slice is the resolution from the head to the feet in mm.
	slice float64
}

func size(r segment.Range) int { return r.End - r.Start }

func boxVoxels(b segment.Box) int64 {
	return int64(size(b.Slices)) * int64(size(b.Rows)) * int64(size(b.Columns))
}

func readField(ctx context.Context, s Series, a affine, box segment.Box) (*field, error) {
	f := &field{affine: a, box: box, rows: size(box.Rows), columns: size(box.Columns), slice: a.alongColumn(s)}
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
		return fmt.Errorf("spine: read slice %d: %w", slice, err)
	}
	for i, v := range raw {
		if v < airValue || s.Padding != nil && v == *s.Padding {
			raw[i] = airValue
		}
	}
	return nil
}

// at is the value at a place, linear between the 8 voxels around it.
func (f *field) at(p Vec) float64 {
	d := p.minus(f.origin)
	s := d.dot(f.inverse[0]) - float64(f.box.Slices.Start)
	r := d.dot(f.inverse[1]) - float64(f.box.Rows.Start)
	c := d.dot(f.inverse[2]) - float64(f.box.Columns.Start)
	if !(s >= 0 && r >= 0 && c >= 0) {
		return airValue
	}
	is, ir, ic := int(s), int(r), int(c)
	if is >= size(f.box.Slices)-1 || ir >= f.rows-1 || ic >= f.columns-1 {
		return airValue
	}
	s, r, c = s-float64(is), r-float64(ir), c-float64(ic)
	line := func(slice, row int) float64 {
		i := (slice*f.rows+row)*f.columns + ic
		low, high := float64(f.values[i]), float64(f.values[i+1])
		return low + c*(high-low)
	}
	near := line(is, ir)
	near += r * (line(is, ir+1) - near)
	far := line(is+1, ir)
	far += r * (line(is+1, ir+1) - far)
	return near + s*(far-near)
}

// clamped keeps metal, gas and noise from outweighing everything else in a mean.
func clamped(v, low, high float64) float64 { return max(low, min(high, v)) }
