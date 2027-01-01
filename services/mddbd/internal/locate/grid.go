package locate

import (
	"context"
	"fmt"
	"math"
	"slices"

	"mddb/internal/cells"
	"mddb/internal/segment"
)

// cellMm is about the side of a cell. It averages out most of the noise of a
// thin-slice scan and still shows the fat between two organs.
const cellMm = 2.5

// grid is the series in cells of a few voxels, turned into the axes of the
// patient: x to the left, y to the back and z to the head. So left, right and
// head mean the same however the patient lay in the scanner.
type grid struct {
	cells.Grid
	values []int16
	source mapping
}

// mapping leads from cells back to voxels.
type mapping struct {
	// factor is how many voxels a cell takes along x, y and z, axis which axis
	// of the series that is (0 slices, 1 rows, 2 columns), and reversed whether
	// the series counts the other way.
	factor, axis [3]int
	reversed     [3]bool
	dims         [3]int // of the series: slices, rows, columns
	// start is the first voxel of the grid along x, y and z, counted in the
	// direction of the patient.
	start [3]int
}

// voxel is the one in the middle of a cell.
func (m *mapping) voxel(x, y, z int) segment.Voxel {
	var at [3]int
	for i, cell := range [3]int{x, y, z} {
		index := m.start[i] + cell*m.factor[i] + m.factor[i]/2
		if m.reversed[i] {
			index = m.dims[m.axis[i]] - 1 - index
		}
		at[m.axis[i]] = index
	}
	return segment.Voxel{Slice: at[0], Row: at[1], Column: at[2]}
}

// cells lists for every index along an axis of the series the cell it is in, -1
// for the voxels at the far end that fill no cell and those before the grid.
func (m *mapping) cells(patientAxis, count int) []int {
	out := make([]int, m.dims[m.axis[patientAxis]])
	for i := range out {
		index := i
		if m.reversed[patientAxis] {
			index = len(out) - 1 - i
		}
		out[i] = -1
		if cell := (index - m.start[patientAxis]) / m.factor[patientAxis]; index >= m.start[patientAxis] && cell < count {
			out[i] = cell
		}
	}
	return out
}

// newMapping finds the axis of the series that runs closest to each axis of the
// patient.
func newMapping(s Series, mm float64) (mapping, [3]int, [3]float64, error) {
	m := mapping{dims: [3]int{s.Dims.Slices, s.Dims.Rows, s.Dims.Columns}}
	directions := [3][3]float64{s.SliceDirection, s.ColumnDirection, s.RowDirection}
	spacing := [3]float64{s.Spacing.Slice, s.Spacing.Row, s.Spacing.Column}
	var counts [3]int
	var size [3]float64
	taken := [3]bool{}
	for patient := range 3 {
		best, along := 0, 0.0
		for axis := range directions {
			if a := math.Abs(directions[axis][patient]); !taken[axis] && a > along {
				best, along = axis, a
			}
		}
		if along < math.Sqrt2/2 || spacing[best] <= 0 || math.IsNaN(spacing[best]) {
			return m, counts, size, refuse(ReasonGeometry, "the slices do not lie across the patient")
		}
		taken[best] = true
		m.axis[patient], m.reversed[patient] = best, directions[best][patient] < 0
		m.factor[patient] = max(1, int(math.Round(mm/spacing[best])))
		counts[patient] = m.dims[best] / m.factor[patient]
		size[patient] = float64(m.factor[patient]) * spacing[best]
	}
	for i, count := range counts {
		if count < minCells {
			return m, counts, size, refuse(ReasonGeometry, "the series covers only %.0f mm along one axis", float64(count)*size[i])
		}
	}
	return m, counts, size, nil
}

// minCells is the smallest side of a grid worth looking at.
const minCells = 8

const (
	// bytesPerCell is what the search holds for every cell at most: the values, raw
	// and smoothed, their sums, some sets, two distances and a list of cells.
	bytesPerCell = 34
	// keptPerCell is what stays of that while bones are parted in smaller cells,
	// bytesPerBoneCell what each of those takes: values, owners, sets, costs,
	// distances and the cells in the queue.
	keptPerCell, bytesPerBoneCell = 10, 28
)

// GridBytes is the memory a Finder needs at most for a series, the voxels it reads
// included.
func GridBytes(dims segment.Dims, spacing segment.Spacing) int64 {
	// Bones are searched in a part of the body, of which the pelvis is the larger.
	pelvis := float64(crestMost + pelvisDown + pelvisUp + 2*cellMm)
	cells := cellCount(dims, spacing, cellMm, math.Inf(1))
	return max(cells*bytesPerCell, cells*keptPerCell+cellCount(dims, spacing, boneMm, pelvis)*bytesPerBoneCell) + 2*int64(dims.Rows)*int64(dims.Columns)
}

// cellCount is how many cells of about mm there are in most mm along the slices.
func cellCount(dims segment.Dims, spacing segment.Spacing, mm, most float64) int64 {
	total := int64(1)
	for i, axis := range [3][2]float64{{float64(dims.Slices), spacing.Slice}, {float64(dims.Rows), spacing.Row}, {float64(dims.Columns), spacing.Column}} {
		factor, count := 1.0, axis[0]
		if axis[1] > 0 {
			factor = max(1, math.Round(mm/axis[1]))
			if i == 0 {
				count = min(count, math.Ceil(most/axis[1]))
			}
		}
		total *= int64(count / factor)
	}
	return total
}

