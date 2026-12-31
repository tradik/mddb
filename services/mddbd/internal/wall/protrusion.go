package wall

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// sideMm is how far from the opening a protrusion is followed.
	sideMm = 90
	// leakMm is half the width of a gap in the border of a protrusion through
	// which it is not followed.
	leakMm = 2
	// strandBesideMm is half the thickness of soft tissue beyond the layer that
	// is no vessel or strand.
	strandBesideMm = 3
	// flatShare: something this flat for its width is a layer of the
	// subcutaneous fat.
	flatShare = 0.12
)

// protrusion is what lies beyond an opening.
type protrusion struct {
	*window
	region []bool
	// bounded: the fat of the protrusion has a border that parts it from the
	// subcutaneous fat.
	bounded bool
	// leaked: there is fat beyond the opening, and no border was found.
	leaked bool
}

// beyond collects what lies beyond the wall over some places: fat with a border
// of its own, which is followed from the open places, and soft tissue or gas,
// which is followed from all of them.
func (s *sheet) beyond(all, open []int32, t tones, membraneHu float64) *protrusion {
	p := &protrusion{window: s.window(all, sideMm)}
	n := p.grid.Count()
	fat, solid := make([]bool, n), make([]bool, n)
	mid := t.at(0.5)
	for i := range n {
		x, depth, z := p.locate(i)
		at := s.at(x, z)
		if depth <= s.edge[at] || depth > s.top[at]-skinDeep || s.skipped[at] == skipNoBody {
			continue
		}
		v := p.value(i)
		fat[i] = v < membraneHu
		solid[i] = v >= mid || v < gasHu
	}
	p.region = make([]bool, n)
	p.follow(fat, open)
	p.gather(solid, all)
	p.smooth()
	return p
}

// follow floods the fat from the open places. A flood that reaches the sides of
// the window, or stays as flat as a layer, found no border.
func (p *protrusion) follow(fat []bool, open []int32) {
	if len(open) == 0 {
		return
	}
	inner := make([]bool, len(fat))
	for i, d := range p.grid.Distances(fat, true) {
		inner[i] = fat[i] && d > leakMm*leakMm
	}
	var found []int32
	for _, at := range open {
		x, z := int(at)%across, int(at)/across
		edge := int(p.edge[at])
		for depth := edge; depth <= edge+2*leakMm+2; depth++ {
			if i := p.index(x, depth, z); i >= 0 && inner[i] {
				found = append(found, p.grid.Component(inner, i)...)
			}
		}
	}
	if len(found) == 0 {
		return
	}
	low, high, deep := across, 0, 0.0
	for _, i := range found {
		if p.atSide(int(i)) {
			p.leaked = true
			return
		}
		x, depth, z := p.locate(int(i))
		low, high, deep = min(low, x), max(high, x), max(deep, depth-p.edge[p.at(x, z)])
	}
	if deep < flatShare*float64(high-low)*p.grid.Size[0] {
		p.leaked = true
		return
	}
	p.bounded = true
	// Grow back to the border. What lies close on its other side is not connected.
	near := p.grid.Near(p.grid.SetOf(found), leakMm+0.5)
	for i := range near {
		near[i] = near[i] && fat[i]
	}
	for _, start := range found {
		if near[start] {
			for _, i := range p.grid.Component(near, int(start)) {
				p.region[i] = true
			}
		}
	}
}

// gather adds the soft tissue and gas that lies against the layer over the
// places, without strands and vessels.
func (p *protrusion) gather(solid []bool, places []int32) {
	opened := trunk.Open(&p.grid, solid, strandBesideMm)
	for _, at := range places {
		x, z := int(at)%across, int(at)/across
		edge := int(p.edge[at])
		for depth := edge + 1; depth <= edge+2*strandBesideMm; depth++ {
			if i := p.index(x, depth, z); i >= 0 && opened[i] {
				for _, c := range p.grid.Component(opened, i) {
					p.region[c] = true
				}
			}
		}
	}
	// What lies in the fat of a protrusion belongs to it, too.
	if p.bounded {
		near := p.grid.Near(p.region, leakMm)
		for i := range opened {
			if opened[i] && near[i] {
				for _, c := range p.grid.Component(opened, i) {
					p.region[c] = true
				}
			}
		}
	}
}

// smooth fills what the region encloses and small gaps, inside the space beyond
// the layer.
func (p *protrusion) smooth() {
	closed := p.grid.Close(p.region, leakMm)
	for i, in := range closed {
		if !in || p.region[i] {
			continue
		}
		x, depth, z := p.locate(i)
		at := p.at(x, z)
		p.region[i] = depth > p.edge[at] && depth <= p.top[at]-skinDeep
	}
}

// columns are the places of the sheet over which the protrusion lies.
func (p *protrusion) columns() []int32 {
	seen := map[int32]bool{}
	var out []int32
	for i, in := range p.region {
		if !in {
			continue
		}
		x, _, z := p.locate(i)
		if at := int32(p.at(x, z)); !seen[at] { // #nosec G115 -- a sheet has fewer places
			seen[at] = true
			out = append(out, at)
		}
	}
	return out
}

// covers reports whether the protrusion lies over a place of the sheet or
// within a few mm of it.
func (p *protrusion) covers(x, z int) bool {
	const rimMm = 5
	for _, i := range p.columns() {
		if math.Hypot(float64(int(i)%across-x)*p.sheet.grid.Size[0], float64(int(i)/across-z)*p.sheet.grid.Size[2]) <= rimMm {
			return true
		}
	}
	return false
}
