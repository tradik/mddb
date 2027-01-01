package vessels

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// stationMm is the distance of the cross-sections.
	stationMm = 2.5
	passes    = 3 // of measuring and moving the line into the middle
	// lineSigma is over how many points a line is smoothed.
	lineSigma = 1.5
	// A cross-section is that of a tube when an edge shows on this part of it and
	// it is not flatter.
	tubeClear, tubeFlat = 0.45, 0.4
	// flatRun is the number of cross-sections in a row that end a tube.
	flatRun = 3
)

// station is a cross-section of a course.
type station struct {
	section
	dist float64 // from the origin of the course
	// disturbed says why it does not count for a comparison.
	disturbed string
	calcium   deposit
}

// course is a vessel from where it leaves another one to its end.
type course struct {
	// parent is the course it leaves, -1 for the trunk, and joint the station of
	// the parent there.
	parent, joint int
	gap           float64
	stations      []station
	// cut: the rest of the line was not that of a tube.
	cut  bool
	dead bool
	end  string
}

// courses measures the paths from the index first on.
func (t *tree) measure(ctx context.Context, first int) error {
	made := make([]course, len(t.forest.paths)-first)
	// A course is trimmed by the radius of its parent, so that of the path is
	// enough and all can be measured at once.
	err := parallel(ctx, len(made), func(k int) { made[k] = t.courseOf(&t.forest.paths[first+k]) })
	if err != nil {
		return err
	}
	for k := range made {
		c := &made[k]
		if c.parent >= 0 {
			parent := &t.courses[c.parent]
			c.dead = c.dead || parent.dead
			if !c.dead {
				c.joint = parent.nearest(c.stations[0].at)
				// What hangs on the part that was cut off has no vessel to come from.
				last := parent.stations[len(parent.stations)-1].at
				reach := 2*parent.stations[c.joint].grid + c.gap + 6
				c.dead = parent.cut && distance(last, c.stations[0].at) > reach && c.joint == len(parent.stations)-1
			}
		}
		if c.dead {
			t.rejected++
		}
		t.courses = append(t.courses, *c)
	}
	return nil
}

func (c *course) nearest(p Vec) int {
	best, least := 0, math.Inf(1)
	for i := range c.stations {
		if d := distance(c.stations[i].at, p); d < least {
			best, least = i, d
		}
	}
	return best
}

func (t *tree) courseOf(p *path) course {
	c := course{parent: p.parent, joint: 0, gap: p.gap}
	line, grid := t.lineOf(p)
	if len(line) < 3 {
		c.dead = true
		return c
	}
	for pass := range passes {
		line = resampled(smoothed(line, lineSigma), stationMm)
		c.stations = t.stationsOn(line, grid, pass > 0)
		if pass < passes-1 {
			c.centre(line)
		}
	}
	for i := 1; i < len(c.stations); i++ {
		c.stations[i].dist = c.stations[i-1].dist + distance(c.stations[i].at, c.stations[i-1].at)
	}
	c.trim(t.work.lattice.Size[0])
	if t.system == Arterial && !c.dead {
		c.leave(&t.scale, foreignWide*t.work.smallest)
	}
	return c
}

// stationsOn measures a cross-section at every place of a line. grid gives the
// radius to expect there.
func (t *tree) stationsOn(line []Vec, grid func(Vec) float64, measuredBefore bool) []station {
	out := make([]station, len(line))
	for i := range line {
		radius := grid(line[i])
		if measuredBefore { // what was measured before is closer
			radius = max(0.8*radius, min(1.8*radius, radius+0.5))
		}
		out[i] = station{section: t.work.measure(line[i], direction(line, i), radius, &t.scale, t.set, t.blocked)}
	}
	return out
}

// centre moves the places of a line to the middles of their cross-sections, where
// these show well and lie close.
func (c *course) centre(line []Vec) {
	for i := range line {
		s := &c.stations[i].section
		if s.clear < tubeClear {
			continue
		}
		if move := trunk.Minus(s.middle, s.at); trunk.Length(move) < s.grid+1 {
			line[i] = s.middle
		}
	}
}

// trim cuts a course off where its cross-sections are no longer those of a tube:
// there it has run into a plate of bone or into an organ.
func (c *course) trim(cell float64) {
	run := 0
	for i := range c.stations {
		if s := &c.stations[i]; s.clear >= tubeClear && s.shortest >= tubeFlat*s.longest {
			run = 0
			continue
		}
		if run++; run == flatRun {
			c.stations, c.cut = c.stations[:i-flatRun+1], true
			break
		}
	}
	// At the very end the line runs out of the vessel.
	for len(c.stations) > 0 && c.stations[len(c.stations)-1].equivalent < cell {
		c.stations = c.stations[:len(c.stations)-1]
	}
	c.dead = len(c.stations) < 3
}

// lineOf is the line through the cells of a path without the part inside its
// parent, and the radius the cells give at a place.
func (t *tree) lineOf(p *path) ([]Vec, func(Vec) float64) {
	f := t.forest
	cells := p.cells
	if p.parent >= 0 && p.gap == 0 {
		parent := f.paths[p.parent].cells
		joint := parent[min(p.joint, len(parent)-1)]
		middle, radius := f.l.middle(int(joint)), f.radius(joint)
		for len(cells) > 0 && distance(f.l.middle(int(cells[0])), middle) < radius {
			cells = cells[1:]
		}
	}
	line, radii := make([]Vec, len(cells)), make([]float64, len(cells))
	for i, cell := range cells {
		line[i], radii[i] = f.l.middle(int(cell)), f.radius(cell)
	}
	return line, func(at Vec) float64 {
		best, least := 0, math.Inf(1)
		for i := range line {
			if d := distance(line[i], at); d < least {
				best, least = i, d
			}
		}
		sum, n := 0.0, 0.0
		for i := max(0, best-2); i <= min(len(radii)-1, best+2); i++ {
			sum, n = sum+radii[i], n+1
		}
		return sum / n
	}
}

// smoothed moves every point to the weighted mean of those around it. The ends
// stay where they are.
func smoothed(line []Vec, sigma float64) []Vec {
	out := make([]Vec, len(line))
	for i := range line {
		reach := min(i, len(line)-1-i, int(3*sigma))
		var sum Vec
		weight := 0.0
		for k := -reach; k <= reach; k++ {
			g := math.Exp(-float64(k*k) / (2 * sigma * sigma))
			sum, weight = trunk.Along(sum, line[i+k], g), weight+g
		}
		out[i] = trunk.Along(Vec{}, sum, 1/weight)
	}
	return out
}

// resampled puts points a step apart on a line.
func resampled(line []Vec, step float64) []Vec {
	out := []Vec{line[0]}
	left := step
	for i := 1; i < len(line); i++ {
		a, length := line[i-1], distance(line[i-1], line[i])
		for length > 0 && left <= length {
			a = between(a, line[i], left/length)
			out = append(out, a)
			length, left = distance(a, line[i]), step
		}
		left -= length
	}
	if left < step/2 {
		out = append(out, line[len(line)-1])
	}
	return out
}

// direction is that of a line at a point.
func direction(line []Vec, i int) Vec {
	return unit(trunk.Minus(line[min(len(line)-1, i+2)], line[max(0, i-2)]))
}
