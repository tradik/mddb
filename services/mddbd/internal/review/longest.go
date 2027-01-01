package review

import (
	"math"
	"slices"

	"mddb/internal/register"
)

// Longest is the largest diameter of a group of voxels: the distance of the two
// farthest apart, the size of a voxel in that direction included. ends are their
// centres. along is how far the box of a voxel reaches in that direction: the true
// ends lie anywhere in the outermost two. Every diameter of a focus comes from here, so
// that a review and the measurement as a stone name the same.
//
// places are the centres of the voxels and steps leads from a voxel to the next along
// the three axes. A group that is flat for the voxels can be longer along such an
// axis than between the centres of any two of them.
func Longest(places []register.Vec, steps [3]register.Vec) (mm, along float64, ends [2]register.Vec) {
	voxel := func(d register.Vec) float64 {
		return math.Hypot(math.Hypot(inner(d, steps[0]), inner(d, steps[1])), inner(d, steps[2]))
	}
	box := func(d register.Vec) float64 {
		return math.Abs(inner(d, steps[0])) + math.Abs(inner(d, steps[1])) + math.Abs(inner(d, steps[2]))
	}
	apart, ends := farthest(places)
	if apart > 0 {
		direction := register.Vec{}
		for a := range direction {
			direction[a] = (ends[1][a] - ends[0][a]) / apart
		}
		mm, along = apart+voxel(direction), box(direction)
	}
	for _, step := range steps {
		size := math.Sqrt(inner(step, step))
		axis := register.Vec{step[0] / size, step[1] / size, step[2] / size}
		low, high := places[0], places[0]
		for _, p := range places {
			if at := inner(p, axis); at < inner(low, axis) {
				low = p
			} else if at > inner(high, axis) {
				high = p
			}
		}
		if extent := inner(high, axis) - inner(low, axis) + voxel(axis); extent > mm {
			mm, along, ends = extent, box(axis), [2]register.Vec{low, high}
		}
	}
	return mm, along, ends
}

func inner(a, b register.Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// placed is a place and its distance from the centre of all.
type placed struct {
	at   register.Vec
	from float64
}

// outermostFirst sorts places by their distance from the centre, the largest first.
func outermostFirst(places []register.Vec) []placed {
	var centre register.Vec
	for _, p := range places {
		for a := range centre {
			centre[a] += p[a] / float64(len(places))
		}
	}
	sorted := make([]placed, len(places))
	for i, p := range places {
		sorted[i] = placed{p, register.Distance(p, centre)}
	}
	slices.SortStableFunc(sorted, func(a, b placed) int {
		switch {
		case a.from > b.from:
			return -1
		case a.from < b.from:
			return 1
		}
		return 0
	})
	return sorted
}

// farthest finds the two places with the largest distance.
func farthest(places []register.Vec) (best float64, ends [2]register.Vec) {
	// With the outermost first the search can stop where two places cannot be farther
	// apart than those found, by their distances from the centre.
	sorted := outermostFirst(places)
	best, ends = 0, [2]register.Vec{places[0], places[0]}
	for i, a := range sorted {
		if 2*a.from < best {
			break
		}
		for _, b := range sorted[i:] {
			if a.from+b.from < best {
				break
			}
			if d := register.Distance(a.at, b.at); d > best {
				best, ends = d, [2]register.Vec{a.at, b.at}
			}
		}
	}
	return best, ends
}

// longest is the largest diameter of some voxels of the part, at least one.
func (s *Structure) longest(set []int32) (mm, along float64) {
	in := make(map[int32]bool, len(set))
	for _, i := range set {
		in[i] = true
	}
	first, end := s.part.Box.Columns.Start, s.part.Box.Columns.End-1
	var places []register.Vec
	for _, i := range set {
		v := s.part.Voxel(int(i))
		// Only the ends of the rows can be farthest apart.
		if v.Column != first && v.Column != end && in[i-1] && in[i+1] {
			continue
		}
		places = append(places, s.frame.Place(float64(v.Slice), float64(v.Row), float64(v.Column)))
	}
	mm, along, _ = Longest(places, s.frame.Steps)
	return mm, along
}
