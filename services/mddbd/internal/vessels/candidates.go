package vessels

import "context"

const (
	// levelPart is where between soft tissue and blood the lowest density of a
	// vessel lies. A thin one is less dense than the blood in it.
	levelPart = 0.4
	// aroundMm is how far around a cell its surroundings reach.
	aroundMm = 12
)

// candidates are the cells that may be blood of a system: denser than the level,
// denser than halfway from their surroundings to the blood, and no obstacle.
func (w *work) candidates(ctx context.Context, blood, level float64, blocked []uint8, trunkSet []bool) ([]bool, error) {
	l := w.lattice
	around := make([]int16, l.Count())
	for i, v := range l.values {
		// The trunk and what is denser than blood would hide the vessels beside it.
		if around[i] = v; trunkSet[i] || blocked[i] == isBone || float64(v) > blood+denseAbove {
			around[i] = int16(w.soft)
		}
	}
	if err := l.blur(ctx, around, int(aroundMm/l.Size[0])); err != nil {
		return nil, err
	}
	set := make([]bool, l.Count())
	for i, v := range l.values {
		hu := float64(v)
		set[i] = blocked[i] == free && !trunkSet[i] && hu >= level && hu >= (blood+float64(around[i]))/2
	}
	return set, nil
}

// blur replaces every value by the mean over a cube of reach cells to each side.
func (l *lattice) blur(ctx context.Context, values []int16, reach int) error {
	plane := l.NX * l.NY
	for _, axis := range []struct{ n, step, lines int }{{l.NX, 1, l.NY}, {l.NY, l.NX, l.NX}} {
		err := l.slices(ctx, func(z int) {
			for line := range axis.lines {
				start := z*plane + line*l.NX
				if axis.step != 1 {
					start = z*plane + line
				}
				average(values[start:], axis.n, axis.step, reach)
			}
		})
		if err != nil {
			return err
		}
	}
	return parallel(ctx, l.NY, func(y int) {
		for x := range l.NX {
			average(values[y*l.NX+x:], l.NZ, plane, reach)
		}
	})
}

// average runs a mean over n values that lie a step apart.
func average(values []int16, n, step, reach int) {
	before := make([]int32, n+1)
	for i := range n {
		before[i+1] = before[i] + int32(values[i*step])
	}
	for i := range n {
		from, to := max(0, i-reach), min(n, i+reach+1)
		values[i*step] = int16((before[to] - before[from]) / int32(to-from)) // #nosec G115 -- a mean of int16 values
	}
}
