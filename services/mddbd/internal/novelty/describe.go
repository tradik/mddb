// Package novelty describes a marked structure of a CT series by vectors, one
// for every small cube of it, and finds the cubes that are unlike those of
// reference structures: the rest of the same structure, the same structure at
// another date, or that of others.
//
// A cube that is unlike the others is a place to look at. The package cannot
// say why it differs.
package novelty

import (
	"context"
	"math"
	"slices"

	"mddb/internal/cells"
	"mddb/internal/register"
	"mddb/internal/segment"
)

const (
	// Version names the way vectors are made. Those of two versions are not
	// compared.
	Version = 1
	// Dims is the length of a vector.
	Dims = 26
	// StepMm is the distance between two cubes, CubeMm the side of one.
	StepMm = 8
	CubeMm = 16
	// MarginMm is how much around a mask Describe needs.
	MarginMm = 6

	cellMm    = 2
	cubeCells = CubeMm / cellMm
	stepCells = StepMm / cellMm
	// leastInside is the part of a cube that must lie in the structure.
	leastInside = 0.6
	// fatHU is below what the tissue of a kidney has.
	fatHU = -5
)

// Patch is a cube of a structure.
type Patch struct {
	// At is its place in the grid of the set.
	At [3]int
	// Vector has Dims numbers of about the same size, whatever the scanner, or
	// those of a model.
	Vector []float32
}

// Set are the cubes of one structure, on a grid along the axes of the patient.
type Set struct {
	// Origin is the centre of the cube 0,0,0 in mm, Count the size of the grid.
	Origin  register.Vec
	Count   [3]int
	Patches []Patch
	// Space is that of vectors a model made (space.go); nil for those of Describe.
	Space *Space
}

// Centre is that of a cube in mm.
func (s *Set) Centre(i int) register.Vec {
	c := s.Origin
	for a, n := range s.Patches[i].At {
		c[a] += float64(n) * s.StepMm()
	}
	return c
}

// lattice is the structure in cells of 2 mm.
type lattice struct {
	grid cells.Grid
	low  register.Vec
	// inside is the structure with its holes; value is the mean of a
	// cell less the median of the structure, smooth the mean over 6 mm.
	inside        []bool
	value, smooth []float32
	depth         []float32
	middle        register.Vec
	extent        register.Vec
}

// Bytes is the memory Describe needs for a box of a frame.
func Bytes(frame *register.Frame, box segment.Box) int64 {
	low, high := frame.Bounds(box)
	n := 1.0
	for a := range 3 {
		n *= (high[a]-low[a])/cellMm + 2
	}
	return 40 * int64(n)
}

// Describe makes the vectors of a mask from the values around it (Frame.Around
// with MarginMm). hollow says that the structure has a hollow with fat, which is
// left out: a kidney.
func Describe(ctx context.Context, frame *register.Frame, mask *segment.Mask, part *register.Part, hollow bool) (*Set, error) {
	l, err := newLattice(ctx, frame, mask, part, hollow)
	if err != nil {
		return nil, err
	}
	set := &Set{}
	for a, n := range [3]int{l.grid.NX, l.grid.NY, l.grid.NZ} {
		set.Count[a] = max(0, (n-cubeCells)/stepCells+1)
		set.Origin[a] = l.low[a] + (cubeCells-1)*cellMm/2.0
	}
	for z := range set.Count[2] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for y := range set.Count[1] {
			for x := range set.Count[0] {
				if v, ok := l.vector(x*stepCells, y*stepCells, z*stepCells); ok {
					set.Patches = append(set.Patches, Patch{At: [3]int{x, y, z}, Vector: v[:]})
				}
			}
		}
	}
	return set, nil
}

