package vessels

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
)

// segmentsOf turns the segments of a tree into those of the answer.
func (t *tree) segmentsOf() []Segment {
	var out []Segment
	for i := range t.segments {
		s, stations := &t.segments[i], t.stationsOf(&t.segments[i])
		c := &t.courses[s.course]
		o := Segment{
			ID: i + t.offset, Parent: s.parent, From: s.from, To: s.to, Generation: s.generation, Name: s.name, Basis: s.basis,
			LengthMm: t.length(stations[len(stations)-1].dist-stations[0].dist, 1),
		}
		if s.first == 0 {
			o.GapMm = measured.Rounded(c.gap, 1)
		}
		if t.ends(s) {
			o.End = c.end
		}
		var lumen []float64
		sum := t.calciumOf(s)
		for k := range stations {
			lumen = append(lumen, stations[k].lumen)
			o.Stations = append(o.Stations, t.station(&stations[k], stations[0].dist))
		}
		o.LumenHu, o.CalciumMm3 = huValue(quantile(lumen, 0.5), spread(lumen), t.work.noise), sum.value()
		out = append(out, o)
	}
	return out
}

// calciumOf adds up the calcium of a segment. The station two segments share
// counts for the first one.
func (t *tree) calciumOf(s *seg) deposit {
	var sum deposit
	for k, x := range t.stationsOf(s) {
		if k > 0 || s.first == 0 {
			sum = sum.plus(x.calcium)
		}
	}
	return sum
}

func (t *tree) length(mm float64, pieces int) Value {
	return measured.New(mm, 1, measured.Even("smoothing of the centreline", 0.03*mm), measured.Even("place of the ends", t.work.geometry.Largest()*float64(1+pieces)/2)).NotBelow(0)
}

func (t *tree) station(s *station, from float64) Station {
	w := t.work
	return Station{
		DistanceMm: measured.Rounded(s.dist-from, 1), Centre: w.place(s.at), RadiusMm: measured.Rounded(s.equivalent/2, 2),
		MaxMm: w.diameter(&s.section, s.longest), MinMm: w.diameter(&s.section, s.shortest), EquivalentMm: w.diameter(&s.section, s.equivalent),
		LumenHu: measured.Rounded(s.lumen, 0), CalciumMm3: measured.Rounded(s.calcium.volume, 1), CalciumShare: measured.Rounded(s.calcium.share(), 2),
		ClearShare: measured.Rounded(s.clear, 2), BelowResolution: s.equivalent < w.smallest, Disturbed: s.disturbed,
	}
}

// vesselsOf puts the segments of a course with the same name together.
func (t *tree) vesselsOf() []Vessel {
	out := []Vessel{}
	for ci := range t.courses {
		if t.courses[ci].dead {
			continue
		}
		var parts [][]int
		for i := range t.segments {
			switch s := &t.segments[i]; {
			case s.course != ci:
			case s.first > 0 && len(parts) > 0 && t.segments[parts[len(parts)-1][0]].name == s.name:
				parts[len(parts)-1] = append(parts[len(parts)-1], i)
			default:
				parts = append(parts, []int{i})
			}
		}
		narrow, wide := t.compare(&t.courses[ci], upperPart), t.compare(&t.courses[ci], lowerPart)
		for _, p := range parts {
			out = append(out, t.vessel(ci, p, narrow, wide))
		}
	}
	return out
}

func (t *tree) vessel(ci int, parts []int, narrow, wide []compared) Vessel {
	c := &t.courses[ci]
	first, last := t.segments[parts[0]].first, t.segments[parts[len(parts)-1]].last
	v := Vessel{Name: t.segments[parts[0]].name, Basis: t.segments[parts[0]].basis, LengthMm: t.length(c.stations[last].dist-c.stations[first].dist, 1)}
	var sum deposit
	for _, i := range parts {
		v.Segments = append(v.Segments, i+t.offset)
		sum = sum.plus(t.calciumOf(&t.segments[i]))
	}
	v.CalciumMm3 = sum.value()
	var near, all []*station
	for i := first; i <= last; i++ {
		s := &c.stations[i]
		d := s.dist - c.stations[first].dist
		if d <= 10 {
			v.OriginCalciumShare = max(v.OriginCalciumShare, measured.Rounded(s.calcium.share(), 2))
		}
		if !s.counts() {
			continue
		}
		all = append(all, s)
		if d >= 3 && d <= 12 {
			near = append(near, s)
		}
	}
	v.OriginMm, v.TypicalMm = t.usual(near), t.usual(all)
	least, most := c.extremes(run{first: first, last: last}, narrow, wide, t.work.smallest)
	if least >= 0 {
		v.Narrowest = t.narrowing(ci, narrow, run{least, least, least})
	}
	if most >= 0 {
		v.Widest = t.widening(ci, wide, run{most, most, most})
	}
	return v
}

