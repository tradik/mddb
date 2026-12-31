package bowel

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

const (
	// profileStep is the distance of the values of a profile in mm, and
	// profileCount their number: 15 mm.
	profileStep  = 0.5
	profileCount = 31
	// profileInside is how far inside the gas the edge is looked for from.
	profileInside = 2.0
	// fatRunMm is how long fat must follow to be the fat outside, and leastRunHu how
	// far its mean may lie from the usual value.
	fatRunMm  = 3.0
	fatMeanHu = 20
	// bareHu is how much denser than fat the first millimetres outside gas are at
	// most, in the median, when no wall shows. The wall of a distended loop
	// is often thinner than the scan resolves and then looks the same.
	bareHu = 8
	// wallFromMm and wallToMm enclose where a thin wall shows beside gas.
	wallFromMm, wallToMm = 1.0, 3.0
)

// profile are the values from the edge of gas outwards, less those of the fat
// that follows.
type profile struct {
	cell  int32
	rise  [profileCount]float32
	fatAt float64
}

// slope is the direction in which the values rise at a place.
func (c *scene) slope(p Vec) (Vec, bool) {
	var d Vec
	for axis := range d {
		step := Vec{}
		step[axis] = c.grid.Size[axis]
		up, okUp := c.At(trunk.Along(p, step, 1))
		down, okDown := c.At(trunk.Along(p, step, -1))
		if !okUp || !okDown {
			return d, false
		}
		d[axis] = (up - down) / c.grid.Size[axis]
	}
	d = unit(d)
	return d, d != Vec{}
}

// edgeFrom is the place where gas ends on the way from p along d.
func (c *scene) edgeFrom(p, d Vec) (Vec, bool) {
	const step = profileStep / 2
	from := trunk.Along(p, d, -profileInside)
	before, ok := c.At(from)
	if !ok || before >= gasHu {
		return p, false
	}
	for way := step; way <= 2*profileInside+2; way += step {
		hu, ok := c.At(trunk.Along(from, d, way))
		if !ok {
			return p, false
		}
		if hu >= gasHu {
			return trunk.Along(from, d, way-step*(hu-gasHu)/(hu-before)), true
		}
		before = hu
	}
	return p, false
}

// profileAt looks outwards from a cell at the edge of gas. ok is false where no
// fat follows, so that a wall cannot be told from what lies behind it.
func (c *scene) profileAt(cell int32) (out profile, ok bool) {
	p := c.place(int(cell))
	d, ok := c.slope(p)
	if !ok {
		return out, false
	}
	edge, ok := c.edgeFrom(p, d)
	if !ok {
		return out, false
	}
	out.cell = cell
	var hu [profileCount]float64
	for i := range hu {
		if hu[i], ok = c.At(trunk.Along(edge, d, float64(i)*profileStep)); !ok {
			return out, false
		}
	}
	const run = int(fatRunMm / profileStep)
	for from := 2; from+run <= profileCount; from++ {
		sum := 0.0
		for _, v := range hu[from : from+run] {
			sum += v
		}
		mean := sum / float64(run)
		if math.Abs(mean-c.tones.fat) > fatMeanHu || math.Abs(hu[from]-c.tones.fat) > fatSpreadHu {
			continue
		}
		out.fatAt = float64(from) * profileStep
		for i, v := range hu[:from+run] {
			out.rise[i] = float32(v - mean)
		}
		return out, true
	}
	return out, false
}

// edgeCells are the cells of gas with something else than bowel contents beside
// them.
func (c *scene) edgeCells(part []int32) []int32 {
	var out []int32
	for _, i := range part {
		edge := false
		if c.what[i] == gas {
			c.grid.Neighbours(int(i), func(j int) { edge = edge || c.what[j] < stool && c.what[j] != gas })
		}
		if edge {
			out = append(out, i)
		}
	}
	return out
}

// lining is how the surroundings of gas look.
type lining struct {
	// judged is the number of profiles, edge that of the places looked at.
	edge, judged int
	// rise is the median of the profiles.
	rise [profileCount]float64
}

func newLining(edge int, profiles []profile) lining {
	l := lining{edge: edge, judged: len(profiles)}
	if len(profiles) == 0 {
		return l
	}
	all := make([]float64, len(profiles))
	for i := range l.rise {
		for k := range profiles {
			all[k] = float64(profiles[k].rise[i])
		}
		l.rise[i] = median(all)
	}
	return l
}

// bump is how much denser than fat the first millimetres outside gas are.
func (l *lining) bump() float64 {
	return slices.Max(l.rise[int(wallFromMm/profileStep) : int(wallToMm/profileStep)+1])
}

// bare reports whether no wall shows between gas and fat, with enough places to
// say so.
func (l *lining) bare() bool {
	return l.judged >= leastJudged && float64(l.judged) >= leastJudgedShare*float64(l.edge) && l.bump() <= bareHu
}

const (
	leastJudged      = 15
	leastJudgedShare = 0.3
)

// thinPart is how high above fat a wall must be, as a part of the step from fat to
// soft tissue. The blur of the scan makes a thinner wall lower and not narrower,
// so its width says nothing any more.
const thinPart = 0.4

// thickness is the width of the wall at half its height above fat. ok is false
// when no wall shows, or a wall thinner than the scan resolves.
func (l *lining) thickness(t tones) (mm float64, ok bool) {
	top, at := 0.0, 0
	for i := int(wallFromMm / profileStep); i < profileCount; i++ {
		if l.rise[i] > top {
			top, at = l.rise[i], i
		}
	}
	if top < thinPart*(t.soft-t.fat) {
		return 0, false
	}
	end := at
	for end < profileCount-1 && l.rise[end] >= top/2 {
		end++
	}
	past := 1.0
	if fall := l.rise[end-1] - l.rise[end]; fall > 0 {
		past = min(1, (l.rise[end-1]-top/2)/fall)
	}
	return (float64(end-1) + past) * profileStep, true
}
