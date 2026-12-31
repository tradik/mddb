package wall

import (
	"math"

	"mddb/internal/segment"
)

// maskWhere holds the voxels between two corners in the patient whose middle
// belongs to a set.
func maskWhere(s *sheet, low, high Vec, holds func(Vec) bool) (*segment.Mask, Box) {
	mask, _ := segment.NewMask(s.Dims) // the dimensions were checked before
	box := s.Box(low, high)
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			start := -1
			for column := box.Columns.Start; column <= box.Columns.End; column++ {
				in := column < box.Columns.End && holds(s.Place(float64(slice), float64(row), float64(column)))
				switch {
				case in && start < 0:
					start = column
				case !in && start >= 0:
					mask.Add(slice, segment.Run{Row: row, Start: start, End: column})
					start = -1
				}
			}
		}
	}
	tight, _ := mask.Bounds()
	return mask, Box{Slices: Range(tight.Slices), Rows: Range(tight.Rows), Columns: Range(tight.Columns)}
}

// mask holds the voxels of a protrusion.
func (p *protrusion) mask(of shape) (*segment.Mask, Box) {
	s := p.sheet
	return maskWhere(s, of.low, of.high, func(at Vec) bool {
		z := int(math.Round((at[2] - s.low) / s.grid.Size[2]))
		if z < 0 || z >= s.grid.NZ {
			return false
		}
		dx, dy := at[0]-s.middle[z][0], at[1]-s.middle[z][1]
		x := int(math.Round(math.Atan2(dx, -dy)/(2*math.Pi)*rays)) + arcRays
		if x < 0 || x >= across {
			return false
		}
		depth := int(math.Round(math.Hypot(dx, dy) - s.radius[s.at(x, z)]))
		i := p.index(x, depth, z)
		return i >= 0 && p.region[i]
	})
}

// maskOfPlanes holds the voxels of some cells of the survey.
func (a *analysis) maskOfPlanes(cells []int) (*segment.Mask, Box) {
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	set := make(map[int]bool, len(cells))
	for _, i := range cells {
		set[i] = true
		x, y, z := a.Grid.Place(i)
		for axis, c := range [3]int{x, y, z} {
			at := a.First[axis] + float64(c)*a.Grid.Size[axis]
			low[axis], high[axis] = min(low[axis], at-a.Grid.Size[axis]/2), max(high[axis], at+a.Grid.Size[axis]/2)
		}
	}
	return maskWhere(a.sheet, low, high, func(at Vec) bool {
		i, ok := a.At(at)
		return ok && set[i]
	})
}