// extremes are the stations of a part that are narrowest and widest for their
// reference, -1 for none. Those thinner than smallest are not the narrowest.
func (c *course) extremes(part run, narrow, wide []compared, smallest float64) (least, most int) {
	least, most = -1, -1
	for i := part.first; i <= part.last; i++ {
		s := &c.stations[i]
		if !s.counts() {
			continue
		}
		if narrow[i].valid && s.equivalent >= smallest && (least < 0 || narrow[i].share < narrow[least].share) {
			least = i
		}
		if wide[i].valid && (most < 0 || wide[i].share > wide[most].share) {
			most = i
		}
	}
	return least, most
}

// usual is the middle one of the diameters of stations, nil without any.
func (t *tree) usual(stations []*station) *Value {
	if len(stations) == 0 {
		return nil
	}
	slices.SortStableFunc(stations, func(a, b *station) int { return cmp.Compare(a.equivalent, b.equivalent) })
	var values []float64
	for _, s := range stations {
		values = append(values, s.equivalent)
	}
	s := stations[len(stations)/2]
	v := t.work.diameter(&s.section, s.equivalent)
	v = measured.New(s.equivalent, 1, append(v.Uncertainty.Sources, measured.Even("spread along the vessel", spread(values)))...)
	return &v
}

func (t *tree) coverage(unresolved []Unresolved) Coverage {
	out := Coverage{Ends: map[string]int{}, Rejected: t.rejected, Truncated: t.forest.truncated, Unresolved: unresolved, Generations: []Generation{}, SmallestMm: math.Inf(1)}
	for i := range t.segments {
		s, stations := &t.segments[i], t.stationsOf(&t.segments[i])
		length, thinnest := stations[len(stations)-1].dist-stations[0].dist, math.Inf(1)
		for k := range stations {
			thinnest = min(thinnest, stations[k].equivalent)
		}
		if t.ends(s) {
			out.Ends[t.courses[s.course].end]++
		}
		for len(out.Generations) < s.generation {
			out.Generations = append(out.Generations, Generation{Generation: len(out.Generations) + 1, SmallestMm: math.Inf(1)})
		}
		g := &out.Generations[s.generation-1]
		g.Segments, g.LengthMm, g.SmallestMm = g.Segments+1, measured.Rounded(g.LengthMm+length, 1), measured.Rounded(min(g.SmallestMm, thinnest), 1)
		out.LengthMm, out.SmallestMm = out.LengthMm+length, min(out.SmallestMm, thinnest)
		out.FarthestMm = max(out.FarthestMm, t.wayTo(s.course, s.last))
	}
	if len(t.segments) == 0 {
		out.SmallestMm = 0
	}
	out.LengthMm, out.FarthestMm, out.SmallestMm = measured.Rounded(out.LengthMm, 0), measured.Rounded(out.FarthestMm, 0), measured.Rounded(out.SmallestMm, 1)
	out.Statement = fmt.Sprintf("%d segments with %.0f mm of vessel were followed, over at most %d branches and %.0f mm from the trunk. The smallest diameter reached is %.1f mm, and the scan supports measurements from %.1f mm on. Smaller vessels, and what lies beyond the ends, were not looked at.",
		len(t.segments), out.LengthMm, len(out.Generations), out.FarthestMm, out.SmallestMm, t.work.smallest)
	return out
}

// wayTo is the length from the trunk to a station.
func (t *tree) wayTo(course, station int) float64 {
	c := &t.courses[course]
	way := c.stations[station].dist
	if c.parent >= 0 {
		way += c.gap + t.wayTo(c.parent, c.joint)
	}
	return way
}
