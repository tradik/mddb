package trunk

import (
	"context"
	"fmt"
	"math"

	"golang.org/x/sync/errgroup"

	"mddb/internal/cells"
	"mddb/internal/spine"
)

const (
	// acrossMm and alongMm are about the sides of a cell across and along the
	// patient.
	acrossMm = 1.5
	alongMm  = 5.0
	// maxWorkers bounds how many planes are looked at at once, so that one
	// request leaves room for others.
	maxWorkers = 8
	// cellBytes is the memory of one cell: its value, sum, count, marks and the
	// outline.
	cellBytes = 12
	// planeBytes is the working memory of a cell of a plane that is looked at.
	planeBytes = 96
)

// Planes are cross-sections of the patient, one above the other.
type Planes struct {
	*Geometry
	Grid cells.Grid
	// First is the middle of the first cell.
	First Vec
	// Values are means in HU.
	Values []int16
	// Body are the cells of the trunk.
	Body []bool
	// ArmsCm2 is the area left out in a plane because it is an arm.
	ArmsCm2 []float64
	// Legs are the planes with two parts of similar size.
	Legs []bool
	// cut are cells with tissue at the border of the scanned field.
	cut []bool
}

// Everything selects all heights of a series.
var Everything = [2]float64{math.Inf(-1), math.Inf(1)}

func layout(g *Geometry, heights [2]float64) (cells.Grid, Vec) {
	low, high := g.Ends()
	low[2], high[2] = max(low[2], heights[0]), min(high[2], heights[1])
	grid := cells.Grid{Size: [3]float64{acrossMm, acrossMm, alongMm}}
	var n [3]int
	for axis := range n {
		for _, step := range g.Steps {
			grid.Size[axis] = max(grid.Size[axis], math.Abs(step[axis]))
		}
		n[axis] = max(0, int((high[axis]-low[axis])/grid.Size[axis]+0.5)+1)
	}
	grid.NX, grid.NY, grid.NZ = n[0], n[1], n[2]
	return grid, low
}

// PlanesBytes is the memory NewPlanes needs at most, reading included.
func PlanesBytes(g *Geometry, heights [2]float64) int64 {
	grid, _ := layout(g, heights)
	plane := int64(grid.NX) * int64(grid.NY)
	return cellBytes*plane*int64(grid.NZ) + planeBytes*plane*maxWorkers + 2*int64(g.Dims.Rows)*int64(g.Dims.Columns)
}

// NewPlanes reads the heights of a series, from the first to the second z, and
// finds the trunk in every plane.
func NewPlanes(ctx context.Context, s spine.Series, g *Geometry, heights [2]float64) (*Planes, error) {
	p := &Planes{Geometry: g}
	p.Grid, p.First = layout(g, heights)
	if p.Grid.NZ == 0 {
		return nil, Refuse(ReasonNoBody, "the series does not reach the height that is measured")
	}
	if err := p.read(ctx, s); err != nil {
		return nil, err
	}
	p.Body, p.ArmsCm2, p.Legs = make([]bool, len(p.Values)), make([]float64, p.Grid.NZ), make([]bool, p.Grid.NZ)
	err := p.Each(ctx, p.outline)
	return p, err
}

// Each calls work for every plane, several at once, until ctx ends.
func (p *Planes) Each(ctx context.Context, work func(z int)) error {
	var group errgroup.Group
	group.SetLimit(maxWorkers)
	for z := range p.Grid.NZ {
		group.Go(func() error {
			err := ctx.Err()
			if err == nil {
				work(z)
			}
			return err
		})
	}
	return group.Wait()
}

// Layer is a single plane as a grid.
func (p *Planes) Layer() cells.Grid {
	return cells.Grid{NX: p.Grid.NX, NY: p.Grid.NY, NZ: 1, Size: p.Grid.Size}
}

// Height is the z of the middle of a plane.
func (p *Planes) Height(z int) float64 { return p.First[2] + float64(z)*p.Grid.Size[2] }

// Cell is the place of cell i of a plane, without its height.
func (p *Planes) Cell(i int) (x, y float64) {
	return p.First[0] + float64(i%p.Grid.NX)*p.Grid.Size[0], p.First[1] + float64(i/p.Grid.NX)*p.Grid.Size[1]
}

// At is the cell a place lies in; ok is false beyond the planes.
func (p *Planes) At(at Vec) (i int, ok bool) {
	var c [3]int
	for axis, n := range [3]int{p.Grid.NX, p.Grid.NY, p.Grid.NZ} {
		c[axis] = int(math.Floor((at[axis]-p.First[axis])/p.Grid.Size[axis] + 0.5))
		if c[axis] < 0 || c[axis] >= n {
			return 0, false
		}
	}
	return p.Grid.Index(c[0], c[1], c[2]), true
}

// Marks of a cell while reading.
const (
	reached = 1 << iota // a voxel lies in it, inside the scanned field or not
	atBorder
)

// pile holds what was read into the cells.
type pile struct {
	sums   []int32
	counts []uint16
	marks  []uint8
}

