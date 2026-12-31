package wall

import (
	"math"
	"slices"

	"mddb/internal/stats"
)

const (
	// navelErrorMm and xiphoidErrorMm: a navel is a hollow with a size of its own,
	// and the tip of a xiphoid process is often cartilage.
	navelErrorMm, xiphoidErrorMm = 5, 10
	// clearNavel is by how many mm a clear umbilicus is deeper than around it.
	clearNavel = 2 * navelLess
	// besideMiddle is how far from the middle a certain landmark may lie in mm.
	besideMiddle = 15
	// otherNavel is how far away a second hollow is one of its own, and rivalNavel
	// the share of the depth from which on it makes the first one doubtful.
	otherNavel, rivalNavel = 40, 0.7
	// hollowShare is the share of the depth that the middle of a hollow has.
	hollowShare = 0.8
)

// The names of the checks of a landmark.
const (
	checkStandsOut = "standsOut"
	checkMiddle    = "inTheMiddle"
	checkOnlyOne   = "noSecondPlace"
	checkLevel     = "usualHeight"
	checkLong      = "sternumFollowed"
	checkNarrows   = "narrowsToItsEnd"
	checkAbove     = "aboveTheUmbilicus"
)

const (
	reasonNoNavel    = "the umbilicus was not found"
	reasonNavelBelow = "the scan does not show the height at which the umbilicus usually lies"
)

// The vertebrae at whose height the landmarks usually lie. A heavy abdomen
// carries the umbilicus down.
var (
	navelLevels   = []string{"L3", "L4", "L5"}
	xiphoidLevels = []string{"T8", "T9", "T10", "T11", "T12"}
)

// Xiphoid is the lower end of the bone of the sternum. A tip of cartilage does not
// show.
type Xiphoid struct {
	Tip Place `json:"tip"`
	// Certain: every check passed.
	Certain bool `json:"certain"`
	// Confidence, 0 to 1, is the share of the checks that passed, no probability.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`
}

// judged is what the checks say about a landmark.
func judged(checks []Check) (certain bool, confidence float64) {
	n := 0
	for _, c := range checks {
		if c.Passed {
			n++
		}
	}
	return n == len(checks), stats.Rounded(float64(n)/float64(len(checks)), 2)
}

// atUsualLevel adds the check of the height, when the vertebrae are known.
func (a *analysis) atUsualLevel(checks []Check, z float64, usual []string) []Check {
	if len(a.wall.Levels) == 0 {
		return checks
	}
	return append(checks, Check{checkLevel, slices.Contains(usual, a.level(z))})
}

// hollowOf is the clearest place, moved to the middle of its hollow, whose floor is
// about flat.
func hollowOf(s *sheet, places []navelPlace) navelPlace {
	best := places[0]
	x, z, n := 0, 0, 0
	for _, p := range places {
		off := math.Hypot(float64(p.x-best.x)*s.grid.Size[0], float64(p.z-best.z)*s.grid.Size[2])
		if off <= navelInner && p.less >= hollowShare*best.less {
			x, z, n = x+p.x, z+p.z, n+1
		}
	}
	best.x, best.z = x/n, z/n
	return best
}

// umbilicus fills in the umbilicus.
func (a *analysis) umbilicus() {
	s, w := a.sheet, a.wall
	places := s.findNavel()
	if len(places) == 0 {
		w.UmbilicusReason = reasonNoNavel
		if len(w.Levels) > 0 && !slices.ContainsFunc(w.Levels, func(l Level) bool {
			return slices.Contains(navelLevels, l.Label) && l.ZMm >= w.FromZMm && l.ZMm <= w.ToZMm
		}) {
			w.UmbilicusReason = reasonNavelBelow
		}
		return
	}
	best := hollowOf(s, places)
	a.navel.x, a.navel.z, a.navel.found = best.x, best.z, true
	s.hollow = make([]bool, len(s.edge))
	for i := range s.hollow {
		s.hollow[i] = a.nearNavel([]int32{int32(i)}) //nolint:gosec // G115: a sheet has less than 2^31 places
	}
	middle := a.rectusMiddle(best.z)
	aside := func(p navelPlace) float64 { return math.Abs(float64(p.x)-middle) * s.widthOf(p.x, p.z) }
	// A fold of the skin beside the midline is no second umbilicus.
	second := slices.ContainsFunc(places, func(p navelPlace) bool {
		off := math.Hypot(float64(p.x-best.x)*s.grid.Size[0], float64(p.z-best.z)*s.grid.Size[2])
		return off > otherNavel && aside(p) <= besideMiddle && p.less >= rivalNavel*best.less
	})
	checks := []Check{
		{checkStandsOut, best.less >= clearNavel},
		{checkMiddle, aside(best) <= besideMiddle},
		{checkOnlyOne, !second},
	}
	checks = a.atUsualLevel(checks, s.height(best.z), navelLevels)
	w.Umbilicus = &Umbilicus{Centre: locate(a.Geometry, s.place(best.x, s.edge[s.at(best.x, best.z)], best.z)), DepthMm: round1(best.depth), Checks: checks}
	w.Umbilicus.Certain, w.Umbilicus.Confidence = judged(checks)
	if !checks[0].Passed && a.lyingOnTheFront() {
		w.Umbilicus.Reason = reasonFlatNavel
	}
}

const reasonFlatNavel = "the patient lay on the front, which flattens the hollow of the umbilicus"

// middleRows is how far in mm above and below the umbilicus the rectus muscles show
// where the middle is.
const middleRows = 40

// rectusMiddle is the column halfway between the rectus muscles near a row. The middle
// of the body, which it falls back to, is no landmark: the abdomen of a patient on the
// front or the side moves over.
func (a *analysis) rectusMiddle(z int) float64 {
	s, reach := a.sheet, int(middleRows/a.sheet.grid.Size[2])
	var all []float64
	for row := max(0, z-reach); row <= min(s.grid.NZ-1, z+reach); row++ {
		if g, ok := s.widthAt(row, a.tones.at(layerPart)); ok {
			all = append(all, float64(g.from+g.to)/2)
		}
	}
	if len(all) < leastRows {
		return arcRays
	}
	slices.Sort(all)
	return all[len(all)/2]
}

// lyingOnTheFront is what the scan states, and else read off the pictures: the last
// row of a slice is next to the table.
func (a *analysis) lyingOnTheFront() bool {
	if position := a.opts.PatientPosition; len(position) > 2 {
		return position[2:] == "P"
	}
	const most = -0.7 // of the length of a step, for a patient turned to the side a little
	step := a.Steps[1]
	return step[1] < most*math.Hypot(math.Hypot(step[0], step[1]), step[2])
}
