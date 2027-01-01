package spine

import "math"

// Limits for matching two columns by their shape.
const (
	// minOverlap is the least number of levels both series have to show.
	minOverlap = 3
	// sameShape is the largest mean difference of the sizes of a level, as a part
	// of them, in two scans of one person.
	sameShape = 0.08
	// clearShape and clearMargin say how much worse the next best match has to be:
	// so many times, and by so much more. The vertebrae of a column differ by
	// several percent from one to the next.
	clearShape  = 1.5
	clearMargin = 0.01
)

// match finds the shift from the levels of one series to those of the other.
func match(before, after *Spine) (shift int, by string, err error) {
	if before.LabelsCertain && after.LabelsCertain {
		if shift, ok := labelShift(before, after); ok {
			return shift, MatchedByLabels, nil
		}
		return 0, "", ErrNoMatch
	}
	a, b := shapes(before), shapes(after)
	best, second := math.Inf(1), math.Inf(1)
	for s := -len(a); s <= len(b); s++ {
		off := shapeDifference(a, b, s)
		if off < best {
			shift, best, second = s, off, best
		} else {
			second = min(second, off)
		}
	}
	if best > sameShape || second < clearShape*best+clearMargin {
		return 0, "", ErrNoMatch
	}
	return shift, MatchedByShape, nil
}

// labelShift is the shift between the first vertebrae with the same label.
func labelShift(before, after *Spine) (shift int, ok bool) {
	for i := range before.Vertebrae {
		for j := range after.Vertebrae {
			if before.Vertebrae[i].Label == after.Vertebrae[j].Label {
				return after.Vertebrae[j].Level - before.Vertebrae[i].Level, true
			}
		}
	}
	return 0, false
}

// shape holds the sizes of a level that do not depend on how the person lies.
// The zero shape is a level that was not measured.
type shape [4]float64

func shapes(s *Spine) map[int]shape {
	out := map[int]shape{}
	discs := map[int]float64{}
	for _, d := range s.Discs {
		discs[d.LowerLevel] = d.Heights.mean()
	}
	for _, v := range s.Vertebrae {
		out[v.Level] = shape{v.Heights.mean(), v.DepthMm, v.WidthMm, v.Heights.mean() + discs[v.Level]}
	}
	return out
}

// shapeDifference is the mean difference of the sizes of the levels that lie on
// each other after a shift, infinite with too few of them.
func shapeDifference(a, b map[int]shape, shift int) float64 {
	var sum, n float64
	for level, one := range a {
		other, ok := b[level+shift]
		if !ok {
			continue
		}
		for i := range one {
			sum += math.Abs(one[i]-other[i]) / (one[i] + other[i]) * 2 / float64(len(one))
		}
		n++
	}
	if n < minOverlap {
		return math.Inf(1)
	}
	return sum / n
}
