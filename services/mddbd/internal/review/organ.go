// Package review measures what a person may want to look at inside a structure
// that is marked in a CT series: parts whose density differs from the rest of
// it, and small dense foci in a kidney, the gallbladder, the urinary bladder or
// the pancreas.
//
// It is arithmetic on the values of the scan with fixed rules. The same input
// gives the same output. What it finds are candidates for a person who knows
// what they are looking at; it says nothing about their cause.
package review

import (
	"context"
	"math"
	"slices"

	"mddb/internal/cells"
	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// MarginMm is how much around a mask New needs.
const MarginMm = 30

// Kind tells structures apart whose hollows mean something.
type Kind int

// The kinds.
const (
	// Other is any structure.
	Other Kind = iota
	// Kidney has a hollow with vessels, fat and the collecting system.
	Kidney
	// Gallbladder is filled with fluid.
	Gallbladder
	// Bladder is the urinary bladder, filled with fluid too.
	Bladder
	// Pancreas is solid, and calcium lies in it or in the artery along it.
	Pancreas
	// Uneven has parts of any density by nature: a bone, a lung, the stomach.
	Uneven
)

// HasFoci reports whether small dense foci mean something in the structure.
func (k Kind) HasFoci() bool { return k == Kidney || k == Gallbladder || k == Bladder || k == Pancreas }

// HasCandidates reports whether a part of another density does.
func (k Kind) HasCandidates() bool { return k != Uneven }

// Structure is a marked structure with the values around it.
type Structure struct {
	kind  Kind
	frame *register.Frame
	mask  *segment.Mask
	part  *register.Part
	// grid has cells of about cellMm along the columns, rows and slices; factor
	// is how many voxels a cell has along each.
	grid   cells.Grid
	factor [3]int
	// inside are the cells at least half of which is in the mask, solid the
	// same with holes filled, and the hollow of a kidney.
	inside, solid []bool
	// occupied is the part of every cell that is in the mask, or 1 for one that
	// was filled.
	occupied []float64
	// Density describes the values in the mask.
	Density stats.Density
	// Errors is the assessment of the mask, for the noise of the scan; nil leaves
	// out what needs it.
	Errors *segment.Assessment
}

// cellMm is about the side of a cell.
const cellMm = 2

// closeMm is the radius that fills the hollow of a kidney, wallCloseMm the one
// that takes a stone at the wall into a sac of fluid.
const (
	closeMm     = 14
	wallCloseMm = 6
)

// Bytes is the memory New and the searches need for a box of voxels.
func Bytes(box segment.Box) int64 {
	voxels := int64(box.Slices.End-box.Slices.Start) * int64(box.Rows.End-box.Rows.Start) * int64(box.Columns.End-box.Columns.Start)
	return 15 * voxels
}

// New takes a mask and the values of a box around it (Frame.Around with
// MarginMm). The mask has at least one voxel.
func New(ctx context.Context, kind Kind, frame *register.Frame, mask *segment.Mask, part *register.Part) (*Structure, error) {
	s := &Structure{kind: kind, frame: frame, mask: mask, part: part}
	slice, row, column := frame.Spacing()
	size := func(r segment.Range) int { return r.End - r.Start }
	count := [3]int{size(part.Box.Columns), size(part.Box.Rows), size(part.Box.Slices)}
	for a, spacing := range [3]float64{column, row, slice} {
		s.factor[a] = max(1, int(math.Round(cellMm/spacing)))
		s.grid.Size[a] = spacing * float64(s.factor[a])
		count[a] = (count[a] + s.factor[a] - 1) / s.factor[a]
	}
	s.grid.NX, s.grid.NY, s.grid.NZ = count[0], count[1], count[2]
	filled := make([]int32, s.grid.Count())
	var histogram stats.Histogram
	for at := part.Box.Slices.Start; at < part.Box.Slices.End; at++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, run := range mask.Slice(at) {
			for column := run.Start; column < run.End; column++ {
				i := part.Index(at, run.Row, column)
				filled[s.cell(i)]++
				histogram.Add(part.Values[i])
			}
		}
	}
	s.Density = histogram.Density()
	s.inside = make([]bool, len(filled))
	half := int32(s.factor[0]*s.factor[1]*s.factor[2]+1) / 2 // #nosec G115 -- a few voxels along each axis
	for i, n := range filled {
		s.inside[i] = n >= half
	}
	switch kind {
	case Kidney:
		s.solid = s.grid.Close(s.inside, closeMm)
	case Gallbladder, Bladder:
		s.solid = s.grid.Close(s.inside, wallCloseMm)
	default:
		s.solid = slices.Clone(s.inside)
		s.grid.FillHoles(s.solid)
	}
	s.occupied = make([]float64, len(filled))
	voxels := float64(s.factor[0] * s.factor[1] * s.factor[2])
	for i, n := range filled {
		if s.occupied[i] = float64(n) / voxels; s.solid[i] && !s.inside[i] {
			s.occupied[i] = 1
		}
	}
	return s, ctx.Err()
}

