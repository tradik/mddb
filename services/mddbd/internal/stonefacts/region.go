package stonefacts

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// region is a set of voxels of a series.
type region struct {
	geometry *trunk.Geometry
	voxels   []segment.Voxel
	centre   Vec
}

func newRegion(g *trunk.Geometry, voxels []segment.Voxel) *region {
	r := &region{geometry: g, voxels: voxels}
	for _, v := range voxels {
		r.centre = trunk.Along(r.centre, r.place(v), 1/float64(len(voxels)))
	}
	return r
}

func (r *region) place(v segment.Voxel) Vec {
	return r.geometry.Place(float64(v.Slice), float64(v.Row), float64(v.Column))
}

// voxelsOf lists the voxels of a mask.
func voxelsOf(m *segment.Mask) []segment.Voxel {
	out := make([]segment.Voxel, 0, m.Count())
	for slice := range m.Dims().Slices {
		for _, run := range m.Slice(slice) {
			for column := run.Start; column < run.End; column++ {
				out = append(out, segment.Voxel{Slice: slice, Row: run.Row, Column: column})
			}
		}
	}
	return out
}

func (r *region) volume() float64 { return float64(len(r.voxels)) * r.geometry.VoxelVolume() }

// extent is the size along a direction of length 1, that of a voxel included.
func (r *region) extent(d Vec) float64 {
	low, high := math.Inf(1), math.Inf(-1)
	for _, v := range r.voxels {
		at := trunk.Dot(r.place(v), d)
		low, high = min(low, at), max(high, at)
	}
	return high - low + r.geometry.Extent(d)
}

// longest is the largest distance of two voxels, their size included, and their
// centres.
func (r *region) longest() (float64, [2]Vec) {
	// Only the ends of the rows can be farthest apart.
	var ends []Vec
	for i, v := range r.voxels {
		first := i == 0 || r.voxels[i-1] != segment.Voxel{Slice: v.Slice, Row: v.Row, Column: v.Column - 1}
		last := i == len(r.voxels)-1 || r.voxels[i+1] != segment.Voxel{Slice: v.Slice, Row: v.Row, Column: v.Column + 1}
		if first || last {
			ends = append(ends, r.place(v))
		}
	}
	// With the outermost first the search can stop where two places cannot be
	// farther apart than those found, by their distances from the centre.
	from := func(p Vec) float64 { return trunk.Length(trunk.Minus(p, r.centre)) }
	slices.SortStableFunc(ends, func(a, b Vec) int {
		switch da, db := from(a), from(b); {
		case da > db:
			return -1
		case da < db:
			return 1
		}
		return 0
	})
	best, pair := -1.0, [2]Vec{}
	for i, a := range ends {
		reach := from(a)
		if 2*reach < best {
			break
		}
		for _, b := range ends[i:] {
			if reach+from(b) < best {
				break
			}
			if d := trunk.Length(trunk.Minus(a, b)); d > best {
				best, pair = d, [2]Vec{a, b}
			}
		}
	}
	direction := Vec{1, 0, 0}
	if best > 0 {
		direction = trunk.Along(Vec{}, trunk.Minus(pair[1], pair[0]), 1/best)
	}
	return best + r.geometry.Extent(direction), pair
}

// axes are the directions in which the region spreads most, less and least, at
// right angles and of length 1.
func (r *region) axes() [3]Vec {
	var m [3]Vec // the covariance
	for _, v := range r.voxels {
		d := trunk.Minus(r.place(v), r.centre)
		for i := range 3 {
			m[i] = trunk.Along(m[i], d, d[i]/float64(len(r.voxels)))
		}
	}
	return eigen(m)
}

// eigen are the directions of a symmetric matrix by Jacobi's rotations, the one
// with the largest value first.
func eigen(m [3]Vec) [3]Vec {
	turned := [3]Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} // rows are the directions
	for range 24 {
		for _, at := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := at[0], at[1]
			if math.Abs(m[p][q]) < 1e-12 {
				continue
			}
			angle := math.Atan2(2*m[p][q], m[q][q]-m[p][p]) / 2
			c, s := math.Cos(angle), math.Sin(angle)
			for k := range 3 {
				m[k][p], m[k][q] = c*m[k][p]-s*m[k][q], s*m[k][p]+c*m[k][q]
			}
			for k := range 3 {
				m[p][k], m[q][k] = c*m[p][k]-s*m[q][k], s*m[p][k]+c*m[q][k]
				turned[p][k], turned[q][k] = c*turned[p][k]-s*turned[q][k], s*turned[p][k]+c*turned[q][k]
			}
		}
	}
	order := []int{0, 1, 2}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case m[a][a] > m[b][b]:
			return -1
		case m[a][a] < m[b][b]:
			return 1
		}
		return 0
	})
	return [3]Vec{turned[order[0]], turned[order[1]], turned[order[2]]}
}

// surface is the area of the surface by Crofton's formula: the mean number of
// times lines in 13 directions cross it. Counting the faces of voxels would give
// half as much again for a ball.
func (r *region) surface() float64 {
	inside := make(map[segment.Voxel]bool, len(r.voxels))
	for _, v := range r.voxels {
		inside[v] = true
	}
	steps := crossingSteps()
	weights := r.weights(steps)
	area := 0.0
	for i, step := range steps {
		crossings := 0
		for _, v := range r.voxels {
			for sign := -1; sign <= 1; sign += 2 {
				if !inside[segment.Voxel{Slice: v.Slice + sign*step.Slice, Row: v.Row + sign*step.Row, Column: v.Column + sign*step.Column}] {
					crossings++
				}
			}
		}
		// The lines in this direction are as far apart as a voxel is wide across it.
		across := r.geometry.VoxelVolume() / trunk.Length(r.way(step))
		area += 2 * weights[i] * float64(crossings) * across
	}
	return area
}

func (r *region) way(s segment.Voxel) Vec {
	return trunk.Minus(r.geometry.Place(float64(s.Slice), float64(s.Row), float64(s.Column)), r.geometry.Origin)
}

func crossingSteps() []segment.Voxel {
	var out []segment.Voxel
	for i := 14; i < 27; i++ { // the half of the 26 neighbours after the middle one
		out = append(out, segment.Voxel{Slice: i/9 - 1, Row: i/3%3 - 1, Column: i%3 - 1})
	}
	return out
}

// weights are the parts of all directions that lie closest to each step.
func (r *region) weights(steps []segment.Voxel) []float64 {
	unit := make([]Vec, len(steps))
	for i, s := range steps {
		w := r.way(s)
		unit[i] = trunk.Along(Vec{}, w, 1/trunk.Length(w))
	}
	out := make([]float64, len(steps))
	const points = 4000 // spread evenly over a ball along a spiral
	for i := range points {
		z := 1 - (2*float64(i)+1)/points
		turn := float64(i) * math.Pi * (3 - math.Sqrt(5))
		flat := math.Sqrt(1 - z*z)
		d, best := Vec{flat * math.Cos(turn), flat * math.Sin(turn), z}, 0
		for j := range unit {
			if math.Abs(trunk.Dot(unit[j], d)) > math.Abs(trunk.Dot(unit[best], d)) {
				best = j
			}
		}
		out[best] += 1.0 / points
	}
	return out
}
