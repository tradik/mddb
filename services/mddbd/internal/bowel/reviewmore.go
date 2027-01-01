package bowel

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

const (
	// changeRun is over how many sections on each side the calibre is taken, and
	// leastChangeRun how many there must be.
	changeRun, leastChangeRun = 5, 3
	// joinEndsMm is the largest distance of two segments that follow each other.
	joinEndsMm = 25
	// wallRun is the number of sections over which the wall must be thick.
	wallRun = 4
)

// change is a place where the calibre changes.
type change struct {
	wide, narrow float64
	at           Vec
	// segment and k are the wider side.
	segment, k int
	between    bool
}

func (ch change) ratio() float64 { return ch.wide / max(1, ch.narrow) }

// inside is the most abrupt change within a segment.
func (t *traced) inside(number int, least float64) (best change, ok bool) {
	at, mm := t.calibres()
	for n := leastChangeRun; n+leastChangeRun < len(at); n++ {
		one := median(append([]float64(nil), mm[max(0, n-changeRun):n]...))
		two := median(append([]float64(nil), mm[n+1:min(len(mm), n+1+changeRun)]...))
		ch := change{wide: max(one, two), narrow: min(one, two), at: t.sections[at[n]].centre, segment: number, k: at[max(0, n-2)]}
		if two > one {
			ch.k = at[min(len(at)-1, n+2)]
		}
		if ch.wide >= least && ch.ratio() > best.ratio() {
			best, ok = ch, true
		}
	}
	return best, ok
}

// segmentEnd is the calibre near an end of a segment, the place of the end and the
// section next to it that shows the whole lumen.
type segmentEnd struct {
	mm float64
	at Vec
	k  int
}

// endsOf are the calibres near both ends of a segment.
func (t *traced) endsOf() (out [2]segmentEnd) {
	at, mm := t.calibres()
	if len(at) < leastChangeRun {
		return out
	}
	n := min(changeRun, len(mm))
	out[0].mm, out[0].at, out[0].k = median(append([]float64(nil), mm[:n]...)), t.sections[0].centre, at[0]
	out[1].mm, out[1].at, out[1].k = median(append([]float64(nil), mm[len(mm)-n:]...)), t.sections[len(t.sections)-1].centre, at[len(at)-1]
	return out
}

func compared(class string) bool { return class != ClassStomach && class != ClassRectum }

// changes are the abrupt changes of the calibre, at most one for every segment
// and one for every pair of ends that face each other.
func (a *analysis) changes() []change {
	var all []change
	for i, t := range a.traced {
		if !compared(t.class) {
			continue
		}
		mark, _ := a.calibreMark(t, 0)
		if ch, ok := t.inside(i, mark); ok {
			all = append(all, ch)
		}
		for j := i + 1; j < len(a.traced); j++ {
			if compared(a.traced[j].class) {
				all = append(all, a.changesBetween(i, j)...)
			}
		}
	}
	return all
}

// changesBetween are the changes from one segment to another where their ends face
// each other.
func (a *analysis) changesBetween(i, j int) []change {
	var all []change
	for _, one := range a.traced[i].endsOf() {
		for _, two := range a.traced[j].endsOf() {
			if one.mm == 0 || two.mm == 0 || distance(one.at, two.at) > joinEndsMm {
				continue
			}
			ch := change{wide: one.mm, narrow: two.mm, at: one.at, segment: i, k: one.k, between: true}
			if two.mm > one.mm {
				ch = change{wide: two.mm, narrow: one.mm, at: two.at, segment: j, k: two.k, between: true}
			}
			if least, _ := a.calibreMark(a.traced[ch.segment], 0); ch.wide >= least {
				all = append(all, ch)
			}
		}
	}
	return all
}

func (a *analysis) reviewChange() {
	for _, ch := range a.changes() {
		if ch.ratio() < a.opts.CalibreRatio {
			continue
		}
		t := a.traced[ch.segment]
		s := t.sections[ch.k]
		s.calibre = ch.wide
		wide := a.calibreValue(&s)
		s.calibre = ch.narrow
		narrow := a.calibreValue(&s)
		off := func(v Value) float64 { return (v.Uncertainty.High - v.Uncertainty.Low) / 2 / max(1, v.Value) }
		ratio := measured.New(ch.ratio(), 1, measured.Even("error of both calibres", ch.ratio()*math.Hypot(off(wide), off(narrow))))
		a.suggest(PlaceToReview{
			Kind: KindCalibre, Segment: ch.segment + 1, Class: t.class, Centre: locate(a.Geometry, ch.at), Box: a.stretch(t, ch.k-2, ch.k+2),
			Measurements: map[string]Value{MeasureRatio: ratio, MeasureWide: wide, MeasureNarrow: narrow},
			ComparedWith: Mark{MeasureRatio, a.opts.CalibreRatio, "", basisCommon},
			Reasons:      []string{fmt.Sprintf("The calibre changes from %.0f to %.0f mm within a short way.", ch.wide, ch.narrow)},
			Checks: []Check{
				{"sameLumen", !ch.between}, {"beyondMeasurementError", ratio.Uncertainty.Low >= a.opts.CalibreRatio}, {"classKnown", t.class != ClassUndetermined},
				{"mostlyGas", s.gasShare >= gasFilled}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}

// pouchGroup are the outpouchings of a segment.
type pouchGroup struct {
	n, dense int
	// most is the number of the largest one, -1 without any.
	most  int
	cells []int32
}

// pouchesOf collects the outpouchings of a segment.
func (a *analysis) pouchesOf(segment int) pouchGroup {
	out := pouchGroup{most: -1}
	for k := range a.pouches {
		p := &a.pouches[k]
		if p.segment != segment {
			continue
		}
		out.n++
		out.cells = append(out.cells, p.cells...)
		if p.dense {
			out.dense++
		}
		if out.most < 0 || p.shape.long > a.pouches[out.most].shape.long {
			out.most = k
		}
	}
	return out
}

func (a *analysis) reviewPouches() {
	for i, t := range a.traced {
		group := a.pouchesOf(i)
		if group.n < a.opts.MinOutpouchings {
			continue
		}
		reasons := []string{fmt.Sprintf("%d small round bulges with gas or dense content lie on the outer side of the segment. The centre is that of the largest one.", group.n)}
		if group.dense > 0 {
			reasons = append(reasons, fmt.Sprintf("%d of them hold dense content.", group.dense))
		}
		largest := &a.pouches[group.most]
		a.suggest(PlaceToReview{
			Kind: KindOutpouchings, Segment: i + 1, Class: t.class, Centre: locate(a.Geometry, largest.shape.centre), Box: a.boxAround(group.cells),
			Measurements: map[string]Value{MeasureCount: countValue(group.n), MeasureSize: a.pouchSize(largest)},
			ComparedWith: Mark{MeasureCount, float64(a.opts.MinOutpouchings), "", basisCommon}, Reasons: reasons,
			Checks: []Check{
				{"moreThanLeast", group.n > a.opts.MinOutpouchings}, {"mostlyGas", a.out.OutpouchingsAssessed >= gasFilled},
				{"severalMillimetres", largest.shape.long >= 3*a.grid.Size[0]}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}
