package wall

import (
	"math"
	"slices"

	"mddb/internal/segment"
)

// pointEvery is the distance in rays of the points of the contour.
const pointEvery = 4

// ringSlices is over how many slices the points of a ring may spread for one slice to
// show all of it.
const ringSlices = 1

const reasonRingCut = "the slices of the series are not horizontal, so each contour runs through several of them; its points have their own slice"

// contour is the outer side of the layer in every row, from the feet to the
// head. Behind the part that is looked at it is the expected course.
func (s *sheet) contour() []Ring {
	out := make([]Ring, 0, s.grid.NZ)
	for z := range s.grid.NZ {
		plane := max(0, min(s.Grid.NZ-1, int(math.Round((s.height(z)-s.First[2])/s.Grid.Size[2]))))
		r := Ring{ZMm: round1(s.height(z))}
		low, high := math.Inf(1), math.Inf(-1)
		for ray := 0; ray < rays; ray += pointEvery {
			x := (ray+rays/2)%rays - rays/2 + arcRays
			var at Vec
			seen := false
			if x >= 0 && x < across {
				i := s.at(x, z)
				at, seen = s.place(x, s.edge[i], z), s.seen[i]
			} else {
				dx, dy := direction(ray)
				radius := s.outer[plane][ray]
				at = Vec{s.middle[z][0] + radius*dx, s.middle[z][1] + radius*dy, s.height(z)}
			}
			v := s.Voxel(at)
			low, high = min(low, v.Slice), max(high, v.Slice)
			r.Points = append(r.Points, segment.Point{Slice: round1(v.Slice), Row: round1(v.Row), Column: round1(v.Column)})
			r.Seen = append(r.Seen, seen)
		}
		if high-low <= ringSlices {
			r.Slice = new(max(0, min(s.Dims.Slices-1, int(math.Round((low+high)/2)))))
		}
		out = append(out, r)
	}
	return out
}

// subcutaneous is the median thickness of the fat over the layer.
func (s *sheet) subcutaneous() float64 {
	all := make([]float64, 0, len(s.edge))
	for i, why := range s.skipped {
		if why == skipNothing || why == skipThin {
			all = append(all, max(0, s.top[i]-s.edge[i]))
		}
	}
	if len(all) == 0 {
		return 0
	}
	slices.Sort(all)
	return round1(all[len(all)/2])
}
