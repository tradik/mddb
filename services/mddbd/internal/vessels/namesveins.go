package vessels

// nameVeins names the branches of the vena cava, and gives the number of veins of
// each kidney.
func (t *tree) nameVeins() map[string]int {
	origins := t.origins(t.work.cavaAt)
	t.nameIliacs(origins, iliacVeins)
	kidneys := t.nameKidneyVessels(origins, NameRenalVein, NameAccessoryVein)
	for _, o := range origins {
		if r := t.reaches(o.seg); t.segments[o.seg].name == "" && len(r) == 1 && r["liver"] {
			t.name(o.seg, NameHepaticVein, "It leads from the vena cava into the mask of the liver.")
		}
	}
	t.explain(origins)
	return kidneys
}

// cavaAt is the middle of the vena cava at a height.
func (w *work) cavaAt(z float64) Vec {
	best := 0
	for i := range w.cava.sections {
		if d, least := w.cava.sections[i].at[2]-z, w.cava.sections[best].at[2]-z; d*d < least*least {
			best = i
		}
	}
	return w.cava.sections[best].at
}

const (
	// The superior mesenteric vein runs down at least this far.
	mesentericVeinFalls = 45
	portalLeastMm       = 60 // what is followed behind the liver at least
)

// namePortal names the vessels of the portal system and drops what leaves the
// liver and is not certain to be a part of it. ok is false when nothing is left.
func (t *tree) namePortal() (ok bool) {
	for _, o := range t.origins(t.work.aortaAt) {
		if spleen, down := t.portalBranches(o.seg); spleen < 0 && down < 0 {
			t.courses[o.course].dead = true
		} else {
			ok = true
		}
	}
	for i := range t.courses { // a parent comes before its branches
		c := &t.courses[i]
		c.dead = c.dead || c.parent >= 0 && t.courses[c.parent].dead
	}
	t.segments, t.nodes = nil, []Node{}
	t.divide()
	for _, o := range t.origins(t.work.aortaAt) {
		spleen, down := t.portalBranches(o.seg)
		if spleen >= 0 {
			t.name(spleen, NameSplenicVein, "It joins the vein that enters the liver and comes from the mask of the spleen.")
		}
		if down >= 0 {
			t.name(down, NameSuperiorVein, "It joins the vein that enters the liver and comes up from below in front of the spine.")
		}
		t.first(o.seg, NamePortalVein, "It enters the mask of the liver and is formed by "+veinWords(spleen >= 0, down >= 0)+".")
	}
	t.explain(nil)
	return ok
}

// portalBranches are the segment that leads to the spleen and the one that leads
// down, -1 without.
func (t *tree) portalBranches(root int) (spleen, down int) {
	spleen, down = -1, -1
	if t.lengthBelow(root) < portalLeastMm {
		return spleen, down
	}
	t.below(root, func(i int) {
		if i == root {
			return
		}
		r := t.reaches(i)
		switch {
		case spleen < 0 && r["spleen"] && !r["liver"]:
			spleen = i
		case down < 0 && !r["spleen"] && t.fallsFrom(i) >= mesentericVeinFalls:
			down = i
		}
	})
	return spleen, down
}

func veinWords(spleen, down bool) string {
	switch {
	case spleen && down:
		return "a vein from the spleen and one from below"
	case spleen:
		return "a vein from the spleen"
	}
	return "a vein from below"
}

// fallsFrom is how far a course runs down from the beginning of a segment.
func (t *tree) fallsFrom(i int) float64 {
	s := &t.segments[i]
	c := &t.courses[s.course]
	falls := 0.0
	for k := s.first; k < len(c.stations); k++ {
		falls = max(falls, c.stations[s.first].at[2]-c.stations[k].at[2])
	}
	return falls
}
