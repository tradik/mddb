package bowel

import (
	"math"
	"mddb/internal/cells"
)

// patch is the part of the scene around some cells, with a margin of a cell.
type patch struct {
	*scene
	grid cells.Grid
	from [3]int
	set  []bool
	// depth is the distance of every cell of the set to the next one outside.
	depth []float32
	ways  []way
}

// patchOf cuts out the surroundings of some cells.
func (c *scene) patchOf(part []int32, margin int) *patch {
	n := [3]int{c.grid.NX, c.grid.NY, c.grid.NZ}
	low, high := n, [3]int{}
	for _, i := range part {
		x, y, z := c.grid.Place(int(i))
		for axis, v := range [3]int{x, y, z} {
			low[axis], high[axis] = min(low[axis], v), max(high[axis], v)
		}
	}
	for axis := range n {
		low[axis], high[axis] = max(0, low[axis]-margin), min(n[axis]-1, high[axis]+margin)
	}
	p := &patch{scene: c, from: low, grid: cells.Grid{NX: high[0] - low[0] + 1, NY: high[1] - low[1] + 1, NZ: high[2] - low[2] + 1, Size: c.grid.Size}, ways: waysOf(c.grid.Size)}
	p.set = make([]bool, p.grid.Count())
	for _, i := range part {
		p.set[p.inner(i)] = true
	}
	return p
}

// inner is the number of a cell of the scene in the patch, outer the inverse.
func (p *patch) inner(i int32) int32 {
	x, y, z := p.scene.grid.Place(int(i))
	return int32(p.grid.Index(x-p.from[0], y-p.from[1], z-p.from[2])) // #nosec G115 -- a cell of the patch
}

func (p *patch) outer(i int32) int32 {
	x, y, z := p.grid.Place(int(i))
	return int32(p.scene.grid.Index(x+p.from[0], y+p.from[1], z+p.from[2])) // #nosec G115 -- a cell of the scene
}

func (p *patch) where(i int32) Vec { return p.place(int(p.outer(i))) }

// way leads to a cell next to another.
type way struct {
	dx, dy, dz int
	mm         float64
}

// waysOf are the 26 ways to the cells around one.
func waysOf(size [3]float64) (all []way) {
	for n := range 27 {
		if w := (way{dx: n%3 - 1, dy: n/3%3 - 1, dz: n/9 - 1}); n != 13 {
			w.mm = math.Sqrt(float64(w.dx*w.dx)*size[0]*size[0] + float64(w.dy*w.dy)*size[1]*size[1] + float64(w.dz*w.dz)*size[2]*size[2])
			all = append(all, w)
		}
	}
	return all
}

// around calls visit with the cells of the set around a cell and their distance.
func (p *patch) around(i int32, visit func(j int32, mm float64)) {
	x, y, z := p.grid.Place(int(i))
	inner := x > 0 && y > 0 && z > 0 && x < p.grid.NX-1 && y < p.grid.NY-1 && z < p.grid.NZ-1
	for k := range p.ways {
		w := &p.ways[k]
		nx, ny, nz := x+w.dx, y+w.dy, z+w.dz
		if !inner && (nx < 0 || ny < 0 || nz < 0 || nx >= p.grid.NX || ny >= p.grid.NY || nz >= p.grid.NZ) {
			continue
		}
		if j := p.grid.Index(nx, ny, nz); p.set[j] {
			visit(int32(j), w.mm) // #nosec G115 -- a cell of the patch
		}
	}
}
