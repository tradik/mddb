// Package closeup reads a part of a CT series into small cubic cells along the
// axes of the patient, and measures small dense objects in it. It serves the
// packages appendix and entheses, which look at structures a few millimetres
// wide in full resolution.
package closeup

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/spine"
)

// Vec is a place or a direction in the axes of the patient, in mm.
type Vec = trunk.Vec

// View is a part of a series in memory.
type View struct {
	*trunk.Field
	Grid cells.Grid
	// First is the middle of the first cell.
	First Vec
	// Hu are the values at the middles of the cells.
	Hu []int16
	// InPlaneMm is the largest side of a voxel within the slices, SliceMm the
	// distance or the thickness of the slices, whichever is larger.
	InPlaneMm, SliceMm float64
}

// SliceMm is the resolution of a series across its slices.
func SliceMm(s spine.Series, g *trunk.Geometry) float64 {
	return max(trunk.Length(g.Steps[0]), s.SliceThicknessMm)
}

// inside cuts a box to what the series shows.
func inside(g *trunk.Geometry, low, high Vec) (Vec, Vec) {
	from, to := g.Ends()
	for axis := range low {
		low[axis], high[axis] = max(low[axis], from[axis]), min(high[axis], to[axis])
	}
	return low, high
}

func gridOf(low, high Vec, mm float64) cells.Grid {
	n := func(axis int) int { return max(0, int((high[axis]-low[axis])/mm+1e-6)+1) }
	return cells.Grid{NX: n(0), NY: n(1), NZ: n(2), Size: [3]float64{mm, mm, mm}}
}

// Bytes is the memory New takes, reading included, and perCell for every cell on
// top for what the caller does with it.
func Bytes(g *trunk.Geometry, low, high Vec, mm float64, perCell int64) int64 {
	low, high = inside(g, low, high)
	grid := gridOf(low, high, mm)
	return trunk.FieldBytes(g, g.Box(low, high)) + (2+perCell)*int64(grid.Count())
}

// MostBytes is what Bytes gives at most for a part of some size, wherever it lies.
func MostBytes(g *trunk.Geometry, x, y, z, mm float64, perCell int64) int64 {
	voxels := x * y * z / g.VoxelVolume() * 1.2 // and those around its border
	return 2*int64(voxels) + 2*int64(g.Dims.Rows)*int64(g.Dims.Columns) + (2+perCell)*int64((x/mm+2)*(y/mm+2)*(z/mm+2))
}

// New reads what lies between two corners in cells of mm. The part is empty when
// the series does not reach there.
func New(ctx context.Context, s spine.Series, g *trunk.Geometry, low, high Vec, mm float64) (*View, error) {
	low, high = inside(g, low, high)
	v := &View{Grid: gridOf(low, high, mm), First: low, SliceMm: SliceMm(s, g), InPlaneMm: max(trunk.Length(g.Steps[1]), trunk.Length(g.Steps[2]))}
	if v.Grid.Count() == 0 {
		return v, ctx.Err()
	}
	var err error
	if v.Field, err = trunk.NewField(ctx, s, g, g.Box(low, high)); err != nil {
		return nil, err
	}
	v.Hu = make([]int16, v.Grid.Count())
	for i := range v.Hu {
		if i%(v.Grid.NX*v.Grid.NY) == 0 && ctx.Err() != nil {
			break
		}
		hu, _ := v.At(v.Place(i))
		v.Hu[i] = int16(math.Round(hu)) // #nosec G115 -- between int16 values
	}
	return v, ctx.Err()
}

// Place is the middle of a cell.
func (v *View) Place(i int) Vec {
	x, y, z := v.Grid.Place(i)
	mm := v.Grid.Size[0]
	return Vec{v.First[0] + float64(x)*mm, v.First[1] + float64(y)*mm, v.First[2] + float64(z)*mm}
}

// Cell is the cell a place lies in; ok is false beyond the view.
func (v *View) Cell(p Vec) (i int, ok bool) {
	var c [3]int
	for axis, n := range [3]int{v.Grid.NX, v.Grid.NY, v.Grid.NZ} {
		c[axis] = int(math.Floor((p[axis]-v.First[axis])/v.Grid.Size[axis] + 0.5))
		if c[axis] < 0 || c[axis] >= n {
			return 0, false
		}
	}
	return v.Grid.Index(c[0], c[1], c[2]), true
}

// AtEdge reports whether a cell lies within mm of the border of the view.
func (v *View) AtEdge(i int, mm float64) bool {
	x, y, z := v.Grid.Place(i)
	n := int(mm / v.Grid.Size[0])
	return min(x, y, z) <= n || x >= v.Grid.NX-1-n || y >= v.Grid.NY-1-n || z >= v.Grid.NZ-1-n
}

// Where is a place with its voxel.
func (v *View) Where(p Vec) spine.Place { return spine.Place{Voxel: v.Voxel(p), Mm: p} }

// Resolution is how far the picture blurs a border across a direction of length 1.
// Slices thicker than their distance blur more than a voxel.
func (v *View) Resolution(d Vec) float64 {
	thick := trunk.Along(Vec{}, v.Steps[0], v.SliceMm/trunk.Length(v.Steps[0]))
	return math.Hypot(math.Hypot(trunk.Dot(d, thick), trunk.Dot(d, v.Steps[1])), trunk.Dot(d, v.Steps[2]))
}

// voxel is the value of the voxel a place lies in, without interpolation.
func (v *View) voxel(p Vec) int16 {
	at, box := v.Voxel(p), v.Part.Box
	near := func(value float64, from, to int) int { return max(from, min(to-1, int(math.Round(value)))) - from }
	rows, columns := box.Rows.End-box.Rows.Start, box.Columns.End-box.Columns.Start
	slice := near(at.Slice, box.Slices.Start, box.Slices.End)
	return v.Part.Values[(slice*rows+near(at.Row, box.Rows.Start, box.Rows.End))*columns+near(at.Column, box.Columns.Start, box.Columns.End)]
}
