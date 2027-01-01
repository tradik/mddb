package appendix

import (
	"cmp"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
)

const (
	// leastLengthMm is the least length of a tube that is looked at, and mostLengthMm
	// the length beyond which it is a loop of bowel or a vessel.
	leastLengthMm, mostLengthMm = 18, 220
	// mostStep is how much farther apart than their thickness the fronts of a tube
	// lie on average at most.
	mostStep = 1.5
	// longestStep is that for any two of them.
	longestStep = 3.5
	// leastDiameterMm is the least outer diameter. Thinner ones are vessels.
	leastDiameterMm = 3.5
	// roundLong is how long a front may be against its diameter to be that of a tube,
	// and roundShare the part of the tube for which that has to hold.
	roundLong, roundShare = 2.0, 0.65
	// endFronts are the last fronts, which show how the tube ends.
	endFronts = 4
	// endTouch is how much of them may lie against something wide.
	endTouch = 0.2
	// alongTouch is how much of the whole tube may do so.
	alongTouch = 0.45
	// keptPart is the part of its usual diameter a tube keeps up to the end. Vessels
	// taper off. widens is how much wider its wide places are than its narrow ones at
	// most; a tube that leads into a loop exceeds it.
	keptPart, widens = 0.55, 2.2
	// vesselHu is by how much blood with contrast agent is denser than soft tissue.
	vesselHu = 60
	// branchMm is the length from which a side branch counts.
	branchMm = 12
	// belowMm is how far above the lowest place of the caecum the base lies at most.
	belowMm = 50
	// foundFrom and uncertainFrom are the shares of the checks from which the tube is
	// taken for the appendix, or for something that may be it.
	foundFrom, uncertainFrom = 0.8, 0.6
	// apartMm is how far two ends lie apart that belong to different structures, and
	// clearlyBetter by how much the checks of one must exceed those of the other for
	// it to be the only one.
	apartMm, clearlyBetter = 15, 0.15
	// leastGasCells of gas in a front show a lumen.
	leastGasCells = 3
	// tissueShare is the part of a front that must be tissue or gas. The blur beside
	// gas can read like fat, and so do strands of noise.
	tissueShare = 0.5
	// leavesMm is how far from the content of the caecum a tube starts at most. One
	// that starts farther away only touches something that leads to the caecum.
	leavesMm = 18
)

// The names of the checks.
const (
	checkRound   = "roundInCrossSection"
	checkBlind   = "endsBlind"
	checkCalibre = "keepsItsCalibre"
	checkVessel  = "notAsDenseAsVessels"
	checkBranch  = "noBranches"
	checkBase    = "startsNearTheLowerEndOfTheCaecum"
	checkFree    = "mostlySurroundedByFat"
	checkLumen   = "gasInTheLumen"
	checkSlices  = "slicesOfTwoMmOrLess"
	checkCaecum  = "caecumLooksLikeLargeBowel"
)

// candidate is a chain of fronts from the caecum to an end.
type candidate struct {
	fronts   []*front
	line     []Vec
	diameter float64
	length   float64
	checks   []bowel.Check
	share    float64
	// rivals are other tubes that look about as much like an appendix.
	rivals int
}

// passed reports whether a check of the candidate holds.
func (c *candidate) passed(name string) bool {
	return slices.ContainsFunc(c.checks, func(k bowel.Check) bool { return k.Name == name && k.Passed })
}

// status is what the checks allow to say.
func (c *candidate) status() string {
	switch {
	case c.rivals == 0 && c.share >= foundFrom && c.passed(checkRound) && c.passed(checkBlind) && c.passed(checkVessel):
		return StatusFound
	case c.share >= uncertainFrom && c.passed(checkRound):
		return StatusUncertain
	}
	return ""
}

