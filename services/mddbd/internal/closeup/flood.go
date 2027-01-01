package closeup

import (
	"math"

	"mddb/internal/cells"
)

// Unreached is the way to a cell that cannot be reached.
var Unreached = float32(math.Inf(1))

// way leads to one of the 26 cells around another.
type way struct {
	dx, dy, dz int
	mm         float64
}

var ways = func() (all []way) {
	for n := range 27 {
		if w := (way{dx: n%3 - 1, dy: n/3%3 - 1, dz: n/9 - 1}); n != 13 {
			w.mm = math.Sqrt(float64(w.dx*w.dx + w.dy*w.dy + w.dz*w.dz))
			all = append(all, w)
		}
	}
	return all
}()

// Around calls visit with the up to 26 cells around one and their distances, for a
// grid of cubic cells.
func Around(g *cells.Grid, i int, visit func(j int, mm float64)) {
	x, y, z := g.Place(i)
	for _, w := range ways {
		nx, ny, nz := x+w.dx, y+w.dy, z+w.dz
		if nx >= 0 && ny >= 0 && nz >= 0 && nx < g.NX && ny < g.NY && nz < g.NZ {
			visit(g.Index(nx, ny, nz), w.mm*g.Size[0])
		}
	}
}

// front holds the cells from which the ways go on, in waves by their length.
type front struct {
	step  float64
	waves [][]int32
}

// wave is the number of the wave for a way of the given length.
func (f *front) wave(mm float32) int { return int(float64(mm)/f.step + 0.5) }

// add puts a cell in the wave for the length of its way.
func (f *front) add(cell int, mm float32) {
	at := f.wave(mm)
	for len(f.waves) <= at {
		f.waves = append(f.waves, nil)
	}
	f.waves[at] = append(f.waves[at], int32(cell)) // #nosec G115 -- a cell of the grid
}

// Ways are the lengths of the shortest ways through set from some of its cells.
// They are followed in steps of a tenth of a cell.
func Ways(g *cells.Grid, set []bool, from []int32) []float32 {
	out := make([]float32, len(set))
	for i := range out {
		out[i] = Unreached
	}
	for _, i := range from {
		out[i] = 0
	}
	open := front{step: g.Size[0] / 10, waves: [][]int32{from}}
	for n := 0; n < len(open.waves); n++ {
		for _, i := range open.waves[n] {
			if open.wave(out[i]) != n {
				continue // reached on a shorter way
			}
			Around(g, int(i), func(j int, mm float64) {
				next := out[i] + float32(mm)
				if !set[j] || next >= out[j] {
					return
				}
				out[j] = next
				open.add(j, next)
			})
		}
		open.waves[n] = nil
	}
	return out
}

// Parts lists the parts of set that hang together over sides, edges or corners.
// It empties set.
func Parts(g *cells.Grid, set []bool) [][]int32 {
	var out [][]int32
	for i := range set {
		if !set[i] {
			continue
		}
		set[i] = false
		part := []int32{int32(i)} // #nosec G115 -- a cell of the grid
		for next := 0; next < len(part); next++ {
			Around(g, int(part[next]), func(j int, _ float64) {
				if set[j] {
					set[j] = false
					part = append(part, int32(j)) // #nosec G115 -- as above
				}
			})
		}
		out = append(out, part)
	}
	return out
}
