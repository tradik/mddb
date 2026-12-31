package vessels

import (
	"cmp"
	"slices"
)

// seg is a part of a course between two nodes.
type seg struct {
	course, first, last int // stations
	parent              int // the segment before it, -1 for the trunk
	generation          int
	// from and to are nodes.
	from, to    int
	name, basis string
}

// addNode adds a node at a place.
func (t *tree) addNode(kind string, at Vec) int {
	t.nodes = append(t.nodes, Node{ID: len(t.nodes), Kind: kind, Centre: t.work.place(at)})
	return len(t.nodes) - 1
}

// divide cuts the courses into segments at every branch.
func (t *tree) divide() {
	children := map[int][]int{}
	for i := range t.courses {
		if c := &t.courses[i]; !c.dead {
			children[c.parent] = append(children[c.parent], i)
			c.end = t.finish(c)
		}
	}
	var walk func(i, parent, generation, node int)
	walk = func(i, parent, generation, node int) {
		c := &t.courses[i]
		mine := slices.Clone(children[i])
		slices.SortStableFunc(mine, func(a, b int) int { return cmp.Compare(t.courses[a].joint, t.courses[b].joint) })
		first := 0
		for first < len(c.stations) {
			last, kind := len(c.stations)-1, NodeEnd
			if len(mine) > 0 {
				// A branch at the very origin belongs to a segment of its own length.
				last, kind = max(first+1, t.courses[mine[0]].joint), NodeBranch
				last = min(last, len(c.stations)-1)
			}
			end := t.addNode(kind, c.stations[last].at)
			own := len(t.segments)
			t.segments = append(t.segments, seg{course: i, first: first, last: last, parent: parent, generation: generation, from: node, to: end})
			for len(mine) > 0 && t.courses[mine[0]].joint <= last {
				walk(mine[0], own+t.offset, generation+1, end)
				mine = mine[1:]
			}
			if last == len(c.stations)-1 {
				break
			}
			parent, node, generation, first = own+t.offset, end, generation+1, last
		}
	}
	for _, i := range children[-1] {
		// With a trunk that is segment 0, without one there is none before it.
		walk(i, t.offset-1, 1, t.addNode(NodeOrigin, t.courses[i].stations[0].at))
	}
}

// ends reports whether a segment is the last one of its course.
func (t *tree) ends(s *seg) bool { return s.last == len(t.courses[s.course].stations)-1 }

// stationsOf are those of a segment.
func (t *tree) stationsOf(s *seg) []station { return t.courses[s.course].stations[s.first : s.last+1] }

// below calls visit with a segment and all that come from it.
func (t *tree) below(i int, visit func(int)) {
	visit(i)
	for j := range t.segments {
		if t.segments[j].parent == i+t.offset {
			t.below(j, visit)
		}
	}
}
