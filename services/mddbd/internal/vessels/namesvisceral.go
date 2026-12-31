package vessels

import "fmt"

const (
	// A branch to the front leaves the aorta with this part of its way or more.
	frontPart = 0.7
	// The superior mesenteric artery runs down at least this far and leaves at
	// least this far above the place where the aorta divides, when that shows.
	mesentericFalls, mesentericAbove = 45, 50
	// The coeliac trunk leaves at most this far above it.
	coeliacMost = 45
	// The inferior one leaves between these heights above the lower end of the
	// aorta, and runs down at least this far.
	inferiorLow, inferiorHigh, inferiorFalls = 8, 65, 20
)

// nameArteries names the branches of the aorta, and gives the number of arteries
// of each kidney.
func (t *tree) nameArteries() map[string]int {
	origins := t.origins(t.work.aortaAt)
	t.nameIliacs(origins, iliacArteries)
	kidneys := t.nameKidneyVessels(origins, NameRenalArtery, NameAccessoryRenal)
	superior := t.nameMesenteric(origins)
	t.nameCoeliac(origins, superior)
	t.explain(origins)
	return kidneys
}

// nameMesenteric names the two mesenteric arteries and gives the superior one, -1
// without it.
func (t *tree) nameMesenteric(origins []origin) int {
	superior := -1
	for k, o := range origins {
		if t.segments[o.seg].name == "" && o.front >= frontPart && o.falls >= mesentericFalls && (t.work.aorta.Bifurcation == nil || o.at[2] >= t.bottom()+mesentericAbove) {
			superior = k
			t.name(o.seg, NameSuperiorArtery, fmt.Sprintf("It leaves the front of the aorta and runs down in front of it for %.0f mm.", o.falls))
			break
		}
	}
	for _, o := range origins {
		above := o.at[2] - t.bottom()
		if superior >= 0 && t.work.aorta.Bifurcation != nil && t.segments[o.seg].name == "" && o.front > 0 && o.left > -0.3 && above >= inferiorLow && above <= inferiorHigh && o.falls >= inferiorFalls {
			t.name(o.seg, NameInferiorArtery, fmt.Sprintf("It leaves the front of the aorta %.0f mm above its lower end, below the superior mesenteric artery, and runs down.", above))
			break
		}
	}
	return superior
}

// nameCoeliac names the coeliac trunk above the superior mesenteric artery and
// the arteries that reach the liver and the spleen.
func (t *tree) nameCoeliac(origins []origin, superior int) {
	for k, o := range origins {
		if t.segments[o.seg].name != "" || o.front < frontPart {
			continue
		}
		organs := t.reaches(o.seg)
		isAbove := superior > k && o.at[2]-origins[superior].at[2] <= coeliacMost
		switch {
		case isAbove && (organs["liver"] || organs["spleen"]):
			t.toOrgans(o.seg, organs)
			t.first(o.seg, NameCoeliac, "It leaves the front of the aorta above the superior mesenteric artery and leads to "+organWords(organs)+".")
		case isAbove && t.spreads(o.seg):
			t.first(o.seg, NameCoeliac, "It leaves the front of the aorta above the superior mesenteric artery and divides to both sides.")
		}
	}
	// An artery of the liver can also come from the superior mesenteric artery.
	for _, o := range origins {
		t.toOrgans(o.seg, t.reaches(o.seg))
	}
}

func organWords(organs map[string]bool) string {
	switch {
	case organs["liver"] && organs["spleen"]:
		return "the liver and the spleen"
	case organs["liver"]:
		return "the liver"
	}
	return "the spleen"
}

// first names the segments from an origin to where the vessel divides for good.
func (t *tree) first(i int, name, basis string) {
	for _, j := range t.chain(i) {
		s := &t.segments[j]
		if s.name != "" {
			return
		}
		s.name, s.basis = name, basis
		if len(t.long(t.next(j))) > 1 {
			return
		}
	}
}

// toOrgans names the branches behind an origin that lead to the liver only or to
// the spleen only.
func (t *tree) toOrgans(root int, organs map[string]bool) {
	for _, o := range []struct{ organ, name string }{{"liver", NameHepaticArtery}, {"spleen", NameSplenicArtery}} {
		if !organs[o.organ] {
			continue
		}
		t.below(root, func(i int) {
			s := &t.segments[i]
			if i == root || s.name != "" || t.segmentBefore(i).name == o.name {
				return
			}
			if r := t.reaches(i); r[o.organ] && (!r["liver"] || !r["spleen"]) {
				t.name(i, o.name, "It branches off to reach the mask of the "+o.organ+".")
			}
		})
	}
}

// segmentBefore is the parent of a segment that is not the first one.
func (t *tree) segmentBefore(i int) *seg { return &t.segments[t.segments[i].parent-t.offset] }

// spreads reports whether the branches behind an origin lead to both sides.
func (t *tree) spreads(root int) bool {
	low, high := 0.0, 0.0
	from := t.stationsOf(&t.segments[root])[0].at[0]
	t.below(root, func(i int) {
		for _, s := range t.stationsOf(&t.segments[i]) {
			low, high = min(low, s.at[0]-from), max(high, s.at[0]-from)
		}
	})
	return low < -bothSidesOfOriginMm && high > bothSidesOfOriginMm
}

// explain says of the segments without a name why they have none.
func (t *tree) explain(origins []origin) {
	for _, o := range origins {
		s := &t.segments[o.seg]
		if s.name == "" && o.front < frontPart && (t.work.leftKidney == nil || t.work.rightKidney == nil) {
			t.name(o.seg, NameUnnamed, basisNoKidneys)
		}
	}
	for i := range t.segments {
		s := &t.segments[i]
		if c := &t.courses[s.course]; s.name == "" && s.first == 0 && c.gap > 0 && t.segmentBefore(i).name != NameUnnamed {
			t.name(i, t.segmentBefore(i).name, "It goes on in the same direction behind a part without contrast agent.")
		}
		if s.name == "" {
			s.name, s.basis = NameUnnamed, noBasis
		}
	}
}
