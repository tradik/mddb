package bowel

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

const basisCommon = "commonly used starting point, not validated as a cut-off"

// review lists the places that reach the marks.
func (a *analysis) review() {
	a.reviewCalibre()
	a.reviewChange()
	a.reviewLevels()
	a.reviewGas()
	a.reviewPouches()
	a.reviewWall()
	a.reviewFat()
}

func confidenceOf(checks []Check) float64 {
	passed := 0
	for _, c := range checks {
		if c.Passed {
			passed++
		}
	}
	return round2(float64(passed) / float64(len(checks)))
}

func (a *analysis) suggest(p PlaceToReview) {
	p.Quadrant = a.quadrant(p.Centre.Mm)
	p.Confidence = confidenceOf(p.Checks)
	a.out.PlacesToReview = append(a.out.PlacesToReview, p)
}

// stretch is the box around some sections of a segment.
func (a *analysis) stretch(t *traced, from, to int) Box {
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for k := max(0, from); k <= min(len(t.sections)-1, to); k++ {
		s := &t.sections[k]
		for axis, v := range s.centre {
			low[axis], high[axis] = min(low[axis], v-s.widest/2), max(high[axis], v+s.widest/2)
		}
	}
	return boxOf(a.Geometry, low, high)
}

// calibreMark is what the calibre of a segment is compared with at a section, 0
// for classes that are not compared.
func (a *analysis) calibreMark(t *traced, k int) (float64, string) {
	switch t.class {
	case ClassSmall:
		return a.opts.SmallBowelCalibreMm, "small bowel"
	case ClassLarge:
		if a.caecal(t.sections[k].centre, t.spots[k]) {
			return a.opts.CaecumCalibreMm, "region of the caecum"
		}
		return a.opts.LargeBowelCalibreMm, "large bowel"
	case ClassUndetermined:
		return a.opts.LargeBowelCalibreMm, "large bowel, because the class is undetermined"
	}
	return 0, ""
}

// reviewCalibre marks the section of every segment that exceeds its mark most.
func (a *analysis) reviewCalibre() {
	for i, t := range a.traced {
		at, all := t.calibres()
		best, excess := -1, 1.0
		over := 0
		for n, k := range at {
			mark, _ := a.calibreMark(t, k)
			if mark == 0 || all[n] < mark {
				continue
			}
			over++
			if part := all[n] / mark; best < 0 || part > excess {
				best, excess = n, part
			}
		}
		if best < 0 {
			continue
		}
		k := at[best]
		s := t.sections[k]
		s.calibre = all[best]
		mark, name := a.calibreMark(t, k)
		value := a.calibreValue(&s)
		a.suggest(PlaceToReview{
			Kind: KindWideCalibre, Segment: i + 1, Class: t.class, Centre: locate(a.Geometry, s.centre), Box: a.stretch(t, k-2, k+2),
			Measurements: map[string]Value{MeasureCalibre: value},
			ComparedWith: Mark{MeasureCalibre, mark, "mm", name + ", " + basisCommon},
			Reasons:      []string{fmt.Sprintf("The lumen is %.0f mm wide here; the mark is %.0f mm.", all[best], mark)},
			Checks: []Check{
				{"beyondMeasurementError", value.Uncertainty.Low >= mark}, {"overSeveralSections", over >= 3}, {"classKnown", t.class != ClassUndetermined},
				{"mostlyGas", s.gasShare >= gasFilled}, {"roundSection", s.narrowest >= 0.5*s.widest}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}

func (a *analysis) reviewLevels() {
	b := a.out
	n, widest := 0, -1
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	small, quadrants := 0, map[string]bool{}
	for i := range b.Levels {
		l := &b.Levels[i]
		if l.Class == ClassStomach || l.Class == ClassLarge || l.Class == ClassRectum || l.WidthMm.Value < a.opts.MinLevelWidthMm {
			continue
		}
		n++
		quadrants[l.Quadrant] = true
		if l.Class == ClassSmall {
			small++
		}
		if widest < 0 || l.WidthMm.Value > b.Levels[widest].WidthMm.Value {
			widest = i
		}
		half := l.WidthMm.Value / 2
		for axis, v := range l.Centre.Mm {
			low[axis], high[axis] = min(low[axis], v-half), max(high[axis], v+half)
		}
	}
	if n < a.opts.MinLevels {
		return
	}
	l := &b.Levels[widest]
	a.suggest(PlaceToReview{
		Kind: KindLevels, Segment: l.Segment, Class: l.Class, Centre: l.Centre, Box: boxOf(a.Geometry, low, high),
		Measurements: map[string]Value{MeasureCount: measured.New(float64(n), 0, measured.Even("levels close to the least width", 1)), MeasureWidth: l.WidthMm},
		ComparedWith: Mark{MeasureCount, float64(a.opts.MinLevels), "", basisCommon},
		Reasons:      []string{fmt.Sprintf("%d gas-fluid levels of at least %.0f mm lie outside the stomach and segments like large bowel. The centre is that of the widest one.", n, a.opts.MinLevelWidthMm)},
		Checks: []Check{
			{"positionStated", a.gravityBasis == GravityByPosition}, {"moreThanLeast", n > a.opts.MinLevels}, {"inSmallBowelLike", 2*small >= n},
			{"wide", l.WidthMm.Uncertainty.Low >= a.opts.MinLevelWidthMm}, {"thinSlices", a.sliceMm <= thinSliceMm},
		},
	})
}

func (a *analysis) reviewGas() {
	resolved := a.wallsResolved()
	for i := range a.loose {
		p := &a.loose[i]
		g := &a.out.GasOutsideBowel[i]
		if g.VolumeMl.Value < a.opts.MinOutsideGasMl {
			continue
		}
		a.suggest(PlaceToReview{
			Kind: KindOutsideGas, Location: p.location, Centre: g.Centre, Box: g.Box,
			Measurements: map[string]Value{MeasureVolume: g.VolumeMl, MeasureSize: a.sizeValue(p.shape.long)},
			ComparedWith: Mark{MeasureVolume, a.opts.MinOutsideGasMl, "ml", "least volume that is listed; bowel gas lies inside a wall"},
			Reasons:      []string{p.reason},
			Checks: []Check{
				{"noWallSeen", p.lining.bare()}, {"wallsOfLoopsSeenElsewhere", resolved}, {"clearlyFlat", p.shape.deep <= 0.8*flatShare*p.shape.broadHere},
				{"typicalPlace", p.location != LocationBetween}, {"beyondMeasurementError", g.VolumeMl.Uncertainty.Low >= a.opts.MinOutsideGasMl}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}

// wallsResolved reports whether the walls of most segments show in this scan. If
// they do not, a pocket without a wall says less.
func (a *analysis) wallsResolved() bool {
	seen, all := 0, 0
	for _, t := range a.traced {
		l := t.liningAround(0, len(t.sections))
		if l.judged >= leastJudged {
			all++
			if l.bump() > bareHu {
				seen++
			}
		}
	}
	return all > 0 && 2*seen > all
}
