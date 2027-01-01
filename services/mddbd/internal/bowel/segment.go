package bowel

import (
	"context"
	"math"
)

const (
	// leastRadiusMm and leastTraceMl are the least size of lumen that is followed.
	leastRadiusMm = 4.0
	leastTraceMl  = 2.0
)

// traced is a segment while it is measured.
type traced struct {
	line     []Vec
	sections []section
	// part is the region of the lumen it belongs to.
	part int
	// cells are those of the lumen next to it, and lengthMm its length.
	cells    []int32
	lengthMm float64
	// profiles are what lies outside the gas at every section.
	profiles [][]profile
	edges    []int
	class    string
	basis    []string
	spots    []spot
	// wall is the thickness at every section, nil where it cannot be measured.
	wall []*float64
}

// lumen reports whether a kind of cell is inside bowel.
func lumen(what uint8) bool { return what >= gas }

// lumens are the cells inside bowel.
func (c *scene) lumens() []bool {
	set := make([]bool, len(c.what))
	for i, what := range c.what {
		set[i] = lumen(what)
	}
	return set
}

// trace follows the lumen where it is wide enough.
func (c *scene) trace(ctx context.Context) ([]*traced, error) {
	var out []*traced
	for number, part := range c.grid.Components(c.lumens(), int(leastTraceMl*1000/c.grid.CellVolume())) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := c.patchOf(part, 1)
		lines := p.paths()
		wide := 0.0
		for _, d := range p.depth {
			wide = max(wide, math.Sqrt(float64(d)))
		}
		if wide < leastRadiusMm {
			continue
		}
		first := len(out)
		for _, line := range lines {
			t := &traced{part: number}
			t.line, t.sections = c.sections(line, p.radiusAt)
			at := lengths(t.line)
			t.lengthMm = at[len(at)-1]
			out = append(out, t)
		}
		c.share(out[first:], part)
	}
	for _, t := range out {
		c.lineAlong(t)
		c.classify(t)
	}
	return out, ctx.Err()
}

// radiusAt is about half the width of the lumen at a place.
func (p *patch) radiusAt(at Vec) float64 {
	i, ok := p.at(at)
	if !ok || !lumen(p.what[i]) {
		return leastRadiusMm
	}
	// Beside the patch another region can lie.
	if j := p.innerOf(i); j >= 0 {
		return math.Sqrt(float64(p.depth[j]))
	}
	return leastRadiusMm
}

// innerOf is the number of a cell of the scene in the patch, -1 beyond it.
func (p *patch) innerOf(i int) int32 {
	x, y, z := p.scene.grid.Place(i)
	x, y, z = x-p.from[0], y-p.from[1], z-p.from[2]
	if x < 0 || y < 0 || z < 0 || x >= p.grid.NX || y >= p.grid.NY || z >= p.grid.NZ {
		return -1
	}
	return int32(p.grid.Index(x, y, z)) // #nosec G115 -- a cell of the patch
}

// nearest is the section closest to a place, relative to its size, so that a
// wide segment keeps its wall beside a narrow branch.
func nearest(all []*traced, p Vec) (of, at int) {
	best := math.Inf(1)
	for k, t := range all {
		for i := range t.sections {
			s := &t.sections[i]
			size, x, y, z := s.calibre+leastRadiusMm, s.centre[0]-p[0], s.centre[1]-p[1], s.centre[2]-p[2]
			if d := (x*x + y*y + z*z) / (size * size); d < best {
				best, of, at = d, k, i
			}
		}
	}
	return of, at
}

// share gives every cell of a region to one of its segments, and the profiles at
// its edge to the sections.
func (c *scene) share(all []*traced, part []int32) {
	if len(all) == 0 {
		return
	}
	for _, t := range all {
		t.profiles, t.edges = make([][]profile, len(t.sections)), make([]int, len(t.sections))
	}
	if len(all) == 1 {
		all[0].cells = part
		return
	}
	for _, i := range part {
		of, _ := nearest(all, c.place(int(i)))
		all[of].cells = append(all[of].cells, i)
	}
}

// lineAlong looks at the wall around every section.
func (c *scene) lineAlong(t *traced) {
	one := []*traced{t}
	for _, i := range c.edgeCells(t.cells) {
		_, at := nearest(one, c.place(int(i)))
		t.edges[at]++
		if p, ok := c.profileAt(i); ok {
			t.profiles[at] = append(t.profiles[at], p)
		}
	}
}

// liningAround is how the wall looks around a section and its neighbours.
func (t *traced) liningAround(at, reach int) lining {
	var all []profile
	edge := 0
	for i := max(0, at-reach); i < min(len(t.sections), at+reach+1); i++ {
		all = append(all, t.profiles[i]...)
		edge += t.edges[i]
	}
	return newLining(edge, all)
}

// usable are the sections that show the whole lumen.
func (t *traced) usable() []int {
	var out []int
	for i := range t.sections {
		if s := &t.sections[i]; !s.clipped && !s.atEnd && s.calibre > 0 {
			out = append(out, i)
		}
	}
	return out
}

// calibres are those of the usable sections, each the median of three so that a
// single fold does not count.
func (t *traced) calibres() (at []int, mm []float64) {
	at = t.usable()
	for k := range at {
		var near []float64
		for j := max(0, k-1); j <= min(len(at)-1, k+1); j++ {
			near = append(near, t.sections[at[j]].calibre)
		}
		mm = append(mm, median(near))
	}
	return at, mm
}
