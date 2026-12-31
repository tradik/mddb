package register

import (
	"math"

	"mddb/internal/segment"
)

// Frame places the voxels of a series in the patient.
type Frame struct {
	Dims segment.Dims
	// Origin is the centre of the first voxel. Steps lead to the next column,
	// the next row and the next slice; they are at right angles.
	Origin Vec
	Steps  [3]Vec
}

// Place is the centre of a voxel; fractions lie between voxels.
func (f *Frame) Place(slice, row, column float64) Vec {
	return add(f.Origin, add(scaled(f.Steps[0], column), add(scaled(f.Steps[1], row), scaled(f.Steps[2], slice))))
}

// Voxel is the inverse of Place.
func (f *Frame) Voxel(p Vec) (slice, row, column float64) {
	d := sub(p, f.Origin)
	along := func(step Vec) float64 { return dot(d, step) / dot(step, step) }
	return along(f.Steps[2]), along(f.Steps[1]), along(f.Steps[0])
}

// Nearest is the voxel a point lies in; ok is false beyond the series.
func (f *Frame) Nearest(p Vec) (v segment.Voxel, ok bool) {
	slice, row, column := f.Voxel(p)
	v = segment.Voxel{Slice: int(math.Round(slice)), Row: int(math.Round(row)), Column: int(math.Round(column))}
	return v, v.Slice >= 0 && v.Row >= 0 && v.Column >= 0 && v.Slice < f.Dims.Slices && v.Row < f.Dims.Rows && v.Column < f.Dims.Columns
}

// Bounds are the ends, along the axes of the patient, of the voxels of a box.
func (f *Frame) Bounds(b segment.Box) (low, high Vec) {
	low, high = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for corner := range 8 {
		pick := func(bit int, r segment.Range) float64 {
			if corner>>bit&1 == 0 {
				return float64(r.Start) - 0.5
			}
			return float64(r.End) - 0.5
		}
		p := f.Place(pick(0, b.Slices), pick(1, b.Rows), pick(2, b.Columns))
		for a := range 3 {
			low[a], high[a] = min(low[a], p[a]), max(high[a], p[a])
		}
	}
	return low, high
}
