package vessels

import (
	"container/heap"
	"context"
)

// reached is a cell on the way outwards.
type reached struct {
	cost, length float64
	cell, from   int32
}

type front []reached

func (q front) Len() int { return len(q) }
func (q front) Less(i, j int) bool {
	if q[i].cost != q[j].cost {
		return q[i].cost < q[j].cost
	}
	return q[i].cell < q[j].cell
}
func (q front) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *front) Push(v any)   { *q = append(*q, v.(reached)) }
func (q *front) Pop() any {
	last := (*q)[len(*q)-1]
	*q = (*q)[:len(*q)-1]
	return last
}

// spread finds for every cell that is connected with the roots the way from them
// that keeps to the middle, in the order in which they are reached.
func (f *forest) spread(ctx context.Context, roots []int32) (map[int32]reached, []int32, error) {
	done := map[int32]reached{}
	var order []int32
	q := &front{}
	for _, r := range roots {
		heap.Push(q, reached{0, 0, r, -1})
	}
	for q.Len() > 0 {
		at := heap.Pop(q).(reached)
		if _, ok := done[at.cell]; ok {
			continue
		}
		if len(order)%4096 == 0 && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		done[at.cell] = at
		order = append(order, at.cell)
		f.around(at.cell, func(j int32, mm float64) {
			if !f.set[j] {
				return
			}
			if _, ok := done[j]; !ok {
				r := f.radius(j)
				heap.Push(q, reached{at.cost + mm*(0.05+1/(r*r)), at.length + mm, j, at.cell})
			}
		})
	}
	return done, order, nil
}
