package bodycomp

import (
	"math"
	"slices"

	"mddb/internal/cells"
)

// rowEnds are the first and the last cell of every row of a set, as column and
// row.
func rowEnds(columns int, set []bool) [][2]float64 {
	var ends [][2]float64
	for row := range len(set) / columns {
		line := set[row*columns : (row+1)*columns]
		first := slices.Index(line, true)
		if first < 0 {
			continue
		}
		last := first
		for x := first; x < columns; x++ {
			if line[x] {
				last = x
			}
		}
		ends = append(ends, [2]float64{float64(first), float64(row)}, [2]float64{float64(last), float64(row)})
	}
	return ends
}

// hull is the convex hull of points, in order around it, the first at its end
// again.
func hull(points [][2]float64) [][2]float64 {
	points = slices.Clone(points)
	slices.SortFunc(points, func(a, b [2]float64) int { return slices.Compare(a[:], b[:]) })
	turn := func(a, b, c [2]float64) float64 { return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]) }
	var out [][2]float64
	for range 2 {
		start := len(out)
		for _, p := range points {
			for len(out) > start+1 && turn(out[len(out)-2], out[len(out)-1], p) <= 0 {
				out = out[:len(out)-1]
			}
			out = append(out, p)
		}
		slices.Reverse(points)
	}
	return out
}

// hullLength is the length of a tape around points.
func hullLength(points [][2]float64) float64 {
	line, length := hull(points), 0.0
	for i := 1; i < len(line); i++ {
		length += math.Hypot(line[i][0]-line[i-1][0], line[i][1]-line[i-1][1])
	}
	return length
}

// fillHull is the convex hull of a set in a grid of one layer.
func fillHull(g *cells.Grid, set []bool) []bool {
	out := make([]bool, len(set))
	line := hull(rowEnds(g.NX, set))
	for row := range g.NY {
		y := float64(row)
		low, high := math.Inf(1), math.Inf(-1)
		for i := 1; i < len(line); i++ {
			a, b := line[i-1], line[i]
			if y < min(a[1], b[1]) || y > max(a[1], b[1]) {
				continue
			}
			from, to := a[0], b[0]
			if a[1] != b[1] {
				from = a[0] + (y-a[1])/(b[1]-a[1])*(b[0]-a[0])
				to = from
			}
			low, high = min(low, from, to), max(high, from, to)
		}
		for x := int(math.Ceil(max(0, low) - 1e-9)); float64(x) <= high+1e-9 && x < g.NX; x++ {
			out[row*g.NX+x] = true
		}
	}
	return out
}
