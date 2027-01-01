package bodycomp

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/spine"
)

// column is where the vertebral column crosses a plane.
type column struct {
	x           float64
	front, back float64 // y of the front and the back of the vertebral body
	half        float64 // half its width
	known       bool
}

const (
	// usualDepth and usualWidth are those of a lumbar vertebral body in mm.
	usualDepth, usualWidth = 34, 46
	// aside is how far from the middle of the trunk the column is searched.
	aside = 35
	// enough is the least number of bone cells of a column.
	enough = 20
)

// columns finds the column in every plane: from the levels, or else from the
// bone in the middle of the back.
func columns(p *trunk.Planes, s *spine.Spine, bone float64) []column {
	if s != nil && len(s.Centreline) > 0 {
		return columnsOf(p, s)
	}
	out := make([]column, p.Grid.NZ)
	var found []column
	for z := range out {
		if c, ok := searchColumn(p, z, bone); ok {
			out[z] = c
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return out
	}
	usual := usualColumn(found)
	for z := range out {
		if !out[z].known {
			out[z] = usual
		}
	}
	return out
}

// columnsOf takes the column in every plane from the levels.
func columnsOf(p *trunk.Planes, s *spine.Spine) []column {
	out := make([]column, p.Grid.NZ)
	depth, width := usualDepth/2.0, usualWidth/2.0
	if len(s.Vertebrae) > 0 {
		middle := s.Vertebrae[len(s.Vertebrae)/2]
		depth, width = middle.DepthMm/2, middle.WidthMm/2
	}
	for z := range out {
		at := nearest(s.Centreline, p.Height(z))
		out[z] = column{x: at[0], front: at[1] - depth, back: at[1] + depth, half: width, known: true}
	}
	return out
}

// usualColumn has the median of every place of some columns.
func usualColumn(found []column) column {
	usual := column{known: true, half: usualWidth / 2}
	for _, part := range []func(*column) *float64{
		func(c *column) *float64 { return &c.x }, func(c *column) *float64 { return &c.front }, func(c *column) *float64 { return &c.back },
	} {
		all := make([]float64, len(found))
		for i := range found {
			all[i] = *part(&found[i])
		}
		*part(&usual) = median(all)
	}
	return usual
}

func nearest(line []spine.Place, z float64) trunk.Vec {
	best := line[0].Mm
	for _, p := range line {
		if math.Abs(p.Mm[2]-z) < math.Abs(best[2]-z) {
			best = p.Mm
		}
	}
	return best
}

func searchColumn(p *trunk.Planes, z int, bone float64) (column, bool) {
	body, values := p.Grid.Layer(p.Body, z), p.LayerOf(z)
	var x0, y0, n float64
	for i, in := range body {
		if in {
			x, y := p.Cell(i)
			x0, y0, n = x0+x, y0+y, n+1
		}
	}
	if n == 0 {
		return column{}, false
	}
	x0, y0 = x0/n, y0/n
	var xs, ys []float64
	for i, in := range body {
		x, y := p.Cell(i)
		// The column lies behind the middle, and a large vertebral body reaches
		// a little before it.
		if in && float64(values[i]) >= bone && math.Abs(x-x0) < aside && y > y0-aside/2 {
			xs, ys = append(xs, x), append(ys, y)
		}
	}
	if len(xs) < enough {
		return column{}, false
	}
	slices.Sort(ys)
	front := ys[len(ys)/20]
	return column{x: median(xs), front: front, back: front + usualDepth, half: usualWidth / 2, known: true}, true
}

// median sorts its argument.
func median(v []float64) float64 {
	slices.Sort(v)
	return v[len(v)/2]
}
