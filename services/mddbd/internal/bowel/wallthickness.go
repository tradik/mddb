package bowel

import "mddb/internal/bodycomp/measured"

// wallOf measures the wall of a segment and keeps the thickness at every section.
func (a *analysis) wallOf(t *traced) Wall {
	t.wall = make([]*float64, len(t.sections))
	var all []float64
	distended, seen, thin := 0, 0, 0
	stools := a.stoolShare(t) >= littleStool
	for _, k := range t.usable() {
		if stools || t.sections[k].calibre < distendedMm {
			continue
		}
		distended++
		l := t.liningAround(k, wallReach)
		if l.judged < leastJudged || float64(l.judged) < leastJudgedShare*float64(l.edge) {
			continue
		}
		seen++
		mm, ok := l.thickness(a.tones)
		if !ok {
			thin++
			continue
		}
		v := round1(mm)
		t.wall[k] = &v
		all = append(all, mm)
	}
	w := Wall{MeasuredShare: round2(float64(len(all)) / float64(len(t.sections)))}
	switch {
	case stools:
		w.Reason = WallStool
	case distended == 0:
		w.Reason = WallNotDistended
	case seen == 0:
		w.Reason = WallNoFat
	case 2*thin >= seen:
		w.Reason = WallTooThin
	default:
		v := a.wallValue(all)
		w.ThicknessMm = &v
	}
	return w
}

// wallValue is the median of some thicknesses with its error.
func (a *analysis) wallValue(all []float64) Value {
	low, high := quantile(all, 0.25), quantile(all, 0.75)
	mm := median(all)
	return measured.New(mm, 1, measured.Even(basisVoxel, a.voxelMm/2), measured.Even(basisBlur, a.sliceMm/4),
		measured.Source{Basis: basisSpread, Minus: mm - low, Plus: high - mm}).NotBelow(0)
}

const (
	// littleStool is the part of the lumen that may be stool where a wall is
	// measured. The way from a bubble to the fat leads through stool and wall.
	littleStool = 0.05
	// distendedMm is the calibre from which the wall is stretched and its thickness
	// says something.
	distendedMm = 20
	// wallReach is how many sections to each side take part in one thickness.
	wallReach = 2
)
