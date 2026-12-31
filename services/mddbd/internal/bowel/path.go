package bowel

import (
	"container/heap"
	"math"
)

type stop struct {
	cost float32
	cell int32
}

type stops []stop

func (s stops) Len() int           { return len(s) }
func (s stops) Less(i, j int) bool { return s[i].cost < s[j].cost }
func (s stops) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }
func (s *stops) Push(x any)        { *s = append(*s, x.(stop)) }
func (s *stops) Pop() any {
	last := (*s)[len(*s)-1]
	*s = (*s)[:len(*s)-1]
	return last
}

const unreached = float32(math.MaxFloat32)

// spread finds the shortest ways through the set from some cells. centred makes
// ways along the wall longer, so that the shortest one runs in the middle.
func (p *patch) spread(from []int32, centred bool) (cost []float32, before []int32) {
	cost, before = make([]float32, len(p.set)), make([]int32, len(p.set))
	for i := range cost {
		cost[i], before[i] = unreached, -1
	}
	queue := make(stops, 0, len(from))
	for _, i := range from {
		cost[i] = 0
		queue = append(queue, stop{0, i})
	}
	for len(queue) > 0 {
		at := heap.Pop(&queue).(stop)
		if at.cost > cost[at.cell] {
			continue
		}
		p.around(at.cell, func(j int32, mm float64) {
			way := float32(mm)
			if centred {
				way = float32(mm / (0.1 + float64(p.depth[j])))
			}
			if next := at.cost + way; next < cost[j] {
				cost[j], before[j] = next, at.cell
				heap.Push(&queue, stop{next, j})
			}
		})
	}
	return cost, before
}

const (
	// leastPathMm is the least length of a path, and leastBranchMm that of a
	// branch. Shorter ones end in the pouches between the folds of the large bowel.
	leastPathMm, leastBranchMm = 20, 45
	// coverPart and coverMm are how far from a path cells belong to it.
	coverPart, coverMm = 1.5, 7
	mostPaths          = 16
)

// farthest is the cell with the highest cost that is not covered.
func farthest(cost []float32, covered []bool) (at int32, most float32) {
	at = -1
	for i, v := range cost {
		if v != unreached && v > most && !covered[i] {
			at, most = int32(i), v // #nosec G115 -- a cell of the patch
		}
	}
	return at, most
}

// paths finds the middle lines of a connected set: the longest one first, and
// then the branches.
func (p *patch) paths() [][]Vec {
	p.depth = p.grid.Distances(p.set, true) // squares, which favour the middle
	start := int32(-1)
	for i, in := range p.set {
		if in {
			start = int32(i) // #nosec G115 -- a cell of the patch
			break
		}
	}
	covered := make([]bool, len(p.set))
	cost, _ := p.spread([]int32{start}, false)
	if far, _ := farthest(cost, covered); far >= 0 {
		start = far
	}
	sources := []int32{start}
	var out [][]Vec
	for len(out) < mostPaths {
		cost, _ = p.spread(sources, false)
		end, length := farthest(cost, covered)
		if end < 0 || float64(length) < leastPathMm || len(out) > 0 && length < leastBranchMm {
			break
		}
		_, before := p.spread(sources, true)
		var way []int32
		for i := end; i >= 0; i = before[i] {
			way = append(way, i)
		}
		line := make([]Vec, len(way))
		for k, i := range way {
			line[k] = p.where(i)
			p.cover(covered, i)
		}
		out = append(out, line)
		if len(out) == 1 {
			sources = nil
		}
		sources = append(sources, way...)
	}
	return out
}

// cover marks the cells around a place of a path.
func (p *patch) cover(covered []bool, i int32) {
	reach := coverPart*math.Sqrt(float64(p.depth[i])) + coverMm
	x, y, z := p.grid.Place(int(i))
	var n [3]int
	for axis, size := range p.grid.Size {
		n[axis] = int(reach / size)
	}
	for k := max(0, z-n[2]); k <= min(p.grid.NZ-1, z+n[2]); k++ {
		for j := max(0, y-n[1]); j <= min(p.grid.NY-1, y+n[1]); j++ {
			for m := max(0, x-n[0]); m <= min(p.grid.NX-1, x+n[0]); m++ {
				d := math.Hypot(math.Hypot(float64(m-x)*p.grid.Size[0], float64(j-y)*p.grid.Size[1]), float64(k-z)*p.grid.Size[2])
				if d <= reach {
					covered[p.grid.Index(m, j, k)] = true
				}
			}
		}
	}
}
