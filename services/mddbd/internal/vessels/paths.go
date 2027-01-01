package vessels

import (
	"context"
	"math"
	"slices"
)

const (
	// leastCourseMm is the shortest course that is followed; shorter ones are
	// roughness of a wall.
	leastCourseMm = 8.0
	// maxCourses bounds the number of courses of a system.
	maxCourses = 400
	// sideways are the cells around the line of a course that belong to it, as a
	// multiple of its radius and mm on top.
	sidewaysTimes, sidewaysMm = 1.4, 1.8
	// besideLine is the part of the radius around a line in which another one joins
	// it.
	besideLine = 0.6
)

// path is a line of cells from the trunk, or from another path, to an end.
type path struct {
	cells []int32
	// parent is the path it leaves, -1 for the trunk, and joint the index of the
	// cell there.
	parent, joint int
	gap           float64 // mm without contrast agent before it
}

// forest turns sets of cells into lines, one after the other.
type forest struct {
	l     *lattice
	set   []bool
	depth []float32 // square of the distance to the surface
	// owner is the path that a cell of a line, or one close to it, belongs to, by
	// its cell: in a wide vessel two lines can run side by side.
	owner map[int32][2]int
	paths []path
	// covered are cells beside a line that was followed.
	covered   []bool
	truncated bool
}

func newForest(l *lattice, set []bool) *forest {
	return &forest{l: l, set: set, depth: l.Distances(set, true), owner: map[int32][2]int{}, covered: make([]bool, len(set))}
}

func (f *forest) radius(i int32) float64 {
	return max(f.l.Size[0]/2, math.Sqrt(float64(f.depth[i]))-f.l.Size[0]/2)
}

// around calls visit with the 26 cells around one, and their distance.
func (f *forest) around(i int32, visit func(j int32, mm float64)) {
	x, y, z := f.l.Place(int(i))
	for dz := max(0, z-1); dz <= min(f.l.NZ-1, z+1); dz++ {
		for dy := max(0, y-1); dy <= min(f.l.NY-1, y+1); dy++ {
			for dx := max(0, x-1); dx <= min(f.l.NX-1, x+1); dx++ {
				n := abs(dx-x) + abs(dy-y) + abs(dz-z)
				if n > 0 {
					visit(int32(f.l.Index(dx, dy, dz)), f.l.Size[0]*math.Sqrt(float64(n))) // #nosec G115 -- far fewer cells than 2^31
				}
			}
		}
	}
}

func abs(v int) int { return max(v, -v) }

// contacts are the cells of the set beside the trunk: one for every place where
// something leaves it, the one deepest inside.
func (f *forest) contacts(trunkSet []bool) []int32 {
	beside := f.beside(trunkSet)
	var roots []int32
	for _, i := range sortedKeys(beside) {
		if beside[i] {
			roots = append(roots, f.deepest(f.takeGroup(beside, i)))
		}
	}
	return roots
}

// beside are the cells of the set that have a neighbour in the trunk.
func (f *forest) beside(trunkSet []bool) map[int32]bool {
	beside := map[int32]bool{}
	for i, in := range f.set {
		if !in {
			continue
		}
		f.l.Neighbours(i, func(j int) {
			if trunkSet[j] {
				beside[int32(i)] = true // #nosec G115 -- far fewer cells than 2^31
			}
		})
	}
	return beside
}

// takeGroup are the cells connected with the first one. They are set to false.
func (f *forest) takeGroup(cells map[int32]bool, first int32) []int32 {
	cells[first] = false
	group := []int32{first}
	for next := 0; next < len(group); next++ {
		f.around(group[next], func(j int32, _ float64) {
			if cells[j] {
				cells[j] = false
				group = append(group, j)
			}
		})
	}
	return group
}

// deepest is the cell of a group with the largest depth, and of equal ones the one
// nearest to the middle.
func (f *forest) deepest(group []int32) int32 {
	var middle Vec
	for _, j := range group {
		p := f.l.middle(int(j))
		for axis := range middle {
			middle[axis] += p[axis] / float64(len(group))
		}
	}
	best, value := group[0], math.Inf(-1)
	for _, j := range group {
		if v := f.radius(j) - 0.3*distance(f.l.middle(int(j)), middle); v > value {
			best, value = j, v
		}
	}
	return best
}

func sortedKeys(m map[int32]bool) []int32 {
	out := make([]int32, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// follow adds the lines from the roots to all ends. parent and joint are what the
// roots hang on, gap the distance to it.
func (f *forest) follow(ctx context.Context, roots []int32, parent, joint int, gap float64) error {
	done, order, err := f.spread(ctx, roots)
	if err != nil {
		return err
	}
	slices.SortStableFunc(order, func(a, b int32) int {
		switch la, lb := done[a].length, done[b].length; {
		case la > lb:
			return -1
		case la < lb:
			return 1
		}
		return int(a - b)
	})
	for _, end := range order {
		if f.covered[end] {
			continue
		}
		if len(f.paths) == maxCourses {
			f.truncated = true
			break
		}
		p := path{parent: parent, joint: joint, gap: gap}
		if f.trace(&p, done, end) < leastCourseMm {
			f.covered[end] = true
			continue
		}
		slices.Reverse(p.cells)
		f.claim(p.cells)
		f.paths = append(f.paths, p)
	}
	return nil
}

// trace adds the cells from an end back to a line that was followed before, or to
// a root, and gives the length of the part that no line covers.
func (f *forest) trace(p *path, done map[int32]reached, end int32) (fresh float64) {
	for at := end; at >= 0; at = done[at].from {
		if owner, ok := f.owner[at]; ok {
			p.parent, p.joint, p.gap = owner[0], owner[1], 0
			break
		}
		if !f.covered[at] {
			fresh = done[end].length - done[at].length
		}
		p.cells = append(p.cells, at)
	}
	return fresh
}

// claim gives the cells of the next path, and those close to them, to that path.
func (f *forest) claim(cells []int32) {
	for i, cell := range cells {
		f.owner[cell] = [2]int{len(f.paths), i}
	}
	for i, cell := range cells {
		f.l.ball(f.l.middle(int(cell)), besideLine*f.radius(cell), func(j int, _ float64) {
			if _, ok := f.owner[int32(j)]; !ok { // #nosec G115 -- far fewer cells than 2^31
				f.owner[int32(j)] = [2]int{len(f.paths), i} // #nosec G115 -- as above
			}
		})
		f.l.ball(f.l.middle(int(cell)), sidewaysTimes*f.radius(cell)+sidewaysMm, func(j int, _ float64) { f.covered[j] = true })
	}
}
