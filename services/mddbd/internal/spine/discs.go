package spine

import (
	"context"
	"math"
)

// A disc shows as a plane of low density between two endplates. Every place
// along the column is tried with every tilt in this grid.
const (
	tiltStep   = 5 // degrees
	tiltFront  = 5 // steps to both sides, front to back
	tiltSide   = 2 // steps to both sides, left to right
	tilts      = (2*tiltFront + 1) * (2*tiltSide + 1)
	discCore   = 0.35 // of the depth of the body: the radius looked at
	discReach  = 9    // mm from the middle of a disc to its endplates, at most
	profileLow = 0
	profileTop = 500 // HU; metal and gas are cut to these
)

// candidate is a place where a disc may be.
type candidate struct {
	score float32
	plane plane
}

func tiltAt(i int) plane {
	front, side := i/(2*tiltSide+1)-tiltFront, i%(2*tiltSide+1)-tiltSide
	return plane{b: math.Tan(float64(side*tiltStep) * math.Pi / 180), c: math.Tan(float64(front*tiltStep) * math.Pi / 180)}
}

// discCandidates scores every place along the column.
func (f *field) discCandidates(ctx context.Context, c *column) ([]candidate, error) {
	n := len(c.frames)
	means := make([][tilts]float32, n)
	err := parallel(ctx, n, func(i int) {
		radius := discCore * c.depth[i]
		for t := range means[i] {
			means[i][t] = float32(f.meanInPlane(c.frames[i], tiltAt(t), radius))
		}
	})
	out := make([]candidate, n)
	for i := range out {
		for t := range tilts {
			var above, below float32
			for d := 2; d <= discReach/lineMm; d++ {
				above, below = max(above, means[max(0, i-d)][t]), max(below, means[min(n-1, i+d)][t])
			}
			if s := min(above, below) - means[i][t]; s > out[i].score {
				out[i] = candidate{s, tiltAt(t)}
			}
		}
	}
	return out, err
}

// meanInPlane is the mean density in a round part of a plane.
func (f *field) meanInPlane(at frame, p plane, radius float64) float64 {
	var sum, n float64
	for u := -radius; u <= radius; u += 2 {
		for v := -radius; v <= radius; v += 2 {
			if u*u+v*v <= radius*radius {
				sum += clamped(f.at(at.place(u, v, p.at(u, v))), profileLow, profileTop)
				n++
			}
		}
	}
	return sum / n
}

// Distances in mm from disc to disc.
const (
	levelMin = 16
	levelMax = 50
	// levelChange is how much the distance changes from one vertebra to the
	// next, as a logarithm, before it costs as much as a clear disc gains.
	levelChange = 0.4
	// levelChangeMax bounds that cost: a body or disc that lost its height is
	// no reason to end the column there.
	levelChangeMax = 1
	discMin        = 60 // HU, the score from which on a place counts for a disc
	discClear      = 100
)

// chooseDiscs picks the discs so that they are clear and the distances between
// them change little: a narrow disc of high density gets its place from the
// others. It returns indices along the column.
func chooseDiscs(all []candidate) []int {
	n := len(all)
	gain := func(i int) float64 { return min(1.5, float64(all[i].score)/discClear) - discMin/float64(discClear) }
	peak := func(i int) bool {
		for d := -3; d <= 3; d++ {
			if j := i + d; j >= 0 && j < n && (all[j].score > all[i].score || all[j].score == all[i].score && d < 0) {
				return false
			}
		}
		return true
	}
	// best[i][k] is the highest sum of a chain that ends with a vertebra of
	// k+levelMin places and a disc at i.
	const lengths = levelMax - levelMin + 1
	best, from := make([][lengths]float64, n), make([][lengths]int, n)
	end, endLength, top := -1, 0, 0.0
	for i := range n {
		for k := range lengths {
			best[i][k], from[i][k] = math.Inf(-1), -1
			j := i - k - levelMin
			if j < 0 || !peak(i) || !peak(j) {
				continue
			}
			best[i][k] = gain(j) + gain(i)
			for before := range lengths {
				change := math.Log(float64(k+levelMin)/float64(before+levelMin)) / levelChange
				if v := best[j][before] + gain(i) - min(change*change, levelChangeMax); v > best[i][k] {
					best[i][k], from[i][k] = v, before
				}
			}
			if best[i][k] > top {
				end, endLength, top = i, k, best[i][k]
			}
		}
	}
	if end < 0 {
		return nil
	}
	chain := []int{end}
	for i, k := end, endLength; k >= 0; {
		j := i - k - levelMin
		chain = append(chain, j)
		i, k = j, from[i][k]
	}
	for a, b := 0, len(chain)-1; a < b; a, b = a+1, b-1 {
		chain[a], chain[b] = chain[b], chain[a]
	}
	return chain
}
