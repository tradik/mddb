package appendix

import "mddb/internal/bodycomp/trunk"

const (
	// behindShare is the part of the tube that must lie behind the caecum, or below
	// it, for that to be its position.
	behindShare = 0.5
	// besideMm is how far beside the caecum that may be.
	besideMm = 12
	// intoPelvisMm is how far below the pelvic inlet the tip lies at least.
	intoPelvisMm = 10
)

// position names where the tube runs, when that is clear.
func (s *scene) position(out *Appendix, inlet float64, known bool) Position {
	behind, below := 0, 0
	for i := range out.Centreline {
		switch p := out.Centreline[i].Place.Mm; {
		case p[2] < s.caecum.lowest[2]:
			if s.caecumAlong(p, Vec{0, 0, 1}) {
				below++
			}
		case s.caecumAlong(p, Vec{0, -1, 0}):
			behind++
		}
	}
	n := float64(len(out.Centreline))
	switch {
	case out.Status != StatusFound:
		return Position{Reason: "it is not certain that the structure is the appendix"}
	case known && out.Tip.Mm[2] < inlet-intoPelvisMm && out.Tip.Mm[2] < out.Base.Mm[2]:
		return Position{Name: new(PositionPelvic)}
	case float64(behind) >= behindShare*n:
		return Position{Name: new(PositionRetrocaecal)}
	case !known:
		return Position{Reason: "the height of the pelvic inlet is not known, because the vertebrae have no certain names"}
	case float64(below) >= behindShare*n:
		return Position{Name: new(PositionSubcaecal)}
	}
	return Position{Reason: "it runs neither clearly behind nor below the caecum, nor into the pelvis"}
}

// caecumAlong reports whether the content of the caecum lies in a direction from a
// place, not far away.
func (s *scene) caecumAlong(p, d Vec) bool {
	const reachMm = 45
	for mm := 0.0; mm <= reachMm; mm += coarseMm {
		at := trunk.Along(p, d, mm)
		for _, aside := range [3]float64{0, -besideMm, besideMm} {
			if s.caecum.holds(Vec{at[0] + aside, at[1], at[2]}) {
				return true
			}
		}
	}
	return false
}