// newGrid averages the voxels of every cell.
func newGrid(ctx context.Context, s Series) (*grid, error) {
	m, counts, size, err := newMapping(s, cellMm)
	if err != nil {
		return nil, err
	}
	return readGrid(ctx, s, m, counts, size)
}

// fineMm is about the side of a cell where thin structures are searched.
const fineMm = 1.25

// finer reads a box of the grid, from one cell to another, both included, in
// cells of about mm. It refuses a box that does not reach into the scan.
func (g *grid) finer(ctx context.Context, s Series, from, to [3]int, mm float64) (*grid, error) {
	m, counts, size, _ := newMapping(s, mm) // it was possible with larger cells
	for i, side := range [3]int{g.NX, g.NY, g.NZ} {
		first, last := max(0, from[i])*g.source.factor[i], (min(side-1, to[i])+1)*g.source.factor[i]
		m.start[i], counts[i] = first, (last-first)/m.factor[i]
		if counts[i] < 1 {
			return nil, refuse(ReasonOutsideRange, "the scan does not reach the place of the organ")
		}
	}
	return readGrid(ctx, s, m, counts, size)
}

// readGrid averages the voxels of the cells of a mapping.
func readGrid(ctx context.Context, s Series, m mapping, counts [3]int, size [3]float64) (*grid, error) {
	g := &grid{Grid: cells.Grid{NX: counts[0], NY: counts[1], NZ: counts[2], Size: size}, source: m}
	g.values = make([]int16, g.NX*g.NY*g.NZ)
	sums := make([]int32, len(g.values))
	steps := g.strides()
	raw := make([]int16, s.Dims.Rows*s.Dims.Columns)
	for slice, bySlice := range steps[0] {
		if bySlice < 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := s.Reader.ReadSlice(ctx, slice, raw); err != nil {
			return nil, fmt.Errorf("locate: read slice %d: %w", slice, err)
		}
		steps.addSlice(sums, bySlice, raw)
	}
	voxels := int32(m.factor[0] * m.factor[1] * m.factor[2]) // #nosec G115 -- a few voxels along each axis
	for i, sum := range sums {
		g.values[i] = int16(sum / voxels) // #nosec G115 -- a mean of int16 values
	}
	return g, nil
}

// strides is for every index along an axis of the series what it adds to the index
// of its cell, -1 when it has none.
type strides [3][]int

func (g *grid) strides() *strides {
	out := &strides{}
	counts := [3]int{g.NX, g.NY, g.NZ}
	for patient, stride := range [3]int{1, g.NX, g.NX * g.NY} {
		cells := g.source.cells(patient, counts[patient])
		for i, cell := range cells {
			cells[i] = max(-1, cell*stride)
		}
		out[g.source.axis[patient]] = cells
	}
	return out
}

// addSlice adds the voxels of a slice to the sums of their cells.
func (s *strides) addSlice(sums []int32, bySlice int, raw []int16) {
	columns := len(s[2])
	for row, byRow := range s[1] {
		if byRow < 0 {
			continue
		}
		for column, value := range raw[row*columns : (row+1)*columns] {
			if byColumn := s[2][column]; byColumn >= 0 {
				sums[bySlice+byRow+byColumn] += int32(max(value, airValue))
			}
		}
	}
}

// smooth replaces every value inside the set by the median of its
// neighbourhood, which lowers the noise and keeps the edges.
func (g *grid) smooth(ctx context.Context, inside []bool) error {
	out := slices.Clone(g.values)
	for z := 1; z < g.NZ-1; z++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for y := 1; y < g.NY-1; y++ {
			for x := 1; x < g.NX-1; x++ {
				i := g.Index(x, y, z)
				if inside[i] && g.values[i] >= softMin && g.values[i] <= softMax {
					out[i] = g.medianAround(x, y, z)
				}
			}
		}
	}
	g.values = out
	return nil
}

// medianAround is the median of a cell that is not at the edge and those around it.
func (g *grid) medianAround(x, y, z int) int16 {
	var around [27]int16
	n := 0
	for dz := -1; dz <= 1; dz++ {
		for dy := -1; dy <= 1; dy++ {
			at := g.Index(x-1, y+dy, z+dz)
			n += copy(around[n:], g.values[at:at+3])
		}
	}
	return median(&around)
}

// median sorts by insertion, the fastest way for so few values.
func median(v *[27]int16) int16 {
	for i := 1; i < len(v); i++ {
		value, j := v[i], i
		for ; j > 0 && v[j-1] > value; j-- {
			v[j] = v[j-1]
		}
		v[j] = value
	}
	return v[len(v)/2]
}

// mmOf is the place of a cell along an axis of the patient in mm from the first
// voxel; the same in every grid of a series.
func (g *grid) mmOf(axis int, cell float64) float64 {
	voxel := g.voxelSize(axis)
	return (float64(g.source.start[axis]) + (cell+0.5)*float64(g.source.factor[axis])) * voxel
}

// cellAt is the inverse of mmOf.
func (g *grid) cellAt(axis int, mm float64) float64 {
	voxel := g.voxelSize(axis)
	return (mm/voxel-float64(g.source.start[axis]))/float64(g.source.factor[axis]) - 0.5
}

// voxelSize is the side of a voxel along an axis of the patient.
func (g *grid) voxelSize(axis int) float64 { return g.Size[axis] / float64(g.source.factor[axis]) }