// cell is the one voxel i of the part lies in.
func (s *Structure) cell(i int) int {
	v := s.part.Voxel(i)
	return s.grid.Index((v.Column-s.part.Box.Columns.Start)/s.factor[0], (v.Row-s.part.Box.Rows.Start)/s.factor[1],
		(v.Slice-s.part.Box.Slices.Start)/s.factor[2])
}

// AreaMm2 is the area of the surface, holes filled. It is the sum over all cells
// of how steeply the filled part of them changes, averaged over a cell each way,
// which makes the steps of the grid smooth and does not depend on how the
// surface lies to it.
func (s *Structure) AreaMm2() float64 {
	smooth, all := make([]float64, len(s.occupied)), make([]bool, len(s.occupied))
	for i := range all {
		all[i] = true
	}
	for i := range smooth {
		smooth[i] = s.around(s.occupied, all, i)
	}
	at := func(x, y, z int) float64 {
		if x < 0 || y < 0 || z < 0 || x >= s.grid.NX || y >= s.grid.NY || z >= s.grid.NZ {
			return 0
		}
		return smooth[s.grid.Index(x, y, z)]
	}
	area := 0.0
	for i := range smooth {
		x, y, z := s.grid.Place(i)
		area += math.Hypot(math.Hypot((at(x+1, y, z)-at(x-1, y, z))/(2*s.grid.Size[0]), (at(x, y+1, z)-at(x, y-1, z))/(2*s.grid.Size[1])),
			(at(x, y, z+1)-at(x, y, z-1))/(2*s.grid.Size[2]))
	}
	return area * s.grid.CellVolume()
}

// VolumeMl is the volume with holes and hollows filled.
func (s *Structure) VolumeMl() float64 {
	n := 0
	for _, in := range s.solid {
		if in {
			n++
		}
	}
	return float64(n) * s.grid.CellVolume() / 1000
}

// Focus is where something lies.
type Focus struct {
	Centre segment.Voxel
	// CentreMm is the centre in the axes of the patient.
	CentreMm register.Vec
	Bounds   segment.Box
}

// focus describes a set of voxels of the part, at least one.
func (s *Structure) focus(voxels []int32) Focus {
	first := s.part.Voxel(int(voxels[0]))
	f := Focus{Bounds: segment.Box{
		Slices: segment.Range{Start: first.Slice, End: first.Slice}, Rows: segment.Range{Start: first.Row, End: first.Row},
		Columns: segment.Range{Start: first.Column, End: first.Column},
	}}
	var slice, row, column float64
	for _, i := range voxels {
		v := s.part.Voxel(int(i))
		slice, row, column = slice+float64(v.Slice), row+float64(v.Row), column+float64(v.Column)
		f.Bounds.Slices, f.Bounds.Rows, f.Bounds.Columns = with(f.Bounds.Slices, v.Slice), with(f.Bounds.Rows, v.Row), with(f.Bounds.Columns, v.Column)
	}
	n := float64(len(voxels))
	slice, row, column = slice/n, row/n, column/n
	f.Centre = segment.Voxel{Slice: int(math.Round(slice)), Row: int(math.Round(row)), Column: int(math.Round(column))}
	f.CentreMm = f.round(s.frame.Place(slice, row, column))
	return f
}

func (Focus) round(p register.Vec) register.Vec {
	for a := range p {
		p[a] = stats.Rounded(p[a], 1)
	}
	return p
}

func with(r segment.Range, i int) segment.Range {
	return segment.Range{Start: min(r.Start, i), End: max(r.End, i+1)}
}
