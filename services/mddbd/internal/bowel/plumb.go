package bowel

import (
	"math"
	"mddb/internal/cells"
)

// plumb looks at the scene along gravity, which runs along x or y.
type plumb struct {
	*scene
	// steps leads to the next cell downwards, over is the grid across gravity.
	step, count int
	size        float64
	over        cells.Grid
	horizontal  bool // gravity runs along x
	upwards     bool // gravity runs towards falling cell numbers
}

// cell is the cell of the scene at a column and a depth in cells from the top.
func (p *plumb) cell(column, depth int) int {
	along, z, _ := p.over.Place(column)
	if p.upwards {
		depth = p.count - 1 - depth
	}
	if p.horizontal {
		return p.grid.Index(depth, along, z)
	}
	return p.grid.Index(along, depth, z)
}

// ground is a place where gas ends on the way down.
type ground struct {
	column int32
	depth  float64
	// wet: what lies below is deep enough for fluid.
	wet bool
	// done: it belongs to a floor that was looked at.
	done bool
}

// grounds lists for every column where gas ends.
func (p *plumb) grounds() [][]ground {
	deep := int(math.Ceil(fluidDeepMm / p.size))
	out := make([][]ground, p.over.Count())
	for column := range out {
		for d := 1; d < p.count; d++ {
			i := p.cell(column, d)
			if p.what[i] == gas || p.what[i-p.step] != gas {
				continue
			}
			wet := d+deep < p.count
			// The cell at the surface itself holds gas and fluid.
			for n := 1; wet && n <= deep; n++ {
				hu, what := p.hu[i+n*p.step], p.what[i+n*p.step]
				wet = what == dense || what == other && hu >= fluidLow && hu <= fluidHigh
			}
			upper, lower := float64(p.hu[i-p.step]), float64(p.hu[i])
			depth := (float64(d) - 1 + (gasHu-upper)/(min(lower, fluidHigh)-upper)) * p.size
			out[column] = append(out[column], ground{column: int32(column), depth: depth, wet: wet}) // #nosec G115 -- a cell of a plane
		}
	}
	return out
}
