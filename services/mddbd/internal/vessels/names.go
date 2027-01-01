package vessels

import (
	"fmt"
	"math"
)

// The names of vessels. Those with a side have Left or Right at the end.
const (
	NameUnnamed          = "unnamed"
	NameAorta            = "aorta"
	NameCoeliac          = "coeliacTrunk"
	NameHepaticArtery    = "hepaticArtery"
	NameSplenicArtery    = "splenicArtery"
	NameSuperiorArtery   = "superiorMesentericArtery"
	NameInferiorArtery   = "inferiorMesentericArtery"
	NameRenalArtery      = "renalArtery"
	NameAccessoryRenal   = "accessoryRenalArtery"
	NameCommonIliac      = "commonIliacArtery"
	NameIliac            = "iliacArtery" // common and external, without a border
	NameExternalIliac    = "externalIliacArtery"
	NameInternalIliac    = "internalIliacArtery"
	NameCommonFemoral    = "commonFemoralArtery"
	NameVenaCava         = "inferiorVenaCava"
	NameRenalVein        = "renalVein"
	NameAccessoryVein    = "accessoryRenalVein"
	NameHepaticVein      = "hepaticVein"
	NameCommonIliacVein  = "commonIliacVein"
	NameIliacVein        = "iliacVein"
	NameExternalVein     = "externalIliacVein"
	NameInternalVein     = "internalIliacVein"
	NamePortalVein       = "portalVein"
	NameSplenicVein      = "splenicVein"
	NameSuperiorVein     = "superiorMesentericVein"
	left, right          = "Left", "Right"
	noBasis              = "Nothing in the scan makes a name certain."
	basisNoKidneys       = "It leaves the aorta to the side. Without a mask of the kidney it is not certain where it leads."
	leastBranchDivideMm  = 15.0
	bothSidesOfOriginMm  = 15.0
	iliacWithoutBorderMm = 60.0
)

// origin is where a course leaves the trunk.
type origin struct {
	seg    int // its first segment
	course int
	at     Vec
	// front and left are the parts of the way from the middle of the trunk to the
	// origin that lead to the front and to the left, of a length of 1.
	front, left float64
	// falls is how far the lowest place of the course lies below its origin.
	falls float64
}

// origins lists the courses that leave the trunk, from the head to the feet.
func (t *tree) origins(trunkAt func(z float64) Vec) []origin {
	var out []origin
	for i := range t.segments {
		s := &t.segments[i]
		c := &t.courses[s.course]
		if c.parent >= 0 || s.first != 0 {
			continue
		}
		o := origin{seg: i, course: s.course, at: c.stations[0].at}
		middle := trunkAt(o.at[2])
		if d := math.Hypot(o.at[0]-middle[0], o.at[1]-middle[1]); d > 0 {
			o.left, o.front = (o.at[0]-middle[0])/d, (middle[1]-o.at[1])/d
		}
		for k := range c.stations {
			o.falls = max(o.falls, o.at[2]-c.stations[k].at[2])
		}
		out = append(out, o)
	}
	for i := range out { // few, and already almost in order
		for k := i; k > 0 && out[k].at[2] > out[k-1].at[2]; k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// name gives a name to the segments of a course from one on, up to station last.
func (t *tree) name(from int, name, basis string) {
	course := t.segments[from].course
	for i := from; i < len(t.segments); i++ {
		if s := &t.segments[i]; s.course == course && s.first >= t.segments[from].first && s.name == "" {
			s.name, s.basis = name, basis
		}
	}
}

// reaches lists the organs that a segment and what comes from it lead to.
func (t *tree) reaches(i int) map[string]bool {
	out := map[string]bool{}
	t.below(i, func(j int) {
		s := &t.segments[j]
		if c := &t.courses[s.course]; t.ends(s) && c.end == EndOrgan {
			for _, organ := range t.work.organSets() {
				if t.work.lattice.touches(organ.set, c.stations[s.last].at, organMm) {
					out[organ.name] = true
				}
			}
		}
	})
	return out
}

func sideOf(x float64) string {
	if x > 0 {
		return left
	}
	return right
}

// nameKidneyVessels names what leads from the trunk to a kidney. The widest is
// the main one.
func (t *tree) nameKidneyVessels(origins []origin, main, accessory string) (count map[string]int) {
	count = map[string]int{}
	for _, side := range []struct{ organ, side string }{{"left kidney", left}, {"right kidney", right}} {
		found, best := t.reaching(origins, side.organ)
		for k, o := range found {
			name := accessory
			if k == best {
				name = main
			}
			t.name(o.seg, name+side.side, fmt.Sprintf("It leaves the trunk %.0f mm above its lower end and reaches the mask of the %s.", o.at[2]-t.bottom(), side.organ))
		}
		count[side.side] = len(found)
	}
	return count
}

// reaching are the origins without a name whose vessels reach an organ, and the
// number of the widest.
func (t *tree) reaching(origins []origin, organ string) (found []origin, best int) {
	best, width := -1, 0.0
	for _, o := range origins {
		if !t.reaches(o.seg)[organ] || t.segments[o.seg].name != "" {
			continue
		}
		c := &t.courses[o.course]
		var values []float64
		for k := range c.stations {
			values = append(values, c.stations[k].equivalent)
		}
		if d := quantile(values, 0.5); d > width {
			best, width = len(found), d
		}
		found = append(found, o)
	}
	return found, best
}

// bottom is the height of the lower end of the trunk.
func (t *tree) bottom() float64 {
	if t.system == Venous {
		return t.work.cava.sections[len(t.work.cava.sections)-1].at[2]
	}
	return t.work.descent[len(t.work.descent)-1][2]
}

// next lists the segments that begin where one ends.
func (t *tree) next(i int) []int {
	var out []int
	for j := range t.segments {
		if t.segments[j].from == t.segments[i].to {
			out = append(out, j)
		}
	}
	return out
}

// lengthBelow is the longest way from the beginning of a segment on.
func (t *tree) lengthBelow(i int) float64 {
	s := &t.segments[i]
	c := &t.courses[s.course]
	return c.stations[len(c.stations)-1].dist - c.stations[s.first].dist
}

// farther is the place some mm along the course of a segment.
func (t *tree) farther(i int, mm float64) Vec {
	s := &t.segments[i]
	c := &t.courses[s.course]
	for k := s.first; k < len(c.stations); k++ {
		if c.stations[k].dist-c.stations[s.first].dist >= mm {
			return c.stations[k].at
		}
	}
	return c.stations[len(c.stations)-1].at
}
