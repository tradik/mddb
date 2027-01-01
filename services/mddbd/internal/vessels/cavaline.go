package vessels

import (
	"context"
	"math"
)

// findCava looks for the vena cava to the right of the aorta: the line through
// round things that goes on longest and changes least. It is nil when none is
// long and clear enough.
func (w *work) findCava(ctx context.Context) (*cavaTrack, error) {
	top, bottom := w.aortaAt(math.Inf(1)), w.aortaAt(math.Inf(-1))
	n := int((top[2]-bottom[2])/cavaPlaneMm) + 1
	planes := make([][]round, n)
	step := max(cavaEdgeHu, 3*w.noise)
	err := parallel(ctx, n, func(k int) {
		at := w.aortaAt(top[2] - float64(k)*cavaPlaneMm)
		for dx := -float64(cavaFar); dx <= -cavaNear; dx += cavaTryMm {
			for dy := -float64(cavaFront); dy <= cavaBack; dy += cavaTryMm {
				r, ok := w.roundAt(Vec{at[0] + dx, at[1] + dy, at[2]}, step)
				if ok && inFrontOf(at, r.at) && !w.lattice.in(w.trunkSet, r.at) && !known(planes[k], r) {
					planes[k] = append(planes[k], r)
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	line := w.bestLine(planes)
	t := &cavaTrack{sections: line}
	if float64(len(line)-1)*cavaPlaneMm < cavaLeastMm {
		return nil, nil //nolint:nilnil // not found is a result
	}
	var values []float64
	for i := range line {
		t.clear += line[i].clear / float64(len(line))
		values = append(values, line[i].hu)
	}
	t.hu, t.spread = quantile(values, 0.5), spread(values)
	return t, nil
}

// inFrontOf reports whether a place lies where the vena cava can, relative to the
// aorta.
func inFrontOf(aorta, at Vec) bool {
	dx, dy := aorta[0]-at[0], at[1]-aorta[1]
	return dx >= cavaNear && dx <= cavaFar && dy >= -cavaFront && dy <= cavaBack
}

func known(list []round, r round) bool {
	for i := range list {
		if distance(list[i].at, r.at) < 2 && math.Abs(list[i].radius-r.radius) < 1.5 {
			return true
		}
	}
	return false
}

// lineStep is the best line that ends at a round thing: its sum, and the
// cross-section and the number of the round thing before, -1 for none.
type lineStep struct {
	sum  float64
	from [2]int
}

// bestLine picks one round thing in every cross-section so that the sum of how
// well they show, less how much they change, is largest.
func (w *work) bestLine(planes [][]round) []round {
	steps := make([][]lineStep, len(planes))
	best, end := 0.0, [2]int{-1, -1}
	for k := range planes {
		steps[k] = make([]lineStep, len(planes[k]))
		for i := range planes[k] {
			r := &planes[k][i]
			aorta := w.aortaAt(r.at[2])
			away := math.Hypot(aorta[0]-cavaExpectX-r.at[0], aorta[1]-expectY-r.at[1])
			s := stepBefore(planes, steps, k, r)
			s.sum += r.clear - 0.35 - r.rough - 0.01*away
			steps[k][i] = s
			if s.sum > best {
				best, end = s.sum, [2]int{k, i}
			}
		}
	}
	var line []round
	for at := end; at[0] >= 0; at = steps[at[0]][at[1]].from {
		line = append([]round{planes[at[0]][at[1]]}, line...)
	}
	return line
}

// stepBefore is the best way to a round thing of cross-section k from those of
// the cross-sections before.
func stepBefore(planes [][]round, steps [][]lineStep, k int, r *round) lineStep {
	s := lineStep{from: [2]int{-1, -1}}
	for back := 1; back <= min(cavaSkip, k); back++ {
		for j := range planes[k-back] {
			b := &planes[k-back][j]
			moved, grown := math.Hypot(b.at[0]-r.at[0], b.at[1]-r.at[1]), math.Abs(b.radius-r.radius)
			if moved > 1.5+1.5*float64(back) || grown > 3 {
				continue
			}
			if sum := steps[k-back][j].sum - 0.08*moved - 0.08*grown - 0.1*float64(back-1); sum > s.sum {
				s = lineStep{sum, [2]int{k - back, j}}
			}
		}
	}
	return s
}

// holds reports whether a place lies inside the outline, grown by some mm.
func (t *cavaTrack) holds(p Vec, more float64) bool {
	n := len(t.sections)
	if n == 0 || p[2] > t.sections[0].at[2]+cavaPlaneMm/2 || p[2] < t.sections[n-1].at[2]-cavaPlaneMm/2 {
		return false
	}
	// The sections run downwards, and some may be missing between them.
	low, high := 0, n-1
	for low < high {
		if mid := (low + high) / 2; t.sections[mid].at[2] <= p[2] {
			high = mid
		} else {
			low = mid + 1
		}
	}
	if low > 0 && t.sections[low-1].at[2]-p[2] < p[2]-t.sections[low].at[2] {
		low--
	}
	r := &t.sections[low]
	dx, dy := p[0]-r.at[0], p[1]-r.at[1]
	away := math.Hypot(dx, dy)
	i := int(math.Round(math.Atan2(dy, dx)/(2*math.Pi)*cavaRays)+cavaRays) % cavaRays
	return away <= r.radii[i]+more
}
