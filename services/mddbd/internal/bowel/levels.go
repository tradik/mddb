package bowel

import (
	"math"
	"slices"

	"mddb/internal/cells"
)

const (
	// fluidDeepMm is how deep fluid is at least below a level. The wall of a bowel
	// is thinner.
	fluidDeepMm = 5
	// flatMm is how far the surface of a level may lie from its usual height.
	flatMm = 0.5
	// Of the floor of the gas within bendMm of a level, flatPart lies in it. The
	// floor of an empty loop is bent, so that less than half of it lies at any one
	// height, whatever its calibre.
	bendMm   = 6
	flatPart = 0.6
	// stepMm is by how much the floor rises at most from cell to cell.
	stepMm = 3
	// leastLevelMm2 is the least area of a level, and leastLevelMm its least extent
	// in any direction.
	leastLevelMm2 = 60
	leastLevelMm  = 8
	// spillShare is how far beyond the level fluid is followed to each side, as a
	// part of the width of the level, and deepShare how deep.
	spillShare = 0.35
	deepShare  = 1.2
)

// surface is a gas-fluid level.
type surface struct {
	// columns are its cells, counted across gravity.
	columns []int32
	height  float64
	width   float64
	areaMm2 float64
	centre  Vec
	// above is a cell of the gas, and fluid are the cells of the scene below it.
	above int32
	fluid []int32
}

func (c *scene) plumb() *plumb {
	p := &plumb{scene: c, horizontal: c.down[0] != 0, upwards: c.down[0]+c.down[1] < 0}
	g := &c.grid
	if p.horizontal {
		p.count, p.size, p.step = g.NX, g.Size[0], 1
		p.over = cells.Grid{NX: g.NY, NY: g.NZ, NZ: 1, Size: [3]float64{g.Size[1], g.Size[2], 1}}
	} else {
		p.count, p.size, p.step = g.NY, g.Size[1], g.NX
		p.over = cells.Grid{NX: g.NX, NY: g.NZ, NZ: 1, Size: [3]float64{g.Size[0], g.Size[2], 1}}
	}
	if p.upwards {
		p.step = -p.step
	}
	return p
}

// markLevels finds the gas-fluid levels and the fluid below them.
func (c *scene) markLevels() []surface {
	p := c.plumb()
	all := p.grounds()
	var out []surface
	for column := range all {
		for k := range all[column] {
			if !all[column][k].done {
				out = append(out, p.levelsOf(p.floor(all, &all[column][k]))...)
			}
		}
	}
	for i := range out {
		p.fill(&out[i])
	}
	return out
}

// floor collects the lower border of the gas that hangs together with a place.
func (p *plumb) floor(all [][]ground, start *ground) []*ground {
	start.done = true
	floor := []*ground{start}
	for next := 0; next < len(floor); next++ {
		at := floor[next]
		p.over.Neighbours(int(at.column), func(j int) {
			for k := range all[j] {
				if g := &all[j][k]; !g.done && math.Abs(g.depth-at.depth) <= stepMm {
					g.done = true
					floor = append(floor, g)
				}
			}
		})
	}
	return floor
}

// levelsOf finds the flat parts of a floor, the largest first.
func (p *plumb) levelsOf(floor []*ground) (out []surface) {
	least := int(math.Ceil(leastLevelMm2 / (p.over.Size[0] * p.over.Size[1])))
	for {
		height, n := usualDepth(floor)
		if n < least {
			return out
		}
		columns := p.flatPartAt(floor, height)
		if s, ok := p.level(columns, height, floor); ok {
			out = append(out, s)
		}
		// Every haustrum can have a level of its own. What was looked at is left out.
		taken := p.over.SetOf(columns)
		rest := floor[:0:0]
		for _, g := range floor {
			if !taken[g.column] {
				rest = append(rest, g)
			}
		}
		floor = rest
	}
}

// flatPartAt is the largest part of a floor above fluid that lies at a depth.
func (p *plumb) flatPartAt(floor []*ground, height float64) []int32 {
	set := make([]bool, p.over.Count())
	for _, g := range floor {
		if g.wet && math.Abs(g.depth-height) <= flatMm {
			set[g.column] = true
		}
	}
	return p.over.Largest(set)
}

// usualDepth is the depth at which most of a floor above fluid lies, and how many
// of its places do.
func usualDepth(floor []*ground) (depth float64, n int) {
	var all []float64
	for _, g := range floor {
		if g.wet {
			all = append(all, g.depth)
		}
	}
	slices.Sort(all)
	first := 0
	for last := range all {
		for all[last]-all[first] > 2*flatMm {
			first++
		}
		if last-first+1 > n {
			depth, n = (all[first]+all[last])/2, last-first+1
		}
	}
	return depth, n
}

// level checks whether the floor around a flat part is flat, too, and measures
// the part.
func (p *plumb) level(columns []int32, height float64, floor []*ground) (surface, bool) {
	s := surface{columns: columns, height: height, areaMm2: float64(len(columns)) * p.over.Size[0] * p.over.Size[1]}
	if s.areaMm2 < leastLevelMm2 {
		return s, false
	}
	near := p.over.Near(p.over.SetOf(columns), 2*bendMm)
	around := 0
	for _, g := range floor {
		if near[g.column] && math.Abs(g.depth-height) <= bendMm {
			around++
		}
	}
	for _, i := range columns {
		x, z, _ := p.over.Place(int(i))
		s.centre[0] += float64(x) / float64(len(columns))
		s.centre[1] += float64(z) / float64(len(columns))
	}
	s.above = int32(p.cell(int(columns[0]), int(height/p.size))) // #nosec G115 -- a cell of the scene
	s.centre = p.place(p.cell(p.over.Index(int(s.centre[0]+0.5), int(s.centre[1]+0.5), 0), min(p.count-1, int(height/p.size+0.5))))
	var narrow float64
	s.width, narrow = p.extents(columns)
	return s, narrow >= leastLevelMm && float64(len(columns)) >= flatPart*float64(around)
}
