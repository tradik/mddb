package novelty

import (
	"context"
	"math"

	"mddb/internal/register"
)

// maxUsual bounds how many cubes of a reference are scored to see how unusual
// its own cubes look.
const maxUsual = 1000

// LeaveOneOut scores cubes of the references as if each of these were the scan
// that is reviewed, compared with the others; the only one is compared with
// itself, without the cubes that overlap. The scores that reach a limit are
// those a structure like the references would be marked with. All references of
// one call show the same side of the body.
func LeaveOneOut(ctx context.Context, references []Reference) ([]float64, error) {
	var out []float64
	for i, reviewed := range references {
		q := sampled(reviewed.Set, maxUsual/len(references))
		others, self := []Reference{reviewed}, len(references) == 1
		if self {
			others[0].ToQuery, others[0].Mirrored = nil, false
		} else {
			others = others[:0]
			for j, other := range references {
				if j != i {
					others = append(others, Reference{Set: other.Set, ToQuery: between(other.ToQuery, reviewed.ToQuery)})
				}
			}
		}
		score, err := compare(ctx, q, others, self)
		if err != nil {
			return nil, err
		}
		for _, z := range score.Z {
			if !math.IsNaN(z) {
				out = append(out, z)
			}
		}
	}
	return out, nil
}

// between takes a point of one reference to another through the scan both are
// laid on; nil when they are not.
func between(from, to *register.Rigid) *register.Rigid {
	if from == nil || to == nil {
		return nil
	}
	return new(from.Then(to.Inverse()))
}

// sampled is a set with about so many of its cubes, evenly taken.
func sampled(s *Set, most int) *Set {
	step := (len(s.Patches) + most - 1) / most
	if step <= 1 {
		return s
	}
	out := *s
	out.Patches = nil
	for i := 0; i < len(s.Patches); i += step {
		out.Patches = append(out.Patches, s.Patches[i])
	}
	return &out
}
