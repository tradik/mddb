package vessels

import (
	"fmt"

	"mddb/internal/bodycomp/measured"
)

func (t *tree) defected() (out []Review) {
	l := t.work.lattice
	for _, part := range t.defects {
		set, middle, hu := l.SetOf(part), Vec{}, 0.0
		volume, surface := t.volumeOf(part, set)
		if volume < t.work.opts.MinDefectMm3 {
			continue
		}
		for _, i := range part {
			p := l.middle(int(i))
			for axis := range middle {
				middle[axis] += p[axis] / float64(len(part))
			}
			hu += float64(l.values[i]) / float64(len(part))
		}
		ci, at, ok := t.nearest(middle)
		if !ok {
			continue
		}
		v := t.review(KindDefect, ci, run{at, at, at})
		v.Centre, v.Mask = t.work.place(middle), t.work.maskWhere(l.bounds(part), func(cell int) bool { return set[cell] })
		v.Measurement, v.Unit, v.Threshold = "volumeMm3", "mm³", t.work.opts.MinDefectMm3
		v.Value = measured.New(volume, 0, measured.Even("part of the cells at its surface", surface/4)).NotBelow(0)
		v.BeyondMeasurementError = v.Value.Uncertainty.Low >= v.Threshold
		v.Reasons = append(v.Reasons, fmt.Sprintf("A part of %.0f mm³ with %.0f HU has contrast agent with about %.0f HU around it.", volume, hu, t.scale.blood))
		if t.system != Arterial {
			v.Reasons = append(v.Reasons, "In a vein, blood without contrast agent that flows in from a branch can look the same.")
		}
		v.check("beyondMeasurementError", v.BeyondMeasurementError)
		v.check("densityOfSoftTissue", hu < (t.scale.blood+t.work.soft)/2)
		v.check("noInflowPossible", t.system == Arterial)
		v.check("awayFromBranches", t.courses[ci].stations[at].disturbed == "")
		v.finish()
		out = append(out, v)
	}
	return out
}

// volumeOf is the volume in mm³ of a part without contrast agent, and that of the
// cells at its surface. A cell with half the enhancement of the blood is taken as
// filled by half.
func (t *tree) volumeOf(part []int32, set []bool) (volume, surface float64) {
	l := t.work.lattice
	empty := func(i int) float64 {
		return max(0, min(1, (t.scale.blood-float64(l.values[i])-t.work.noise)/(t.scale.blood-t.work.soft)))
	}
	seen := map[int]bool{}
	for _, i := range part {
		volume += empty(int(i))
		l.Neighbours(int(i), func(j int) {
			if !set[j] && !seen[j] && t.set[j] {
				seen[j] = true
				volume += empty(j)
				surface++
			}
		})
	}
	return volume * l.CellVolume(), surface * l.CellVolume()
}

// nearest is the station next to a place, within the reach of a vessel.
func (t *tree) nearest(p Vec) (course, station int, ok bool) {
	least := 15.0
	for i := range t.courses {
		if t.courses[i].dead {
			continue
		}
		for k := range t.courses[i].stations {
			if d := distance(t.courses[i].stations[k].at, p); d < least {
				course, station, least, ok = i, k, d, true
			}
		}
	}
	return course, station, ok
}
