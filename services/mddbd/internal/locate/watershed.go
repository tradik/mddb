package locate

// Bones that touch are told apart by the gap of the joint between them: from a
// marker inside each, regions grow along the bone and meet where the way is
// hardest, which is in the dark line between two dense surfaces.

const (
	// A cell darker than what lies on both sides of it costs more to enter, one
	// step for every gapStepHU beyond gapFromHU, gapMost at most.
	gapFromHU, gapStepHU = 40, 2
	gapMost              = 200
)

// wave is what spread knows of the cells while it runs.
type wave struct {
	*grid
	set, marked []bool
	owner       []uint8
	cost        []int32
	// waiting are the cells by cost, in a ring that is longer than any step.
	waiting [gapMost + 2][]int32
	allowed func(cell int, owner uint8) bool
}

// spread gives every cell of set the marker that is reached the easiest way.
// owner has the number of a marker, from 1 on, in the cells of the markers, and 0
// elsewhere; late says how many steps after the others an owner sets out, at most
// gapMost. A cell for which allowed is false is not given that owner.
func (g *grid) spread(set []bool, owner []uint8, late map[uint8]int32, allowed func(cell int, owner uint8) bool) {
	const never = 1 << 30
	w := &wave{grid: g, set: set, marked: make([]bool, len(set)), owner: owner, cost: make([]int32, len(set)), allowed: allowed}
	for i, o := range owner {
		if w.cost[i] = never; o > 0 {
			w.cost[i], w.marked[i] = late[o], true
			w.waiting[late[o]] = append(w.waiting[late[o]], int32(i)) // #nosec G115 -- a grid of a body has far fewer cells than 2^31
		}
	}
	for at, empty := int32(0), 0; empty < len(w.waiting); at++ {
		now := &w.waiting[int(at)%len(w.waiting)]
		if empty++; len(*now) > 0 {
			empty = 0
		}
		for n := 0; n < len(*now); n++ {
			if from := (*now)[n]; w.cost[from] == at {
				w.leave(int(from), at)
			}
		}
		*now = (*now)[:0]
	}
}

// leave offers the owner of a cell that was reached at a cost to its neighbours.
func (w *wave) leave(from int, at int32) {
	w.Neighbours(from, func(j int) {
		if !w.set[j] || w.marked[j] || w.cost[j] <= at+1 || !w.allowed(j, w.owner[from]) {
			return
		}
		if c := at + 1 + w.gap(j); c < w.cost[j] {
			w.cost[j], w.owner[j] = c, w.owner[from]
			slot := &w.waiting[int(c)%len(w.waiting)]
			*slot = append(*slot, int32(j)) // #nosec G115 -- as above
		}
	})
}

// gapLines are half of the directions to the cells around one.
var gapLines = func() (lines [][3]int) {
	for i := 14; i < 27; i++ {
		lines = append(lines, [3]int{i%3 - 1, i/3%3 - 1, i/9 - 1})
	}
	return lines
}()

// gap is what entering a cell costs beyond a step.
func (g *grid) gap(i int) int32 {
	x, y, z := g.Place(i)
	deepest := 0
	for _, d := range gapLines {
		for reach := 2; reach <= 3; reach++ {
			a, b := [3]int{x + reach*d[0], y + reach*d[1], z + reach*d[2]}, [3]int{x - reach*d[0], y - reach*d[1], z - reach*d[2]}
			if g.holds(a[0], a[1], a[2]) && g.holds(b[0], b[1], b[2]) {
				deepest = max(deepest, int(min(g.values[g.Index(a[0], a[1], a[2])], g.values[g.Index(b[0], b[1], b[2])]))-int(g.values[i]))
			}
		}
	}
	return int32(min(gapMost, max(0, deepest-gapFromHU)/gapStepHU)) // #nosec G115 -- at most gapMost
}
