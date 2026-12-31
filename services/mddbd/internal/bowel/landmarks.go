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
		sum, n := Vec{}, 0.0
		for _, a := range before {
			for _, b := range after {
				if a.Label == b.Label && (a.Label == labelUmbilicus) == umbilicus {
					sum, n = trunk.Along(sum, trunk.Minus(b.Mm, a.Mm), 1), n+1
				}
			}
		}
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
