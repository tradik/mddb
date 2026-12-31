package aorta

import (
	"math"
	"sort"
)

// grid is a cross-section in squares.
type grid struct {
	n      int // on a side
	values []float64
	// beyond is the distance in mm from the outline, below 0 inside.
	beyond []float64
}

func (g *grid) place(i int) (u, v float64) {
	half := float64(g.n-1) / 2
	return (float64(i%g.n) - half) * gridMm, (float64(i/g.n) - half) * gridMm
}

func (f *field) gridAt(s *section, reach float64) *grid {
	g := &grid{n: 2*int(reach/gridMm) + 1}
	g.values, g.beyond = make([]float64, g.n*g.n), make([]float64, g.n*g.n)
	for y := range g.n {
		u, v := g.place(y * g.n)
		f.row(g.values[y*g.n:(y+1)*g.n], s.place(u, v, 0), s.left.times(gridMm), s.along)
	}
	for i := range g.beyond {
		u, v := g.place(i)
		g.beyond[i] = math.Hypot(u, v) - s.radiusAt(u, v)
	}
	return g
}

// near reports whether all of a part lies at most reach mm outside the outline.
func (g *grid) near(part []int, reach float64) bool {
	for _, i := range part {
		if g.beyond[i] > reach {
			return false
		}
	}
	return true
}

func (g *grid) atBorder(part []int) bool {
	for _, i := range part {
		if x, y := i%g.n, i/g.n; x == 0 || y == 0 || x == g.n-1 || y == g.n-1 {
			return true
		}
	}
	return false
}

func (g *grid) middle(part []int) [2]float64 {
	var x, y float64
	for _, i := range part {
		u, v := g.place(i)
		x, y = x+u/float64(len(part)), y+v/float64(len(part))
	}
	return [2]float64{x, y}
}

// channels finds the blood and whether a thin line parts it.
func (g *grid) channels(out *inside, soft float64) {
	var values []float64
	inner := math.Inf(-1)
	for _, b := range g.beyond {
		inner = max(inner, -b)
	}
	for i, b := range g.beyond {
		if b < -min(calciumIn, inner/2) { // without the calcium in the wall
			values = append(values, g.values[i])
		}
	}
	sort.Float64s(values)
	// A layer or a second channel can fill more than half of the vessel.
	out.bright = values[len(values)*85/100]
	depth := out.bright - soft
	blood := func(i int) bool { return g.beyond[i] < 0 && g.values[i] >= soft+0.4*depth }
	for i := range g.values {
		if blood(i) {
			out.lumenMm2 += gridMm * gridMm
		}
	}
	parts := g.parts(func(i int) bool { return blood(i) && !g.onLine(i, soft, depth) })
	sort.SliceStable(parts, func(i, j int) bool { return len(parts[i]) > len(parts[j]) })
	if len(parts) < 2 {
		return
	}
	if area := float64(len(parts[1])) * gridMm * gridMm; area >= max(channelMm2, channelLeast*out.lumenMm2) {
		out.second, out.secondAt = area, g.middle(parts[1])
		for _, i := range parts[1] {
			out.secondHu += g.values[i] / float64(len(parts[1]))
		}
	}
}

// onLine reports whether a square is darker than the blood on both sides of it.
func (g *grid) onLine(i int, soft, depth float64) bool {
	const near, far = 2, 4 // squares
	for _, d := range [4]int{1, g.n, g.n + 1, g.n - 1} {
		if side := far * d; i-side < 0 || i+side >= len(g.values) {
			continue
		}
		before, after := math.Inf(-1), math.Inf(-1)
		for k := near; k <= far; k++ {
			if g.beyond[i-k*d] < 0 {
				before = max(before, g.values[i-k*d])
			}
			if g.beyond[i+k*d] < 0 {
				after = max(after, g.values[i+k*d])
			}
		}
		if min(before, after)-g.values[i] > lineDepth*depth {
			return true
		}
	}
	return false
}

// parts groups the squares for which holds is true and that share a side.
func (g *grid) parts(holds func(i int) bool) [][]int {
	seen := make([]bool, len(g.values))
	var out [][]int
	for i := range g.values {
		if seen[i] || !holds(i) {
			continue
		}
		part := []int{i}
		seen[i] = true
		for next := 0; next < len(part); next++ {
			at := part[next]
			for _, to := range [4]int{at - 1, at + 1, at - g.n, at + g.n} {
				if to >= 0 && to < len(seen) && !seen[to] && (to/g.n == at/g.n || to%g.n == at%g.n) && holds(to) {
					seen[to] = true
					part = append(part, to)
				}
			}
		}
		out = append(out, part)
	}
	return out
}
