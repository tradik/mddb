package stonefacts

import (
	"container/heap"
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
)

// ways are the best ways from one cell to all others.
type ways struct {
	// length is that of the way in mm, back the cell before.
	length []float64
	back   []int32
}

// path leads from a cell to where the search started.
func (w *ways) path(from int) []int {
	out := []int{from}
	for w.back[from] >= 0 {
		from = int(w.back[from])
		out = append(out, from)
	}
	return out
}

type stop struct {
	cost float64
	cell int
}

type queue []stop

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(stop)) }
func (q *queue) Pop() any {
	last := (*q)[len(*q)-1]
	*q = (*q)[:len(*q)-1]
	return last
}

// cellAt is the cell so many cells away from another. ok is false outside the lumen.
func (l *lumen) cellAt(from, columns, rows, slices int) (cell int, ok bool) {
	x, y, z := l.grid.Place(from)
	x, y, z = x+columns, y+rows, z+slices
	if x < 0 || y < 0 || z < 0 || x >= l.grid.NX || y >= l.grid.NY || z >= l.grid.NZ {
		return 0, false
	}
	cell = l.grid.Index(x, y, z)
	return cell, l.set[cell]
}

// search finds the ways through the lumen that keep to its middle: a step close
// to the wall costs several times its length.
func (l *lumen) search(ctx context.Context, start int) (*ways, error) {
	const middle = 2 // mm from the wall at which a step costs twice its length
	w := &ways{length: make([]float64, len(l.set)), back: make([]int32, len(l.set))}
	cost := make([]float64, len(l.set))
	for i := range cost {
		cost[i], w.back[i] = math.Inf(1), -1
	}
	cost[start] = 0
	open := queue{{0, start}}
	steps := crossingSteps()
	for n := 0; len(open) > 0; n++ {
		if n%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		at := heap.Pop(&open).(stop)
		if at.cost > cost[at.cell] {
			continue
		}
		for i := range 2 * len(steps) {
			s, sign := steps[i/2], 1-2*(i%2)
			next, ok := l.cellAt(at.cell, sign*s.Column, sign*s.Row, sign*s.Slice)
			if !ok {
				continue
			}
			mm := trunk.Length(Vec{float64(s.Column) * l.grid.Size[0], float64(s.Row) * l.grid.Size[1], float64(s.Slice) * l.grid.Size[2]})
			near := middle / (l.radius[next] + 0.1)
			if c := at.cost + mm*(1+near*near); c < cost[next] {
				cost[next], w.length[next] = c, w.length[at.cell]+mm
				w.back[next] = int32(at.cell) // #nosec G115 -- a box around a kidney has far fewer cells than 2^31
				heap.Push(&open, stop{c, next})
			}
		}
	}
	return w, nil
}
