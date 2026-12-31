package vessels

import (
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// place gives a point in both ways.
func (w *work) place(p Vec) Place {
	v := w.geometry.Voxel(p)
	r := measured.Rounded
	return Place{
		Voxel: segment.Point{Slice: r(v.Slice, 1), Row: r(v.Row, 1), Column: r(v.Column, 1)},
		Mm:    Vec{r(p[0], 1), r(p[1], 1), r(p[2], 1)},
	}
}

// bounds are the corners of the cells listed.
func (l *lattice) bounds(cells []int32) [2]Vec {
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for _, i := range cells {
		p := l.middle(int(i))
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]-l.Size[axis]), max(high[axis], p[axis]+l.Size[axis])
		}
	}
	return [2]Vec{low, high}
}

// maskWhere holds the voxels between two corners whose cell is wanted.
func (w *work) maskWhere(corners [2]Vec, wanted func(cell int) bool) *segment.Mask {
	return w.maskOfPlaces(corners, func(p Vec) bool {
		cell := w.lattice.at(p)
		return cell >= 0 && wanted(cell)
	})
}

func (w *work) maskOfPlaces(corners [2]Vec, wanted func(p Vec) bool) *segment.Mask {
	mask, _ := segment.NewMask(w.in.Series.Dims) // the dimensions were checked before
	box := w.geometry.Box(corners[0], corners[1])
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			for column := box.Columns.Start; column < box.Columns.End; column++ {
				if wanted(w.geometry.Place(float64(slice), float64(row), float64(column))) {
					mask.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
				}
			}
		}
	}
	return mask
}

// maskOf holds the vessel with its wall along a stretch of a course.
func (t *tree) maskOf(ci int, r run) *segment.Mask {
	c := &t.courses[ci]
	inf := math.Inf(1)
	corners := [2]Vec{{inf, inf, inf}, {-inf, -inf, -inf}}
	reach := func(s *station) float64 { return max(s.equivalent/2, 1) + 1 }
	for i := r.first; i <= r.last; i++ {
		s := &c.stations[i]
		for axis, v := range s.at {
			corners[0][axis] = min(corners[0][axis], v-reach(s))
			corners[1][axis] = max(corners[1][axis], v+reach(s))
		}
	}
	return t.work.maskOfPlaces(corners, func(p Vec) bool {
		for i := r.first; i <= r.last; i++ {
			if distance(c.stations[i].at, p) <= reach(&c.stations[i]) {
				return true
			}
		}
		return false
	})
}
