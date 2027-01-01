package aorta

import (
	"context"
	"math"
	"sort"
)

// split is where the aorta parts into the common iliac arteries.
type split struct {
	origin  vec
	certain bool
	// within is by how many mm along the vessel the place may be off.
	within float64
	// iliacs are the left and the right one, nil when they do not show.
	iliacs [2]*section
}

const (
	// splitMm is the length of the lower part of the line in which the
	// bifurcation is looked for.
	splitMm = 110
	// fitsAlike is the difference in mm up to which two places fit as well, and
	// narrowWithin the error in mm of one taken from the diameter alone.
	fitsAlike    = 2.5
	narrowWithin = 15
	// straightenMm is the length above the bifurcation that is measured again.
	straightenMm = 20
	// iliacFrom and iliacTo enclose the measured part, in mm below.
	iliacFrom, iliacTo = 5, 20
)

// findSplit looks for the bifurcation and ends the vessel there.
func (a *analysis) findSplit(ctx context.Context) (*split, error) {
	v := a.vessel
	n := len(v.sections)
	// Every place in the lower part of the line may be the one, since the line
	// can go on into one of the two arteries.
	forks := make([]*fork, min(n, int(splitMm/sectionMm)))
	err := parallel(ctx, len(forks), func(i int) { forks[i] = a.survey.forkAt(&v.sections[n-1-i], v.contrast) })
	if err != nil {
		return nil, err
	}
	at, best := v.narrowing(), bestFork(forks)
	if best >= 0 {
		at = n - best
	}
	if best < 0 && at == n {
		return nil, nil
	}
	v.sections = v.sections[:at]
	if best < 0 {
		return &split{origin: v.sections[at-1].origin, within: narrowWithin}, nil
	}
	lines := forks[best].lines
	v.straighten(a.field, lines[0][0].at.plus(lines[1][0].at).times(0.5))
	out := &split{origin: v.sections[at-1].origin, certain: true}
	// Places at which the two arteries fit about as well may be the one, too.
	out.within = sectionMm
	for i, f := range forks {
		if f != nil && f.misfit < forks[best].misfit+fitsAlike {
			out.within = max(out.within, math.Abs(float64(n-i-at))*sectionMm)
		}
	}
	for i, line := range lines {
		iliac, err := a.field.refine(ctx, resampled(smoothLine(line, lineSigma)), a.survey.soft)
		if err != nil {
			return nil, err
		}
		if k := iliac.between(out.origin, iliacFrom, iliacTo); k >= 0 {
			out.iliacs[i] = &iliac.sections[k]
			out.iliacs[i].errors = iliac.errorsOf(a.field, k)
		}
	}
	return out, nil
}

// bestFork is the number of the fork that fits best, -1 when there is none.
func bestFork(forks []*fork) int {
	best := -1
	for i, f := range forks {
		if f != nil && (best < 0 || f.misfit < forks[best].misfit) {
			best = i
		}
	}
	return best
}

// straighten leads the last part of the line to the place between the two
// arteries and measures it once more. Until the bifurcation is known the line goes
// on into one of them, which cuts the vessel above at a slant.
func (v *vessel) straighten(f *field, end vec) {
	from := len(v.sections) - straightenMm/sectionMm
	if from < 1 {
		return
	}
	line := v.expect(make([]node, len(v.sections)))
	start := line[from-1]
	for i := from; i < len(line); i++ {
		line[i] = start
		line[i].at = start.at.plus(end.minus(start.at).times(float64(i-from+1) / float64(len(line)-from)))
	}
	for range 2 { // the second time through the middles of the outlines
		line = smoothLine(line, 1)
		for i, at := range frames(line)[from:] {
			s := v.outlineOf(f, at, line[from+i])
			v.sections[from+i], line[from+i].at = s, s.place(s.shape.x, s.shape.y, 0)
		}
	}
	v.steady(from)
}

// between is the cross-section with the middle one of the diameters of those a
// distance below a place, of the clear ones if there are any, -1 without a
// complete one.
func (v *vessel) between(top vec, from, to float64) int {
	var part, seen []int
	for i := range v.sections {
		if below := top[2] - v.sections[i].origin[2]; v.sections[i].whole && below >= from && below <= to {
			part = append(part, i)
			if v.sections[i].seen() {
				seen = append(seen, i)
			}
		}
	}
	if len(seen) > 0 {
		part = seen
	}
	if len(part) == 0 {
		return -1
	}
	sort.SliceStable(part, func(i, j int) bool { return v.sections[part[i]].shape.area < v.sections[part[j]].shape.area })
	return part[len(part)/2]
}

// distance along the centreline to the place on it nearest to p.
func (v *vessel) distance(p vec) float64 {
	best, walked, at := math.Inf(1), 0.0, 0.0
	for i := range v.sections {
		if i > 0 {
			walked += v.sections[i].origin.minus(v.sections[i-1].origin).length()
		}
		if d := v.sections[i].origin.minus(p).length(); d < best {
			best, at = d, walked
		}
	}
	return at
}