// read averages the voxels over the cells and marks tissue at the border of the
// scanned field.
func (p *Planes) read(ctx context.Context, s spine.Series) error {
	count := p.Grid.Count()
	in := &pile{sums: make([]int32, count), counts: make([]uint16, count), marks: make([]uint8, count)}
	raw := make([]int16, s.Dims.Rows*s.Dims.Columns)
	for slice := range s.Dims.Slices {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !p.meets(slice) {
			continue
		}
		if err := s.Reader.ReadSlice(ctx, slice, raw); err != nil {
			return fmt.Errorf("read slice %d: %w", slice, err)
		}
		p.pour(in, &s, slice, raw)
	}
	p.settle(in)
	return nil
}

// pour adds the voxels of a slice to the cells they lie in.
func (p *Planes) pour(in *pile, s *spine.Series, slice int, raw []int16) {
	border := p.borderOf(s, slice, raw)
	for i, v := range raw {
		row, column := i/s.Dims.Columns, i%s.Dims.Columns
		cell, ok := p.At(p.Place(float64(slice), float64(row), float64(column)))
		if !ok {
			continue
		}
		in.marks[cell] |= reached
		if void(s, v) {
			continue
		}
		if in.counts[cell] < math.MaxUint16 {
			in.sums[cell] += int32(v)
			in.counts[cell]++
		}
		if v > tissueHu && border(row, column) {
			in.marks[cell] |= atBorder
		}
	}
}

// settle takes the means of the cells once all slices are read.
func (p *Planes) settle(in *pile) {
	p.Values, p.cut = make([]int16, len(in.sums)), make([]bool, len(in.sums))
	for i, n := range in.counts {
		p.cut[i] = in.marks[i]&atBorder != 0
		if p.Values[i] = AirHu; n > 0 {
			p.Values[i] = int16(in.sums[i] / int32(n)) // #nosec G115 -- a mean of int16 values
		}
	}
	// Slices at an angle leave cells between their voxels. Those take the mean of
	// the cells beside them.
	for i, mark := range in.marks {
		if mark&reached == 0 {
			p.bridge(i, in.marks)
		}
	}
}

// bridge gives a cell without a voxel the mean of the cells beside it that have one.
func (p *Planes) bridge(i int, marks []uint8) {
	sum, n := int32(0), int32(0)
	p.Grid.Neighbours(i, func(j int) {
		if marks[j]&reached != 0 {
			sum, n = sum+int32(p.Values[j]), n+1
		}
	})
	if n > 0 {
		p.Values[i] = int16(sum / n) // #nosec G115 -- a mean of int16 values
	}
}

// meets reports whether a slice reaches the heights of the planes.
func (p *Planes) meets(slice int) bool {
	low, high := math.Inf(1), math.Inf(-1)
	for corner := range 4 {
		z := p.Place(float64(slice), float64(corner&1*(p.Dims.Rows-1)), float64(corner>>1*(p.Dims.Columns-1)))[2]
		low, high = min(low, z), max(high, z)
	}
	half := p.Grid.Size[2] / 2
	return high >= p.First[2]-half && low <= p.Height(p.Grid.NZ-1)+half
}

const (
	// tissueHu is above what clothing and the skin's own edge have, so a step from
	// it to the filling of the picture is the border of the scanned field. Between
	// skin and real air there are always voxels in between.
	tissueHu = -300
	// fillingVoxels is how many voxels in a row must be filling. A sharp picture
	// has one or two very low values right beside the skin.
	fillingVoxels = 5
)

// borderOf says which voxels of a slice are the last ones before the border of
// the scanned field: the edge of the picture, or the filling around a round
// field. Only borders to the sides of the patient count.
func (p *Planes) borderOf(s *spine.Series, slice int, raw []int16) func(row, column int) bool {
	sideways := func(step Vec) bool { return math.Abs(step[2]) < Length(step)/2 }
	acrossRows, acrossColumns := sideways(p.Steps[1]), sideways(p.Steps[2])
	outer := sideways(p.Steps[0]) && (slice == 0 || slice == p.Dims.Slices-1)
	ends := func(row, column, down, right int) bool { return p.ends(s, raw, row, column, down, right) }
	return func(row, column int) bool {
		return outer || acrossRows && (ends(row, column, -1, 0) || ends(row, column, 1, 0)) ||
			acrossColumns && (ends(row, column, 0, -1) || ends(row, column, 0, 1))
	}
}

// ends reports whether from a voxel on there is only filling or nothing.
func (p *Planes) ends(s *spine.Series, raw []int16, row, column, down, right int) bool {
	for range fillingVoxels {
		row, column = row+down, column+right
		if row < 0 || column < 0 || row >= p.Dims.Rows || column >= p.Dims.Columns {
			return true
		}
		if !void(s, raw[row*p.Dims.Columns+column]) {
			return false
		}
	}
	return true
}

// LayerOf are the values of a plane.
func (p *Planes) LayerOf(z int) []int16 {
	n := p.Grid.NX * p.Grid.NY
	return p.Values[z*n : (z+1)*n]
}
