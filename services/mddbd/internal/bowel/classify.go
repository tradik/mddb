package bowel

import (
	"fmt"
	"math"
)

const (
	// asideFrom is where the ascending and the descending colon lie.
	asideFrom = 0.55
	// frontReachMm is how close to the front wall the transverse colon lies, and
	// lyingPart how much of its direction runs from side to side.
	frontReachMm = 55
	lyingPart    = 0.7
	// scallopRun is the length in sections over which folds are looked for.
	scallopRun = 4
	// scalloped and smooth are the changes of the calibre from fold to fold as a
	// part of the calibre.
	scalloped, smoothWall = 0.08, 0.05
	wideMm, narrowMm      = 30, 25
	stoolFrom             = 0.15
	// leastScore of the marks below gives a class.
	leastScore = 3
	// The stomach lies below the left lung, above stomachMm under the lowest height
	// with much lung, between the sides stomachRight and stomachLeft.
	stomachMm                 = 60
	stomachRight, stomachLeft = -0.2, 0.6
	stomachWideMm             = 20
	stomachLong               = 6
	rectumBesideMm            = 35
	rectumFrontMm             = 75
)

// shares are the parts of a segment for which something holds.
type shares struct{ aside, front, pelvic, rectum float64 }

func (c *scene) sharesOf(t *traced) (s shares) {
	n := 0.0
	for k, p := range t.line {
		at, ok := c.spotOf(p)
		t.spots = append(t.spots, at)
		if !ok {
			continue
		}
		n++
		add := func(to *float64, holds bool) {
			if holds {
				*to++
			}
		}
		add(&s.aside, !at.pelvic && math.Abs(at.aside) >= asideFrom)
		lying := math.Abs(direction(t.line, k, 2*tangentMm)[0]) >= lyingPart
		add(&s.front, !at.pelvic && math.Abs(at.aside) < asideFrom && lying && at.frontMm <= frontReachMm && p[2] >= c.divide.ZMm-2*tangentMm)
		add(&s.pelvic, at.pelvic)
		add(&s.rectum, at.pelvic && math.Abs(at.besideMm) <= rectumBesideMm && at.toColumnMm <= rectumFrontMm)
	}
	n = max(1, n)
	return shares{s.aside / n, s.front / n, s.pelvic / n, s.rectum / n}
}

// scallops is how much the calibre changes from fold to fold; ok is false for a
// segment too short to say.
func (t *traced) scallops() (part float64, ok bool) {
	at := t.usable()
	if len(at) <= 2*scallopRun {
		return 0, false
	}
	var off []float64
	for k := range at {
		mean, count := 0.0, 0.0
		for j := max(0, k-scallopRun); j <= min(len(at)-1, k+scallopRun); j++ {
			mean, count = mean+t.sections[at[j]].calibre, count+1
		}
		off = append(off, math.Abs(t.sections[at[k]].calibre*count/mean-1))
	}
	// The median passes over a single change of the calibre.
	return median(off), true
}

// stoolShare is the part of the lumen that is stool.
func (c *scene) stoolShare(t *traced) float64 {
	n := 0
	for _, i := range t.cells {
		if c.what[i] == stool {
			n++
		}
	}
	return float64(n) / float64(max(1, len(t.cells)))
}

// classify names the kind of bowel a segment looks like, with what that rests on.
func (c *scene) classify(t *traced) {
	s := c.sharesOf(t)
	_, mm := t.calibres()
	usual := median(mm)
	t.class = ClassUndetermined
	if c.stomachLike(t) {
		t.class, t.basis = ClassStomach, []string{"wide lumen below the left lung, near the middle"}
		return
	}
	if s.rectum >= 0.6 {
		t.class, t.basis = ClassRectum, []string{"in the pelvis, in the middle, in front of the sacrum"}
		return
	}
	folds, long := t.scallops()
	stools := c.stoolShare(t)
	folded := long && folds >= scalloped || stools >= stoolFrom
	even := long && folds <= smoothWall && stools < stoolFrom
	large, small := 0, 0
	say := func(score *int, by int, holds bool, format string, args ...any) {
		if holds {
			*score += by
			t.basis = append(t.basis, fmt.Sprintf(format, args...))
		}
	}
	say(&large, 2, s.aside >= 0.5, "along the side of the abdomen for %.0f %% of its length", 100*s.aside)
	say(&large, 2, s.aside < 0.5 && s.aside+s.front >= 0.5 && folded, "along the side or from side to side behind the front wall for %.0f %% of its length", 100*(s.aside+s.front))
	say(&large, 1, usual >= wideMm, "median calibre of %.0f mm", usual)
	say(&large, 1, long && folds >= scalloped, "calibre changes by %.0f %% from fold to fold, as between haustra", 100*folds)
	say(&large, 1, stools >= stoolFrom, "content with many small bubbles, as stool has")
	// Gas in a transverse colon full of stool is narrow, too, but not even, and
	// some of the stool shows.
	say(&small, 2, stools < littleStool && s.aside <= 0.2 && s.pelvic < 0.5 && (even || s.front < 0.5), "in the middle of the abdomen")
	say(&small, 1, usual < narrowMm, "median calibre of %.0f mm", usual)
	say(&small, 1, even, "even calibre without haustra")
	switch {
	case large >= leastScore && large > small:
		t.class = ClassLarge
	case small >= leastScore && small > large:
		t.class = ClassSmall
	}
}

// stomachLike reports whether a segment lies where the stomach does. Without the
// lung in the scan that cannot be said.
func (c *scene) stomachLike(t *traced) bool {
	if math.IsInf(c.lungLow, 1) {
		return false
	}
	middle := t.line[len(t.line)/2]
	at, ok := c.spotOf(middle)
	widest := 0.0
	_, mm := t.calibres()
	for _, v := range mm {
		widest = max(widest, v)
	}
	return ok && middle[2] >= c.lungLow-stomachMm && at.aside >= stomachRight && at.aside <= stomachLeft &&
		widest >= stomachWideMm && t.lengthMm <= stomachLong*widest
}