// best is the tube that looks most like an appendix, nil without any.
func (s *scene) best() *candidate {
	all := s.waves()
	var tubes []*candidate
	for _, f := range all {
		if len(f.children) > 0 {
			continue
		}
		if c := s.candidate(all, f); c != nil && c.status() != "" {
			tubes = append(tubes, c)
		}
	}
	if len(tubes) == 0 {
		return nil
	}
	slices.SortStableFunc(tubes, byLikeness)
	ends := []Vec{tubes[0].tip()}
	for _, c := range tubes[1:] {
		same := slices.ContainsFunc(ends, func(p Vec) bool { return trunk.Length(trunk.Minus(p, c.tip())) <= apartMm })
		if !same && c.share > tubes[0].share-clearlyBetter {
			ends = append(ends, c.tip())
		}
	}
	tubes[0].rivals = len(ends) - 1
	return tubes[0]
}

// byLikeness sorts tubes that end blind first, then those with more checks passed,
// then longer ones.
func byLikeness(a, b *candidate) int {
	blind := func(c *candidate) int {
		if c.passed(checkBlind) {
			return 0
		}
		return 1
	}
	return cmp.Or(cmp.Compare(blind(a), blind(b)), cmp.Compare(b.share, a.share), cmp.Compare(b.length, a.length))
}

func (c *candidate) tip() Vec { return c.line[len(c.line)-1] }

// tubeFacts are the sums over the fronts of a tube from which its checks are made.
type tubeFacts struct {
	diameters []float64
	// round are the fronts as round as those of a tube, and branches the side
	// branches that count.
	round, branches int
	// touch and hu are the means of the fronts.
	touch, hu float64
}

// chain lists the fronts from the caecum to an end, and counts the side branches on
// the way.
func chain(all []*front, end *front) (fronts []*front, branches int) {
	for f, from := end, -1; ; f = all[f.parent] {
		fronts = append(fronts, f)
		for _, child := range f.children {
			if child != from && float64(all[child].height+1)*layerMm >= branchMm {
				branches++
			}
		}
		if f.parent < 0 {
			break
		}
		from = f.id
	}
	slices.Reverse(fronts)
	return fronts, branches
}

// factsOf sums up the fronts of a candidate.
func (s *scene) factsOf(c *candidate) tubeFacts {
	var out tubeFacts
	for _, f := range c.fronts {
		out.diameters = append(out.diameters, f.diameter)
		if f.long <= roundLong*f.diameter+2*cellMm {
			out.round++
		}
		out.touch += f.touch / float64(len(c.fronts))
		out.hu += s.middleHu(f) / float64(len(c.fronts))
	}
	return out
}

// jumps reports whether the fronts lie farther apart than those of a tube.
func (c *candidate) jumps() bool {
	if c.length > mostStep*layerMm*float64(len(c.fronts)) { // the wave runs through a lump
		return true
	}
	for i := 1; i < len(c.line); i++ {
		if trunk.Length(trunk.Minus(c.line[i], c.line[i-1])) > longestStep*layerMm {
			return true
		}
	}
	return false
}

// candidate follows a chain back to the caecum. It is nil for one that is no tube.
func (s *scene) candidate(all []*front, end *front) *candidate {
	c := &candidate{}
	branches := 0
	c.fronts, branches = chain(all, end)
	c.trim()
	c.fronts = s.tissue(c.fronts)
	if len(c.fronts) < 3 || s.fromCaecum(c.fronts[0]) > leavesMm {
		return nil
	}
	for _, f := range c.fronts {
		c.line = append(c.line, f.centre)
	}
	c.length = length(c.line)
	facts := s.factsOf(c)
	facts.branches = branches
	c.diameter = median(facts.diameters)
	if c.jumps() || c.length < leastLengthMm || c.length > mostLengthMm || c.diameter < leastDiameterMm || c.diameter > s.maxDiameterMm {
		return nil
	}
	s.check(c, facts)
	return c
}

