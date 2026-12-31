package vessels

import "math"

// iliacNames are the names of the vessels of the legs in a system.
type iliacNames struct{ trunk, common, undivided, external, internal, femoral string }

var (
	iliacArteries = iliacNames{NameAorta, NameCommonIliac, NameIliac, NameExternalIliac, NameInternalIliac, NameCommonFemoral}
	iliacVeins    = iliacNames{NameVenaCava, NameCommonIliacVein, NameIliacVein, NameExternalVein, NameInternalVein, ""}
)

// nameIliacs names the vessels below the place where the trunk divides.
func (t *tree) nameIliacs(origins []origin, n iliacNames) {
	const nearEnd = 8 // mm above the lower end of the trunk
	var legs []int
	for _, o := range origins {
		if o.at[2] <= t.bottom()+nearEnd && o.falls >= leastBranchDivideMm {
			legs = append(legs, o.seg)
		}
	}
	if len(legs) == 1 {
		// The trunk goes on below the part that was measured.
		s := &t.segments[legs[0]]
		if legs = t.long(t.next(legs[0])); len(legs) == 2 && t.apart(legs) {
			s.name, s.basis = n.trunk, "It goes on from the lower end of the trunk to where that divides."
		}
	}
	if len(legs) != 2 || !t.apart(legs) {
		return
	}
	a, b := t.farther(legs[0], 25), t.farther(legs[1], 25)
	middle := (a[0] + b[0]) / 2
	t.nameLeg(legs[0], sideOf(a[0]-middle), n)
	t.nameLeg(legs[1], sideOf(b[0]-middle), n)
}

// long are the segments that go on for some way.
func (t *tree) long(list []int) []int {
	var out []int
	for _, i := range list {
		if t.lengthBelow(i) >= leastBranchDivideMm {
			out = append(out, i)
		}
	}
	return out
}

// apart reports whether two vessels lead to different sides.
func (t *tree) apart(two []int) bool {
	a, b := t.farther(two[0], 25), t.farther(two[1], 25)
	return math.Abs(a[0]-b[0]) > 10
}

// chain lists the segments of the same course from one on.
func (t *tree) chain(first int) []int {
	var out []int
	for i := first; i < len(t.segments); i++ {
		if s := &t.segments[i]; s.course == t.segments[first].course && s.first >= t.segments[first].first {
			out = append(out, i)
		}
	}
	return out
}

// backMmBetween is how much farther back the internal iliac vessel lies 25 mm
// below its origin than the external one.
const backMmBetween = 6

// nameLeg names the vessels of one side from the trunk down.
func (t *tree) nameLeg(first int, side string, n iliacNames) {
	for _, i := range t.chain(first) {
		after := t.long(t.next(i))
		if len(after) != 2 {
			continue
		}
		front, back := after[0], after[1]
		if t.farther(front, 25)[1] > t.farther(back, 25)[1] {
			front, back = back, front
		}
		if t.farther(back, 25)[1]-t.farther(front, 25)[1] < backMmBetween {
			continue
		}
		t.name(back, n.internal+side, "It is the vessel that runs to the back where the common iliac vessel divides.")
		t.femoral(front, side, n)
		t.name(front, n.external+side, "It is the vessel that runs to the front where the common iliac vessel divides.")
		t.name(first, n.common+side, "It is one of the two vessels the trunk divides into, up to where it divides into one to the front and one to the back.")
		return
	}
	if t.lengthBelow(first) <= iliacWithoutBorderMm {
		t.name(first, n.common+side, "It is one of the two vessels the trunk divides into. Where it divides again does not show, so its lower part can be the external iliac vessel.")
		return
	}
	t.femoral(first, side, n)
	t.name(first, n.undivided+side, "It is one of the two vessels the trunk divides into. Where the common iliac vessel ends does not show.")
}

const (
	// The head of the femur is a ball of bone with a radius between these, in mm,
	// at least this far below the place where the aorta divides and to its side.
	headSmall, headLarge = 17, 32
	headBelow, headAside = 70, 45
)

// femoral names the part of the vessel of a leg below the middle of the head of
// the femur, where that shows.
func (t *tree) femoral(from int, side string, n iliacNames) {
	head, ok := t.work.femoralHead(side)
	if n.femoral == "" || !ok {
		return
	}
	for _, i := range t.chain(from) {
		s := &t.segments[i]
		c := &t.courses[s.course]
		for k := s.first; k <= s.last; k++ {
			if c.stations[k].at[2] > head[2] {
				continue
			}
			if k == s.first {
				t.name(i, n.femoral+side, basisFemoral)
			} else if s.last-k >= 1 {
				t.name(t.split(i, k), n.femoral+side, basisFemoral)
			}
			return
		}
	}
}

const basisFemoral = "It is the vessel of the leg below the middle of the head of the femur."

// split cuts a segment in two at a station and gives the lower one.
func (t *tree) split(i, station int) int {
	s := &t.segments[i]
	lower := seg{course: s.course, first: station, last: s.last, parent: i + t.offset, generation: s.generation, from: t.addNode(NodeBranch, t.courses[s.course].stations[station].at), to: s.to}
	s.last, s.to = station, lower.from
	own := len(t.segments)
	t.segments = append(t.segments, lower)
	for j := range t.segments[:own] {
		if t.segments[j].from == lower.to {
			t.segments[j].parent = own + t.offset
		}
	}
	return own
}

// femoralHead is the middle of the head of the femur of a side.
func (w *work) femoralHead(side string) (Vec, bool) {
	l := w.lattice
	end := w.descent[len(w.descent)-1]
	bone := make([]bool, l.Count())
	for i, v := range l.values {
		p := l.middle(i)
		aside := p[0] - end[0]
		if side == right {
			aside = -aside
		}
		bone[i] = aside > headAside && p[2] < end[2]-headBelow && float64(v) > w.soft+80
	}
	best, deepest := -1, float32(headSmall*headSmall)
	for i, d2 := range l.Distances(bone, true) {
		if d2 >= deepest && d2 <= headLarge*headLarge {
			best, deepest = i, d2
		}
	}
	if best < 0 {
		return Vec{}, false
	}
	return l.middle(best), true
}
