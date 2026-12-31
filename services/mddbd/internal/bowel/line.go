package bowel

import "mddb/internal/bodycomp/trunk"

// smoothed takes the mean of the places of a line within reach mm along it, and
// returns places every mm.
func smoothed(line []Vec, reach, every float64) []Vec {
	at := lengths(line)
	total := at[len(at)-1]
	n := max(1, int(total/every+0.5))
	out := make([]Vec, 0, n+1)
	first := 0
	for k := range n + 1 {
		here := total * float64(k) / float64(n)
		// Near the ends less is taken, on both sides alike, so that the line keeps
		// its length.
		near := min(reach, here, total-here) + 1e-9
		for at[first] < here-near {
			first++
		}
		sum, weight := Vec{}, 0.0
		for i := first; i < len(line) && at[i] <= here+near; i++ {
			sum, weight = trunk.Along(sum, line[i], 1), weight+1
		}
		if weight == 0 { // between two places that lie farther apart
			sum, weight = pointAt(line, at, here), 1
		}
		out = append(out, trunk.Along(Vec{}, sum, 1/weight))
	}
	return out
}

// lengths are the ways from the start of a line to its places.
func lengths(line []Vec) []float64 {
	at := make([]float64, len(line))
	for i := 1; i < len(line); i++ {
		at[i] = at[i-1] + distance(line[i], line[i-1])
	}
	return at
}

func pointAt(line []Vec, at []float64, here float64) Vec {
	for i := 1; i < len(line); i++ {
		if at[i] >= here && at[i] > at[i-1] {
			return trunk.Along(line[i-1], trunk.Minus(line[i], line[i-1]), (here-at[i-1])/(at[i]-at[i-1]))
		}
	}
	return line[len(line)-1]
}
