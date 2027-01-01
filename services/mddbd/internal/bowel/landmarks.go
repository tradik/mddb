package bowel

import (
	"strings"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/spine"
	"mddb/internal/wall"
)

// labelUmbilicus is the label of the landmark that is no vertebra.
const labelUmbilicus = "umbilicus"

// Landmark is a named place by which Compare lays two series on each other.
type Landmark struct {
	Label string `json:"label"`
	Mm    Vec    `json:"mm"`
}

// landmarksOf lists the vertebrae with certain names and the umbilicus.
func landmarksOf(s *spine.Spine, w *wall.Wall) []Landmark {
	out := []Landmark{}
	if s != nil && s.LabelsCertain {
		for i := range s.Vertebrae {
			v := &s.Vertebrae[i]
			out = append(out, Landmark{strings.ToUpper(v.Label), v.Centre.Mm})
		}
	}
	if w != nil && w.Umbilicus != nil {
		out = append(out, Landmark{labelUmbilicus, w.Umbilicus.Centre.Mm})
	}
	return out
}

// shiftBetween is the mean way from the landmarks of one result to those of the
// other. The vertebrae go first, because the umbilicus moves against them.
func shiftBetween(before, after []Landmark) (shift Vec, by string, ok bool) {
	for _, umbilicus := range []bool{false, true} {
		sum, n := waysBetween(before, after, umbilicus)
		if n > 0 {
			by = AlignedByVertebrae
			if umbilicus {
				by = AlignedByUmbilicus
			}
			return Vec{round1(sum[0] / n), round1(sum[1] / n), round1(sum[2] / n)}, by, true
		}
	}
	return shift, "", false
}

// waysBetween adds up the ways between the landmarks of the same name, of the
// umbilicus or of the vertebrae, and counts them.
func waysBetween(before, after []Landmark, umbilicus bool) (sum Vec, n float64) {
	for _, a := range before {
		if (a.Label == labelUmbilicus) != umbilicus {
			continue
		}
		for _, b := range after {
			if a.Label == b.Label {
				sum, n = trunk.Along(sum, trunk.Minus(b.Mm, a.Mm), 1), n+1
			}
		}
	}
	return sum, n
}