func newLattice(ctx context.Context, frame *register.Frame, mask *segment.Mask, part *register.Part, hollow bool) (*lattice, error) {
	low, high := frame.Bounds(part.Box)
	l := &lattice{low: low}
	count := [3]int{}
	for a := range 3 {
		l.low[a] += cellMm / 2.0
		count[a] = max(1, int((high[a]-low[a])/cellMm))
	}
	l.grid = cells.Grid{NX: count[0], NY: count[1], NZ: count[2], Size: [3]float64{cellMm, cellMm, cellMm}}
	n := l.grid.Count()
	l.value, l.inside = make([]float32, n), make([]bool, n)
	inside, all := make([]int32, n), make([]int32, n)
	cell := func(p register.Vec) int {
		at := [3]int{}
		for a := range 3 {
			at[a] = min(count[a]-1, max(0, int((p[a]-low[a])/cellMm)))
		}
		return l.grid.Index(at[0], at[1], at[2])
	}
	for i, v := range part.Values {
		if i%(1<<16) == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		at := part.Voxel(i)
		c := cell(frame.Place(float64(at.Slice), float64(at.Row), float64(at.Column)))
		l.value[c] += float32(max(v, register.Outside))
		all[c]++
		if mask.At(at.Slice, at.Row, at.Column) {
			inside[c]++
		}
	}
	for c := range l.value {
		if all[c] > 0 {
			l.value[c] /= float32(all[c])
			l.inside[c] = 2*inside[c] >= all[c]
			continue
		}
		// The voxels are larger than a cell: take the one it lies in.
		x, y, z := l.grid.Place(c)
		at, _ := frame.Nearest(l.place(x, y, z))
		at.Slice = min(max(at.Slice, part.Box.Slices.Start), part.Box.Slices.End-1)
		at.Row = min(max(at.Row, part.Box.Rows.Start), part.Box.Rows.End-1)
		at.Column = min(max(at.Column, part.Box.Columns.Start), part.Box.Columns.End-1)
		l.value[c], l.inside[c] = float32(max(part.At(at.Slice, at.Row, at.Column), register.Outside)), mask.At(at.Slice, at.Row, at.Column)
	}
	// What a mask leaves out inside the structure is what a person would look
	// at.
	l.grid.FillHoles(l.inside)
	for c, v := range l.value {
		l.inside[c] = l.inside[c] && !(hollow && v < fatHU)
	}
	l.finish()
	return l, ctx.Err()
}

func (l *lattice) place(x, y, z int) register.Vec {
	return register.Vec{l.low[0] + float64(x)*cellMm, l.low[1] + float64(y)*cellMm, l.low[2] + float64(z)*cellMm}
}

// finish takes the median off the values, smooths them and measures the
// structure.
func (l *lattice) finish() {
	var known []float32
	low, high := [3]int{math.MaxInt, math.MaxInt, math.MaxInt}, [3]int{}
	for c, in := range l.inside {
		if !in {
			continue
		}
		known = append(known, l.value[c])
		x, y, z := l.grid.Place(c)
		for a, v := range [3]int{x, y, z} {
			low[a], high[a] = min(low[a], v), max(high[a], v)
		}
	}
	median := quantile(known, 0.5)
	for c := range l.value {
		l.value[c] -= median
	}
	for a := range 3 {
		l.middle[a] = float64(low[a]+high[a]) / 2
		l.extent[a] = max(1, float64(high[a]-low[a]))
	}
	l.depth = l.grid.Distances(l.inside, true)
	l.smooth = make([]float32, len(l.value))
	for c := range l.value {
		l.smooth[c] = l.smoothAt(c)
	}
}

// smoothAt is the mean of a cell and those next to it on the same side of the surface.
func (l *lattice) smoothAt(c int) float32 {
	var sum, n float32
	x, y, z := l.grid.Place(c)
	for dz := max(0, z-1); dz <= min(l.grid.NZ-1, z+1); dz++ {
		for dy := max(0, y-1); dy <= min(l.grid.NY-1, y+1); dy++ {
			for dx := max(0, x-1); dx <= min(l.grid.NX-1, x+1); dx++ {
				if i := l.grid.Index(dx, dy, dz); l.inside[i] == l.inside[c] {
					sum, n = sum+l.value[i], n+1
				}
			}
		}
	}
	return sum / n
}

// quantile sorts values and returns the one that the given part does not
// exceed, 0 for none.
func quantile(values []float32, part float64) float32 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[int(part*float64(len(values)-1)+0.5)]
}
