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
		heart := c.parent < 0 && t.work.zoneAt(c.stations[0].at) == aorta.ZoneArch ||
			c.parent >= 0 && t.courses[c.parent].stations[0].disturbed == DisturbedHeart
		for k := range c.stations {
			s := &c.stations[k]
			switch {
			case heart:
				s.disturbed = DisturbedHeart
			case t.work.lattice.touches(metal, s.at, metalMm):
				s.disturbed = DisturbedMetal
			case c.cut && c.stations[len(c.stations)-1].dist-s.dist < cutMm:
				s.disturbed = DisturbedDense
			case s.clear < clearEnough:
				s.disturbed = DisturbedEdge
			}
		}
	}
	for i := range t.courses {
		c := &t.courses[i]
		if !c.dead && c.gap > 0 {
			before := t.courses[c.parent].stations
			before[len(before)-1].mark(DisturbedStop)
			c.stations[0].mark(DisturbedStop)
		}
		if !c.dead && c.parent >= 0 && c.gap == 0 {
			// Where a branch leaves, a cross-section cuts both vessels.
			parent := &t.courses[c.parent]
			from := &parent.stations[c.joint]
			for k := range parent.stations {
				s := &parent.stations[k]
				if distance(s.at, from.at) < c.stations[0].equivalent/2+stationMm {
					s.mark(DisturbedBranch)
				}
			}
			for k := range c.stations {
				if s := &c.stations[k]; distance(s.at, from.at) < from.equivalent/2+stationMm {
					s.mark(DisturbedBranch)
				}
			}
		}
	}
	t.besides()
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
			for k := range a.stations {
				s := &a.stations[k]
				for m := range b.stations {
					o := &b.stations[m]
					if distance(s.at, o.at) < s.grid+o.grid+1.5*t.work.lattice.Size[0] {
						s.mark(DisturbedVessel)
						break
					}
				}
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
