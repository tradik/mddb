package vessels

import "mddb/internal/aorta"

// The values of Station.Disturbed.
const (
	DisturbedBranch = "branch"
	DisturbedVessel = "vesselBeside"
	DisturbedMetal  = "metal"
	DisturbedHeart  = "heartMotion"
	DisturbedEdge   = "edgeUnclear"
	// DisturbedStop: the contrast agent begins or stops there.
	DisturbedStop = "contrastStop"
	// DisturbedDense: the vessel runs into bone or something else that is dense.
	// What is dense there says nothing about calcium in its wall.
	DisturbedDense = "denseBeside"
)

const (
	// metalHu is from which density on it is metal, and metalMm how far around it
	// streaks change the values.
	metalHu = 2500
	metalMm = 12
	// clearEnough is the part of the circumference with an edge from which on a
	// diameter counts for a comparison.
	clearEnough = 0.7
	// cutMm is how far before the place where a course was cut off its stations are
	// disturbed by what it ran into.
	cutMm = 8.0
)

// disturb marks the stations that do not count for a comparison.
func (t *tree) disturb() {
	metal := t.work.metal()
	for i := range t.courses {
		c := &t.courses[i]
		if c.dead {
			continue
		}
		heart := t.nearHeart(c)
		for k := range c.stations {
			if why := t.disturbance(c, &c.stations[k], metal, heart); why != "" {
				c.stations[k].disturbed = why
			}
		}
	}
	for i := range t.courses {
		c := &t.courses[i]
		if c.dead {
			continue
		}
		switch {
		case c.gap > 0:
			before := t.courses[c.parent].stations
			before[len(before)-1].mark(DisturbedStop)
			c.stations[0].mark(DisturbedStop)
		case c.parent >= 0 && c.gap == 0:
			t.disturbBranch(c)
		}
	}
	t.besides()
}

// nearHeart: the vessel leaves the arch, or one that does.
func (t *tree) nearHeart(c *course) bool {
	if c.parent < 0 {
		return t.work.zoneAt(c.stations[0].at) == aorta.ZoneArch
	}
	return t.courses[c.parent].stations[0].disturbed == DisturbedHeart
}

// disturbance is why a station does not count by itself, empty when it does.
func (t *tree) disturbance(c *course, s *station, metal []bool, heart bool) string {
	switch {
	case heart:
		return DisturbedHeart
	case t.work.lattice.touches(metal, s.at, metalMm):
		return DisturbedMetal
	case c.cut && c.stations[len(c.stations)-1].dist-s.dist < cutMm:
		return DisturbedDense
	case s.clear < clearEnough:
		return DisturbedEdge
	}
	return ""
}

// disturbBranch marks the stations of a branch and of its parent near the place
// where it leaves: a cross-section cuts both vessels there.
func (t *tree) disturbBranch(c *course) {
	parent := &t.courses[c.parent]
	from := &parent.stations[c.joint]
	parent.markNear(from.at, c.stations[0].equivalent/2+stationMm)
	c.markNear(from.at, from.equivalent/2+stationMm)
}

// markNear marks the stations closer than mm to a place as those of a branch.
func (c *course) markNear(at Vec, mm float64) {
	for k := range c.stations {
		if s := &c.stations[k]; distance(s.at, at) < mm {
			s.mark(DisturbedBranch)
		}
	}
}

func (s *station) mark(why string) {
	if s.disturbed == "" {
		s.disturbed = why
	}
}

// besides marks the stations where another vessel of the same density runs so
// close that a cross-section can take in a part of it.
func (t *tree) besides() {
	for i := range t.courses {
		for j := range t.courses {
			a, b := &t.courses[i], &t.courses[j]
			if i == j || a.dead || b.dead {
				continue
			}
			a.markBeside(b, t.work.lattice.Size[0])
		}
	}
}

// markBeside marks the stations that lie closer to a station of another course
// than both radii and one and a half cells.
func (c *course) markBeside(other *course, cell float64) {
	for k := range c.stations {
		s := &c.stations[k]
		for m := range other.stations {
			o := &other.stations[m]
			if distance(s.at, o.at) < s.grid+o.grid+1.5*cell {
				s.mark(DisturbedVessel)
				break
			}
		}
	}
}

// metal are the cells of metal, nil without any.
func (w *work) metal() []bool {
	var set []bool
	for i, v := range w.lattice.values {
		if v >= metalHu {
			if set == nil {
				set = make([]bool, w.lattice.Count())
			}
			set[i] = true
		}
	}
	return set
}

// zoneAt is the zone of the aorta next to a place.
func (w *work) zoneAt(p Vec) aorta.Zone {
	best, least := aorta.ZoneUnknown, -1.0
	for i := range w.aorta.Stations {
		s := &w.aorta.Stations[i]
		if d := distance(s.Centre.Mm, p); least < 0 || d < least {
			best, least = s.Zone, d
		}
	}
	return best
}
