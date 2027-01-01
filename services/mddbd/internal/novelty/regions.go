package novelty

import (
	"cmp"
	"math"
	"slices"

	"mddb/internal/cells"
	"mddb/internal/register"
)

// Region is a connected group of unusual cubes.
type Region struct {
	// CentreMm is the middle of the cubes, weighted by their scores. Low and
	// High are the ends of the middle halves of the cubes, which is what they
	// stand for.
	CentreMm, Low, High register.Vec
	VolumeMl            float64
	// Score is the largest in it, Patch the cube that has it.
	Score float64
	Patch int
	// Flagged are the comparisons that found it, as numbers of the scores.
	Flagged []int
}

// Regions groups the cubes with a score of at least minZ in any comparison. One
// that more comparisons agree on comes first, then the higher score.
func Regions(q *Set, scores []Score, minZ float64) []Region {
	g := cells.Grid{NX: q.Count[0], NY: q.Count[1], NZ: q.Count[2], Size: [3]float64{q.StepMm(), q.StepMm(), q.StepMm()}}
	unusual, patchAt := make([]bool, g.Count()), make([]int, g.Count())
	for i := range q.Patches {
		at := q.Patches[i].At
		c := g.Index(at[0], at[1], at[2])
		patchAt[c] = i
		for _, s := range scores {
			unusual[c] = unusual[c] || s.Z[i] >= minZ // false for NaN
		}
	}
	var out []Region
	for _, part := range g.Components(unusual, 1) {
		out = append(out, newRegion(q, scores, minZ, part, patchAt))
	}
	slices.SortStableFunc(out, func(a, b Region) int {
		return cmp.Or(cmp.Compare(len(b.Flagged), len(a.Flagged)), cmp.Compare(b.Score, a.Score))
	})
	return out
}

func newRegion(q *Set, scores []Score, minZ float64, part []int32, patchAt []int) Region {
	r := Region{
		Low: register.Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, High: register.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		VolumeMl: float64(len(part)) * math.Pow(q.StepMm(), 3) / 1000,
	}
	weight := 0.0
	for _, c := range part {
		i := patchAt[c]
		best := 0.0
		for n, s := range scores {
			if math.IsNaN(s.Z[i]) || s.Z[i] < minZ {
				continue
			}
			best = max(best, s.Z[i])
			if !slices.Contains(r.Flagged, n) {
				r.Flagged = append(r.Flagged, n)
			}
		}
		if best > r.Score {
			r.Score, r.Patch = best, i
		}
		centre := q.Centre(i)
		weight += best
		for a := range 3 {
			r.CentreMm[a] += best * centre[a]
			r.Low[a], r.High[a] = min(r.Low[a], centre[a]-q.StepMm()/2), max(r.High[a], centre[a]+q.StepMm()/2)
		}
	}
	for a := range 3 {
		r.CentreMm[a] /= weight
	}
	slices.Sort(r.Flagged)
	return r
}

// ScoreSteps is how many steps of Quantised make one robust standard deviation.
const ScoreSteps = 20

// Quantised puts scores on the grid of the set, one byte for every place, x
// fastest, then y, then z: 0 where there is no cube or no score, else 1 plus
// ScoreSteps times the score, from 0 to 254.
func Quantised(q *Set, s Score) []byte {
	out := make([]byte, q.Count[0]*q.Count[1]*q.Count[2])
	for i := range q.Patches {
		if at := q.Patches[i].At; !math.IsNaN(s.Z[i]) {
			out[(at[2]*q.Count[1]+at[1])*q.Count[0]+at[0]] = byte(1 + min(254, max(0, math.Round(ScoreSteps*s.Z[i]))))
		}
	}
	return out
}
