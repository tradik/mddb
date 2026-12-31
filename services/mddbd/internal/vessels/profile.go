package vessels

import (
	"mddb/internal/bodycomp/measured"
)

const (
	// A cross-section is compared with the vessel from besideMm to referenceMm
	// before it and behind it, where that has leastReference stations or more.
	besideMm, referenceMm = 5.0, 30.0
	leastReference        = 3
	// originMm: so near to the origin there is no vessel before it to compare
	// with, and the one behind it is enough for a narrowing. A vessel is often
	// wider at its origin.
	originMm = 14.0
	// What leads from the usual diameter to that of the unaltered vessel: beside
	// a narrow place the larger diameters are the usual ones, beside a wide place
	// the smaller ones.
	upperPart, lowerPart = 0.6, 0.4
)

// reference is the diameter to expect at a station.
type reference struct {
	mm, plusMinus float64
	both          bool
}

// counts reports whether a station can be compared.
func (s *station) counts() bool { return s.disturbed == "" }

// expected is the diameter at a station that the vessel before and behind gives,
// on a straight line between both.
func (t *tree) expected(c *course, i int, part float64) (reference, bool) {
	at := c.stations[i].dist
	side := func(from, to float64) (where, mm, wide, off float64, ok bool) {
		var values, places, errors []float64
		for k := range c.stations {
			s := &c.stations[k]
			if d := s.dist; d >= from && d <= to && s.counts() && s.equivalent >= t.work.smallest {
				values, places = append(values, s.equivalent), append(places, d)
				u := t.work.diameter(&s.section, s.equivalent).Uncertainty
				errors = append(errors, (u.High-u.Low)/2)
			}
		}
		if len(values) < leastReference {
			return 0, 0, 0, 0, false
		}
		return quantile(places, 0.5), quantile(values, part), spread(values), quantile(errors, 0.5), true
	}
	w1, a, s1, e1, before := side(at-referenceMm, at-besideMm)
	w2, b, s2, e2, behind := side(at+besideMm, at+referenceMm)
	switch {
	case before && behind:
		f := (at - w1) / (w2 - w1)
		// Half of the error of an edge is the same everywhere along a vessel.
		return reference{a + (b-a)*f, (s1+s2)/2 + (e1+e2)/4, true}, true
	case behind && at <= originMm && part == upperPart:
		return reference{b, s2 + e2/2, false}, true
	}
	return reference{}, false
}

// compared is a station next to its reference.
type compared struct {
	station int
	reference
	// share is the diameter by that of the reference.
	share float64
	valid bool
}

func (t *tree) compare(c *course, part float64) []compared {
	out := make([]compared, len(c.stations))
	for i := range c.stations {
		s := &c.stations[i]
		out[i].station = i
		if !s.counts() {
			continue
		}
		if r, ok := t.expected(c, i, part); ok {
			out[i].reference, out[i].share, out[i].valid = r, s.equivalent/r.mm, true
		}
	}
	return out
}

// run is a stretch of stations and the one that stands out most.
type run struct{ first, last, most int }

// runs lists the stretches of stations that stand out.
func runs(n int, stands func(i int) bool, more func(i, j int) bool) []run {
	var out []run
	for i := 0; i < n; i++ {
		if !stands(i) {
			continue
		}
		r := run{i, i, i}
		for ; i < n && stands(i); i++ {
			if r.last = i; more(i, r.most) {
				r.most = i
			}
		}
		out = append(out, r)
	}
	return out
}

// lengthOf is that of a stretch, up to halfway to the stations beside it.
func (c *course) lengthOf(r run) float64 {
	return measured.Rounded(c.stations[r.last].dist-c.stations[r.first].dist+stationMm, 1)
}

func (r *reference) value() Value {
	return measured.New(r.mm, 1, measured.Even("spread and edge of the vessel before and behind", r.plusMinus))
}

// narrowing describes a narrow stretch of a course.
func (t *tree) narrowing(ci int, of []compared, r run) *Narrowing {
	c := &t.courses[ci]
	s, x := &c.stations[r.most], of[r.most]
	d := t.work.diameter(&s.section, s.equivalent)
	minus, plus := s.equivalent-d.Uncertainty.Low, d.Uncertainty.High-s.equivalent
	relative := x.plusMinus / x.mm
	percent := func(of, slope float64) Value {
		// A larger diameter is a smaller narrowing.
		return clampedPercent(measured.New(of, 0,
			measured.Source{Basis: "diameter at the narrow place", Minus: 100 * slope * plus / x.mm, Plus: 100 * slope * minus / x.mm},
			measured.Even("diameter it is compared with", 100*slope*x.share*relative)))
	}
	i, at := t.locate(ci, r.most)
	return &Narrowing{
		Segment: i, Station: at, DistanceMm: t.along(i, at), LengthMm: c.lengthOf(r),
		DiameterMm: d, ReferenceMm: x.value(), BothSides: x.both,
		DiameterPercent: percent(100*(1-x.share), 1), AreaPercent: percent(100*(1-x.share*x.share), 2*x.share),
	}
}

func clampedPercent(v Value) Value {
	v.Uncertainty.High = min(v.Uncertainty.High, 100)
	return v
}

func (t *tree) widening(ci int, of []compared, r run) *Widening {
	c := &t.courses[ci]
	s, x := &c.stations[r.most], of[r.most]
	d := t.work.diameter(&s.section, s.equivalent)
	i, at := t.locate(ci, r.most)
	return &Widening{
		Segment: i, Station: at, DistanceMm: t.along(i, at), LengthMm: c.lengthOf(r), DiameterMm: d, ReferenceMm: x.value(),
		Ratio: measured.New(x.share, 2,
			measured.Source{Basis: "diameter at the wide place", Minus: (s.equivalent - d.Uncertainty.Low) / x.mm, Plus: (d.Uncertainty.High - s.equivalent) / x.mm},
			measured.Even("diameter it is compared with", x.share*x.plusMinus/x.mm)),
	}
}

// locate gives the segment, by its number in the answer, and the station in it.
func (t *tree) locate(course, station int) (segment, at int) {
	for i := range t.segments {
		if s := &t.segments[i]; s.course == course && station >= s.first && station <= s.last {
			segment, at = i+t.offset, station-s.first
			break // the station two segments share belongs to the first one
		}
	}
	return segment, at
}

func (t *tree) along(segment, at int) float64 {
	s := t.stationsOf(&t.segments[segment-t.offset])
	return measured.Rounded(s[at].dist-s[0].dist, 1)
}
