package vessels

import (
	"fmt"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

const (
	// edgeClear is the part of the circumference with an edge, and freeOfCalcium
	// that with calcium, at which the check of a place passes.
	edgeClear, freeOfCalcium = 0.85, 0.25
)

// reviews lists the places of a tree where a measurement reaches a limit. What is
// too thin to be measured goes to unresolved.
func (t *tree) reviews() (out []Review, unresolved []Unresolved) {
	unresolved = []Unresolved{}
	for i := range t.courses {
		c := &t.courses[i]
		if c.dead {
			continue
		}
		narrow, thin := t.narrowed(i)
		out = append(append(append(append(out, narrow...), t.widened(i)...), t.stopped(i)...), t.calcified(i)...)
		unresolved = append(unresolved, thin...)
	}
	return append(out, t.defected()...), unresolved
}

// review fills in what all kinds have in common for a stretch of a course.
func (t *tree) review(kind string, ci int, r run) Review {
	c := &t.courses[ci]
	i, at := t.locate(ci, r.most)
	return Review{
		Kind: kind, System: t.system, Segment: i, Name: t.segments[i-t.offset].name, DistanceMm: t.along(i, at),
		Centre: t.work.place(c.stations[r.most].at), Reasons: []string{}, Mask: t.maskOf(ci, r),
	}
}

func (r *Review) check(name string, passed bool) { r.Checks = append(r.Checks, Check{name, passed}) }

func (r *Review) finish() {
	passed := 0
	for _, c := range r.Checks {
		if c.Passed {
			passed++
		}
	}
	r.Confidence = measured.Rounded(float64(passed)/float64(len(r.Checks)), 2)
	if box, ok := r.Mask.Bounds(); ok {
		r.Box = boxOf(box)
	}
}

func (t *tree) narrowed(ci int) (out []Review, thin []Unresolved) {
	c, limit := &t.courses[ci], t.work.opts.MinNarrowingPercent
	of := t.compare(c, upperPart)
	stretches := runs(len(of), func(i int) bool { return of[i].valid && 100*(1-of[i].share) >= limit }, func(i, j int) bool { return of[i].share < of[j].share })
	for _, r := range stretches {
		s := &c.stations[r.most]
		if s.equivalent < t.work.smallest {
			i, _ := t.locate(ci, r.most)
			thin = append(thin, Unresolved{
				Segment: i, Name: t.segments[i-t.offset].name, Centre: t.work.place(s.at), LengthMm: c.lengthOf(r),
				Statement: fmt.Sprintf("The lumen becomes thinner than the %.1f mm this scan resolves, between parts of about %.1f mm. How narrow it is cannot be measured.", t.work.smallest, of[r.most].mm),
			})
			continue
		}
		n := t.narrowing(ci, of, r)
		v := t.review(KindNarrowing, ci, r)
		v.Measurement, v.Value, v.Unit, v.Comparison, v.Threshold = "diameterPercent", n.DiameterPercent, "%", &n.ReferenceMm, limit
		v.BeyondMeasurementError = n.DiameterPercent.Uncertainty.Low >= limit
		v.Reasons = append(v.Reasons,
			fmt.Sprintf("The diameter is %.1f mm where the vessel before and behind gives %.1f mm: %.0f %% less, and %.0f %% less area, over %.0f mm.", n.DiameterMm.Value, n.ReferenceMm.Value, n.DiameterPercent.Value, n.AreaPercent.Value, n.LengthMm))
		share := s.calcium.share()
		if share >= freeOfCalcium {
			v.Reasons = append(v.Reasons, "Calcium lies in the wall there. It looks larger than it is in a CT, which makes the lumen look narrower.")
		}
		v.check("beyondMeasurementError", v.BeyondMeasurementError)
		v.check("vesselOnBothSides", n.BothSides)
		v.check("edgeClear", s.clear >= edgeClear)
		v.check("littleCalcium", share < freeOfCalcium)
		v.check("severalStations", r.last > r.first)
		v.finish()
		out = append(out, v)
	}
	return out, thin
}

func (t *tree) widened(ci int) (out []Review) {
	c, limit := &t.courses[ci], t.work.opts.MaxWideningRatio
	of := t.compare(c, lowerPart)
	enough := func(i int) bool {
		return of[i].valid && of[i].share >= limit && c.stations[i].equivalent >= t.work.smallest
	}
	for _, r := range runs(len(of), enough, func(i, j int) bool { return of[i].share > of[j].share }) {
		n, s := t.widening(ci, of, r), &c.stations[r.most]
		v := t.review(KindWidening, ci, r)
		v.Measurement, v.Value, v.Comparison, v.Threshold = "wideningRatio", n.Ratio, &n.ReferenceMm, limit
		v.BeyondMeasurementError = n.Ratio.Uncertainty.Low >= limit
		v.Reasons = append(v.Reasons, fmt.Sprintf("The diameter is %.1f mm where the vessel before and behind gives %.1f mm: %.2f times as much, over %.0f mm.", n.DiameterMm.Value, n.ReferenceMm.Value, n.Ratio.Value, n.LengthMm))
		v.check("beyondMeasurementError", v.BeyondMeasurementError)
		v.check("vesselOnBothSides", of[r.most].both)
		v.check("edgeClear", s.clear >= edgeClear)
		v.check("round", s.shortest >= 0.6*s.longest)
		v.check("severalStations", r.last > r.first)
		v.finish()
		out = append(out, v)
	}
	return out
}

func boxOf(b segment.Box) Box {
	var out Box
	out.Slices.Start, out.Slices.End = b.Slices.Start, b.Slices.End
	out.Rows.Start, out.Rows.End = b.Rows.Start, b.Rows.End
	out.Columns.Start, out.Columns.End = b.Columns.Start, b.Columns.End
	return out
}