// check makes the checks of a candidate, and takes the share of those it passes.
func (s *scene) check(c *candidate, facts tubeFacts) {
	last := c.fronts[max(0, len(c.fronts)-endFronts):]
	ending, against := 0.0, 0.0
	for _, f := range last {
		ending = max(ending, f.diameter)
		against += f.touch / endFronts
	}
	c.checks = []bowel.Check{
		{Name: checkRound, Passed: float64(facts.round) >= roundShare*float64(len(c.fronts))},
		{Name: checkBlind, Passed: against <= endTouch},
		{Name: checkCalibre, Passed: ending >= keptPart*c.diameter && share(facts.diameters, 0.9) <= widens*share(facts.diameters, 0.1)},
		{Name: checkVessel, Passed: facts.hu <= s.soft+vesselHu},
		{Name: checkBranch, Passed: facts.branches <= 1},
		{Name: checkBase, Passed: c.line[0][2] <= s.caecum.lowest[2]+belowMm},
		{Name: checkFree, Passed: facts.touch <= alongTouch},
		{Name: checkLumen, Passed: s.gasIn(c.fronts[1:])},
		{Name: checkSlices, Passed: s.SliceMm <= 2.01},
		{Name: checkCaecum, Passed: s.caecum.basis == BasisLarge},
	}
	n := 0
	for _, k := range c.checks {
		if k.Passed {
			n++
		}
	}
	c.share = round2(float64(n) / float64(len(c.checks)))
}

// trim leaves out the first fronts, which spread over the wall of the caecum
// before they are those of the tube.
func (c *candidate) trim() {
	const most = 10
	keep := 0
	for k := 0; k < min(most, len(c.fronts)-1); k++ {
		f, next := c.fronts[k], c.fronts[k+1]
		if keep == k && f.long > roundLong*f.diameter+2*cellMm || trunk.Length(trunk.Minus(next.centre, f.centre)) > longestStep*layerMm {
			keep = k + 1
		}
	}
	c.fronts = c.fronts[keep:]
}

// fromCaecum is the distance of a front from the content of the caecum.
func (s *scene) fromCaecum(f *front) float64 {
	least := math.Inf(1)
	for _, i := range f.cells {
		least = min(least, math.Sqrt(float64(s.off[i])))
	}
	return least
}

// tissue is the first run of fronts that hold tissue or gas and more than its blur.
func (s *scene) tissue(all []*front) []*front {
	for k, f := range all {
		n := 0
		for _, i := range f.cells {
			if s.Hu[i] < gasHu || float64(s.Hu[i]) >= s.middle {
				n++
			}
		}
		if float64(n) < tissueShare*float64(len(f.cells)) {
			return all[:k]
		}
	}
	return all
}

// gasIn reports whether gas shows in some fronts.
func (s *scene) gasIn(all []*front) bool {
	return slices.ContainsFunc(all, func(f *front) bool {
		n := 0
		for _, i := range f.cells {
			if s.Hu[i] < gasHu {
				n++
			}
		}
		return n >= leastGasCells
	})
}

// middleHu is the mean value close to the middle of a front.
func (s *scene) middleHu(f *front) float64 {
	sum, n := 0.0, 0.0
	for _, i := range f.cells {
		if trunk.Length(trunk.Minus(s.Place(int(i)), f.centre)) <= max(1.5*cellMm, f.diameter/4) {
			sum, n = sum+float64(s.Hu[i]), n+1
		}
	}
	if n == 0 { // a bent front has its middle outside
		return s.soft
	}
	return sum / n
}

func length(line []Vec) float64 {
	sum := 0.0
	for i := 1; i < len(line); i++ {
		sum += trunk.Length(trunk.Minus(line[i], line[i-1]))
	}
	return sum
}

// share is the value below which a part of some values lies.
func share(all []float64, part float64) float64 {
	sorted := slices.Sorted(slices.Values(all))
	return sorted[int(part*float64(len(sorted)-1)+0.5)]
}

func median(all []float64) float64 {
	if len(all) == 0 {
		return math.NaN()
	}
	sorted := slices.Sorted(slices.Values(all))
	return (sorted[len(sorted)/2] + sorted[(len(sorted)-1)/2]) / 2
}
