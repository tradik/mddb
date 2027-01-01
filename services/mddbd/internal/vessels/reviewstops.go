package vessels

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

// stopped marks an end at full calibre, and the part without contrast agent
// before a course that goes on behind it.
func (t *tree) stopped(ci int) (out []Review) {
	c := &t.courses[ci]
	add := func(ci int, gap float64) {
		c := &t.courses[ci]
		last := len(c.stations) - 1
		s := &c.stations[last]
		if s.disturbed == DisturbedHeart || s.disturbed == DisturbedMetal {
			return
		}
		tail := c.stations[max(0, last-3)]
		v := t.review(KindContrastStop, ci, run{max(0, last-2), last, last})
		v.Measurement, v.Value, v.Unit, v.Threshold = "calibreMm", t.work.diameter(&tail.section, c.tail()), "mm", measured.Rounded(t.work.smallest, 1)
		v.BeyondMeasurementError = v.Value.Uncertainty.Low >= t.work.smallest
		v.Reasons = append(v.Reasons, fmt.Sprintf("The contrast agent stops where the vessel is still %.1f mm wide, away from bone, from organs with a mask and from the border of the scan.", v.Value.Value))
		if gap > 0 {
			v.Reasons = append(v.Reasons, fmt.Sprintf("A vessel goes on in the same direction behind a part of about %.0f mm without contrast agent.", gap))
		} else {
			v.Reasons = append(v.Reasons, "No vessel shows beyond it in the same direction.")
		}
		v.check("beyondMeasurementError", v.BeyondMeasurementError)
		v.check("edgeClear", tail.clear >= edgeClear)
		v.check("goesOnBehind", gap > 0)
		v.check("lumenEvenBefore", math.Abs(tail.lumen-t.scale.blood) < 0.25*(t.scale.blood-t.work.soft))
		v.finish()
		out = append(out, v)
	}
	if c.gap > 0 {
		add(c.parent, c.gap)
	}
	if c.end == EndStop && !t.goesOn(ci) {
		add(ci, 0)
	}
	return out
}

// goesOn reports whether another course begins behind a gap at the end of one.
func (t *tree) goesOn(ci int) bool {
	for i := range t.courses {
		if o := &t.courses[i]; !o.dead && o.parent == ci && o.gap > 0 {
			return true
		}
	}
	return false
}

// calcified marks calcium around arteries. In the thin wall of a vein it is rare,
// and what looks like it is mostly the edge of bone beside it.
func (t *tree) calcified(ci int) (out []Review) {
	if t.system != Arterial {
		return nil
	}
	c, limit := &t.courses[ci], t.work.opts.MinCalciumShare
	shares := make([]float64, len(c.stations))
	for i := range shares {
		if s := &c.stations[i]; s.disturbed != DisturbedMetal && s.equivalent >= t.work.smallest {
			shares[i] = s.calcium.share()
		}
	}
	for _, r := range runs(len(shares), func(i int) bool { return shares[i] >= limit }, func(i, j int) bool { return shares[i] > shares[j] }) {
		s := &c.stations[r.most]
		var sum deposit
		for i := r.first; i <= r.last; i++ {
			sum = sum.plus(c.stations[i].calcium)
		}
		// A voxel and a direction more or less at both ends of the calcium.
		spread := math.Min(0.3, 2*t.work.geometry.Largest()/(math.Pi*max(s.equivalent, 1))+1.0/rays)
		v := t.review(KindCalcium, ci, r)
		v.Measurement, v.Value, v.Threshold = "calciumShare", measured.New(shares[r.most], 2, measured.Even("size of a voxel along the circumference", spread)), limit
		v.BeyondMeasurementError = v.Value.Uncertainty.Low >= limit
		v.Reasons = append(v.Reasons, fmt.Sprintf("Calcium covers %.0f %% of the circumference, with %.0f mm³ over %.0f mm.", 100*shares[r.most], sum.volume, c.lengthOf(r)))
		if c.parent < 0 && c.stations[r.first].dist <= originMm {
			v.Reasons = append(v.Reasons, "It lies at the origin of the vessel.")
		}
		v.check("beyondMeasurementError", v.BeyondMeasurementError)
		v.check("severalStations", r.last > r.first)
		v.check("awayFromBranches", s.disturbed == "")
		v.finish()
		out = append(out, v)
	}
	return out
}
