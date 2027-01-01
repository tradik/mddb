package aorta

import (
	"math"
	"sort"
)

const (
	// splitRatio is the largest ratio of the diameters below and above a place
	// at which the vessel may have parted there.
	splitRatio = 0.84
	// iliacMost is the largest diameter in mm of what follows then. A vessel
	// that stays wider is still the aorta, below a wide part.
	iliacMost = 18
	// splitAbove and splitBelow are the numbers of cross-sections compared.
	splitAbove, splitBelow = 10, 4

	branchMin, branchMax = 3, 11 // mm, radii
	branchMm             = 35    // how far the two vessels are followed
	branchGrid           = 4
	branchSide           = 45 // mm from the aorta to the places tried
	branchMove           = 5  // mm from height to height
	// clearlyNext is the cost up to which no other place is tried for a circle
	// at the next height: round, about as wide and close by.
	clearlyNext = -1.5
	// branchFound is the part of the heights at which a branch has to show.
	branchFound = 0.6
	// branchThin and branchWide enclose the radius of a branch as a part of that
	// of the aorta, and branchApart is how far apart two of them lie, as a part of
	// the sum of their radii.
	branchThin, branchWide, branchApart = 0.35, 0.85, 0.8
)

// narrowing is the cross-section below which the diameter falls most and stays
// low, len(sections) without one.
func (v *vessel) narrowing() int {
	n := len(v.sections)
	diameters := make([]float64, n)
	for i := range v.sections {
		diameters[i] = v.sections[i].shape.equivalent()
	}
	at, best := n, splitRatio
	for i := splitAbove; i <= n-splitBelow; i++ {
		rest := append([]float64(nil), diameters[i:]...)
		sort.Float64s(rest)
		most := rest[len(rest)*9/10]
		if ratio := most / median(diameters[i-splitAbove:i]); most <= iliacMost && ratio < best {
			at, best = i, ratio
		}
	}
	return at
}

// fork is two vessels below a place of the aorta.
type fork struct {
	// lines are the left and the right one, downstream.
	lines [2][]node
	// misfit is how badly they match the aorta there, in mm.
	misfit float64
}

// forkAt looks for the two vessels the aorta parts into at a place, nil when
// they do not both show.
func (s *survey) forkAt(end *section, contrast bool) *fork {
	found := s.branchesAt(end, contrast)
	var best *fork
	for _, a := range found {
		for _, b := range found {
			i := len(a) / 2
			if a[i].at[0]-b[i].at[0] < branchApart*(a[i].prior+b[i].prior) {
				continue // a is the left one
			}
			// Where the aorta parts, both touch each other and lie on either side of
			// its middle.
			middle, between := a[0].at.plus(b[0].at).times(0.5).minus(end.origin), a[0].at.minus(b[0].at)
			misfit := math.Hypot(middle[0], middle[1]) + math.Abs(a[0].prior-b[0].prior) +
				math.Abs(math.Hypot(between[0], between[1])-a[0].prior-b[0].prior) + s.cell[2]*float64(lostAbove(a)+lostAbove(b))/2
			if best == nil || misfit < best.misfit {
				best = &fork{[2][]node{a, b}, misfit}
			}
		}
	}
	return best
}

// branchesAt lists the vessels around and below a place that the aorta can part
// into.
func (s *survey) branchesAt(end *section, contrast bool) (found [][]node) {
	top := int(math.Round((end.origin[2] - s.origin[2]) / s.cell[2]))
	down := int(branchMm / s.cell[2])
	if top-down < 0 {
		return nil
	}
	// They are looked for where they already lie apart, and followed both ways.
	start := top - down/2
	plane, radius := s.plane(start), end.shape.equivalent()/2
	var tried []circle
	for dy := float64(-branchSide); dy <= branchSide; dy += branchGrid {
		for dx := float64(-branchSide); dx <= branchSide; dx += branchGrid {
			c, ok := s.circleAt(plane, end.origin[0]+dx, end.origin[1]+dy, branchMin, branchMax)
			if !ok || (c.hu > s.soft+contrastAboveSoft) != contrast || c.r < branchThin*radius || c.r > branchWide*radius {
				continue
			}
			if known(tried, c) {
				continue
			}
			tried = append(tried, c)
			if line := s.follow(c, start, top, top-down, end); line != nil {
				found = append(found, line)
			}
		}
	}
	return found
}

// lostAbove is the number of heights at the upper end where a branch does not
// show, because the vessel has not parted yet.
func lostAbove(line []node) int {
	n := 0
	for !line[n].trusted { // the place it was found at always is
		n++
	}
	return n
}

// known tells whether a circle is one of those found from other places.
func known(circles []circle, c circle) bool {
	for _, k := range circles {
		if math.Hypot(k.x-c.x, k.y-c.y) < 2 && math.Abs(k.r-c.r) < 1 {
			return true
		}
	}
	return false
}

// follow tracks a branch from a circle at height start up to the aorta and down
// to height last. It is nil when the branch is lost or does not come from the
// aorta.
func (s *survey) follow(c circle, start, top, last int, end *section) []node {
	up, seenUp := s.steps(c, start, top)
	if from := up[len(up)-1].at.minus(end.origin); math.Hypot(from[0], from[1]) > end.shape.longest/2+2 {
		return nil
	}
	down, seenDown := s.steps(c, start, last)
	if float64(seenUp+seenDown) < branchFound*float64(top-last) {
		return nil
	}
	line := make([]node, 0, len(up)+len(down)+1)
	for i := len(up) - 1; i >= 0; i-- {
		line = append(line, up[i])
	}
	return append(append(line, node{vec{c.x, c.y, s.height(start)}, c.r, true}), down...)
}

// steps goes from height to height to the nearest circle of about the same size
// and counts the heights that have one.
func (s *survey) steps(c circle, from, to int) (line []node, seen int) {
	step := 1
	if to < from {
		step = -1
	}
	for z := from; z != to; {
		z += step
		next, best := c, math.Inf(1)
		for _, d := range [5][2]float64{{0, 0}, {3, 0}, {-3, 0}, {0, 3}, {0, -3}} {
			n, ok := s.circleAt(s.plane(z), c.x+d[0], c.y+d[1], branchMin, branchMax)
			moved := math.Hypot(n.x-c.x, n.y-c.y)
			if cost := moved + 2*math.Abs(n.r-c.r) - 4*n.round; ok && moved < branchMove && math.Abs(n.r-c.r) < 0.35*c.r+1 && cost < best {
				next, best = n, cost
			}
			if best < clearlyNext {
				break
			}
		}
		shows := !math.IsInf(best, 1)
		if shows {
			seen++
		}
		c = next
		line = append(line, node{vec{c.x, c.y, s.height(z)}, c.r, shows})
	}
	return line, seen
}
