package aorta

import (
	"math"
	"slices"
)

// outline is the outer wall in a cross-section: a distance from the middle for
// every ray.
type outline struct {
	radii [rays]float64
	// edge is how clearly the wall shows there, 0 to 1.
	edge [rays]float64
}

const (
	leastRadius = 2.5 // mm
	// wallMm is the thickness of a usual wall as a scan shows it.
	wallMm = 1.5
	// What speaks for the outer wall: the drop to the fat around it counts 1, the
	// following count less.
	lumenWeight  = 0.6
	boneWeight   = 0.6
	valleyWeight = 1.2
	// crossed is the cost of a wall beyond fat: that is the edge of a neighbour.
	crossed = 1.0
	// moveCost is the cost of a step to a neighbouring ray, by its square.
	moveCost = 0.03
	// maxMove is the largest one, in samples.
	maxMove = 2
	// clearEdge is from which edge on the wall counts as seen.
	clearEdge = 0.3
)

// withoutGas closes small bubbles inside the vessel. Lung and bowel begin farther
// out or are wider, and fat is denser.
func (t *tissue) withoutGas(line []float64) []float64 {
	const widest = 12 // samples: 6 mm
	for k := 1; float64(k)*radiusStep < t.prior-1 && k < len(line); k++ {
		if line[k] >= noBlood {
			continue
		}
		end := k
		for end < len(line) && line[end] < noBlood {
			end++
		}
		if end-k > widest || end == len(line) || slices.Min(line[k:end]) >= gasValue {
			return line
		}
		out := append([]float64(nil), line...)
		for i := k; i < end; i++ {
			out[i] = t.lumen
		}
		return out
	}
	return line
}

// trace finds the closed line around the middle with the most of an edge on it
// and the fewest turns.
func (t *tissue) trace(p *patch, withWall bool) *outline {
	least := int(leastRadius / radiusStep)
	costs := make([]float64, rays*p.n)
	strength := make([]float64, rays*p.n)
	for i := range rays {
		copy(strength[i*p.n:], t.edges(t.withoutGas(p.ray(i)), withWall))
		for k := range p.n {
			beside := math.Abs(float64(k)*radiusStep-t.prior) / (0.5 * t.prior)
			costs[i*p.n+k] = 1 - strength[i*p.n+k] + t.priorCost*min(2, beside)
		}
	}
	o := &outline{}
	for i, k := range cheapest(costs, p.n, least) {
		o.radii[i], o.edge[i] = float64(k)*radiusStep, clamped(strength[i*p.n+k], 0, 1)
	}
	return o
}

// cheapest is the sample on every ray where the closed line with the least costs
// crosses it. There are n samples on a ray, and the line begins at least at one of
// them.
func cheapest(costs []float64, n, least int) (out [rays]int) {
	// Two rounds and a half: the middle one no longer depends on where it began.
	const steps, first, end = rays*5/2 + 1, rays / 2, rays * 3 / 2
	// totals has the costs up to every sample, step after step, with room for a
	// move beyond both ends.
	wide := n + 2*maxMove
	totals, never := make([]float64, (steps+1)*wide), make([]float64, wide)
	for k := range never {
		never[k] = math.Inf(1)
	}
	for step := range steps {
		before, now := totals[step*wide:(step+1)*wide], totals[(step+1)*wide:(step+2)*wide]
		copy(now, never)
		for k := least; k < n; k++ {
			at := k + maxMove
			now[at] = costs[step%rays*n+k] +
				min(before[at], before[at-1]+moveCost, before[at+1]+moveCost, before[at-2]+4*moveCost, before[at+2]+4*moveCost)
		}
	}
	// And back along the cheapest way.
	from := func(step, k, reach int, cost float64) int {
		now, best, low := totals[(step+1)*wide+maxMove:], k, math.Inf(1)
		for m := max(least, k-reach); m <= min(n-1, k+reach); m++ {
			if v := now[m] + cost*float64((m-k)*(m-k)); v < low {
				best, low = m, v
			}
		}
		return best
	}
	k := from(steps-1, least, n, 0)
	for step := steps - 2; step >= first; step-- {
		if k = from(step, k, maxMove, moveCost); step < end {
			out[step%rays] = k
		}
	}
	return out
}
