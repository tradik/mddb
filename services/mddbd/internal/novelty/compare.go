package novelty

import (
	"context"
	"math"
	"slices"

	"mddb/internal/register"
)

// Reference is a set to compare with.
type Reference struct {
	Set *Set
	// Near limits the comparison to cubes of the same place: ToQuery takes a
	// point of the reference to the scan that is reviewed. Nil compares with
	// every cube.
	ToQuery *register.Rigid
	// Mirrored: the reference is the organ of the other side.
	Mirrored bool
}

// Match is a cube of a reference that is like the one looked for.
type Match struct {
	// Reference and Patch say which it is.
	Reference, Patch int
	Distance         float64
}

const (
	// LeastPatches is the least size of a reference.
	LeastPatches = 40
	// neighbours is how many of the most similar cubes make up a distance.
	neighbours = 3
	// placeSteps is how far a cube of the same place may lie, for organs that are
	// laid on each other, in steps of the grid: 14 mm.
	placeSteps = 1.75
)

// Distance is that of two vectors of one space. The place along the first axis is mirrored
// for an organ of the other side.
func Distance(a, b []float32, mirrored bool) float64 {
	var total float64
	for i := range a {
		d := float64(a[i] - b[i])
		if i == atPlace && mirrored {
			d = float64(a[i] + b[i])
		}
		total += d * d
	}
	return math.Sqrt(total)
}

// Score is what the comparison with one kind of reference found.
type Score struct {
	// Z has a value for every cube of the query, in robust standard deviations
	// of the logarithm of the distances of all of them: a scan that differs as
	// a whole does not make every cube unusual. NaN where there is nothing to
	// compare with.
	Z []float64
	// Best is the most similar cube of the reference.
	Best []Match
}

// Self compares every cube with the others of the same set that do not overlap
// it.
func Self(ctx context.Context, q *Set) (Score, error) {
	return compare(ctx, q, []Reference{{Set: q}}, true)
}

// Compare compares every cube with those of the references.
func Compare(ctx context.Context, q *Set, references []Reference) (Score, error) {
	return compare(ctx, q, references, false)
}

func compare(ctx context.Context, q *Set, references []Reference, self bool) (Score, error) {
	for _, r := range references {
		if !q.SameSpace(r.Set) {
			return Score{}, ErrSpace
		}
	}
	s := Score{Z: make([]float64, len(q.Patches)), Best: make([]Match, len(q.Patches))}
	for i := range q.Patches {
		if err := ctx.Err(); err != nil {
			return s, err
		}
		found := nearest(q, i, references, self, neighbours)
		if len(found) < neighbours {
			s.Z[i] = math.NaN()
			continue
		}
		s.Best[i] = found[0]
		mean := 0.0
		for _, m := range found {
			mean += m.Distance / neighbours
		}
		s.Z[i] = math.Log(max(1e-3, mean))
	}
	standardise(s.Z)
	return s, nil
}

// Similar lists the cubes of the references that are most like cube i of q,
// the most similar first, one for places that overlap.
func Similar(q *Set, i int, references []Reference, count int) []Match {
	all := nearest(q, i, references, false, 20*count)
	var out []Match
	for _, m := range all {
		overlaps := func(o Match) bool {
			set := references[m.Reference].Set
			return o.Reference == m.Reference && set.overlap(&set.Patches[m.Patch], &set.Patches[o.Patch])
		}
		if len(out) < count && !slices.ContainsFunc(out, overlaps) {
			out = append(out, m)
		}
	}
	return out
}

// overlap reports whether two cubes on the grid of the set have a part in common.
func (s *Set) overlap(a, b *Patch) bool {
	for k := range a.At {
		if math.Abs(float64(a.At[k]-b.At[k]))*s.StepMm() >= s.CubeMm() {
			return false
		}
	}
	return true
}

// nearest lists the most similar cubes, at most count.
func nearest(q *Set, i int, references []Reference, self bool, count int) []Match {
	out := make([]Match, 0, count+1)
	centre := q.Centre(i)
	for r := range references {
		ref := &references[r]
		if !q.SameSpace(ref.Set) {
			continue
		}
		skip := func(p int) bool {
			if self && q.overlap(&q.Patches[i], &ref.Set.Patches[p]) { // q may be a sample of the reference
				return true
			}
			return ref.ToQuery != nil && register.Distance(centre, ref.ToQuery.Apply(ref.Set.Centre(p))) > placeSteps*q.StepMm()
		}
		mirrored := ref.Mirrored && q.Space == nil // of a model's numbers nobody knows which is the side
		for p := range ref.Set.Patches {
			if !skip(p) {
				out = keepNearest(out, Match{r, p, Distance(q.Patches[i].Vector, ref.Set.Patches[p].Vector, mirrored)}, count)
			}
		}
	}
	return out
}

// keepNearest puts a cube in its place among the count most similar ones, after those
// of the same distance.
func keepNearest(list []Match, m Match, count int) []Match {
	if len(list) == count && m.Distance >= list[count-1].Distance {
		return list
	}
	at, _ := slices.BinarySearchFunc(list, m.Distance, func(m Match, d float64) int {
		if m.Distance <= d {
			return -1
		}
		return 1
	})
	list = slices.Insert(list, at, m)
	return list[:min(len(list), count)]
}

// leastSpread keeps very even structures from having unusual parts: a tenth of
// a distance.
const leastSpread = 0.1

// standardise turns values into robust standard deviations from their median.
func standardise(values []float64) {
	known := slices.DeleteFunc(slices.Clone(values), math.IsNaN)
	if len(known) == 0 {
		return
	}
	middle := func() float64 {
		slices.Sort(known)
		return known[len(known)/2]
	}
	median := middle()
	for i := range known {
		known[i] = math.Abs(known[i] - median)
	}
	spread := max(leastSpread, 1.4826*middle())
	for i := range values {
		values[i] = (values[i] - median) / spread
	}
}
