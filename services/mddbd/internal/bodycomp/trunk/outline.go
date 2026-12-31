package trunk

import (
	"slices"

	"mddb/internal/cells"
)

const (
	// skinHu is halfway between air and tissue, where the edge of the skin is.
	skinHu = -500
	// sheetMm is half the thickness up to which a sheet is cut off.
	sheetMm = 3
	// neckMm is half the width of a contact at which two parts are separated.
	neckMm = 20
	// similar is the part of the largest area from which another part is a leg
	// and not an arm.
	similar = 0.35
	// armCm2 is the least area of an arm.
	armCm2 = 10
	// cutMm is the length of the outline at the border of the scanned field from
	// which the outline counts as cut off.
	cutMm = 10
)

// outline finds the trunk in a plane.
func (p *Planes) outline(z int) {
	g := p.Layer()
	set := make([]bool, g.Count())
	for i, v := range p.LayerOf(z) {
		set[i] = v > skinHu
	}
	set = Open(&g, set, sheetMm)
	g.FillHoles(set)
	middle := make([]bool, len(set))
	for i, d := range g.Distances(set, true) {
		middle[i] = d > neckMm*neckMm
	}
	parts := g.Components(middle, 1)
	if len(parts) == 0 {
		return
	}
	areas, owner, group := divide(&g, set, parts)
	largest := slices.Index(areas, slices.Max(areas))
	keep, legs := make([]bool, len(parts)), 0
	for i, n := range areas {
		cm2 := float64(n) * g.Size[0] * g.Size[1] / 100
		small := float64(n) < similar*float64(areas[largest])
		if !small {
			legs++
		}
		// A bump of the trunk itself has a middle of its own, too.
		keep[i] = !small || cm2 < armCm2 && group[i] == group[largest]
		if !keep[i] && cm2 >= armCm2 {
			p.ArmsCm2[z] += cm2
		}
	}
	p.Legs[z] = legs > 1
	body := p.Grid.Layer(p.Body, z)
	for i, part := range owner {
		body[i] = part >= 0 && keep[part]
	}
}

// divide gives every cell of set to the nearest of the parts it is connected
// with, -1 for none. areas counts them, and parts with the same group are
// connected.
func divide(g *cells.Grid, set []bool, parts [][]int32) (areas, owner, group []int) {
	areas, group, owner = make([]int, len(parts)), make([]int, len(parts)), make([]int, len(set))
	nearest := make([]float32, len(set))
	for i := range owner {
		owner[i] = -1
	}
	for part, middle := range parts {
		connected := g.Component(append([]bool(nil), set...), int(middle[0]))
		group[part] = int(connected[0])
		if first := owner[middle[0]]; first >= 0 {
			group[part] = group[first]
		}
		distance := g.Distances(g.SetOf(middle), false)
		for _, i := range connected {
			if owner[i] < 0 || distance[i] < nearest[i] {
				owner[i], nearest[i] = part, distance[i]
			}
		}
	}
	for _, part := range owner {
		if part >= 0 {
			areas[part]++
		}
	}
	return areas, owner, group
}

// Open cuts off what a ball with the radius mm does not fit into.
func Open(g *cells.Grid, set []bool, mm float64) []bool {
	inner := make([]bool, len(set))
	for i, d := range g.Distances(set, true) {
		inner[i] = float64(d) > mm*mm
	}
	opened := g.Near(inner, mm)
	for i := range opened {
		opened[i] = opened[i] && set[i]
	}
	return opened
}

// CutMm is how much of the outline of a plane lies at the border of the scanned
// field, 0 when that is less than cutMm.
func (p *Planes) CutMm(z int) float64 {
	if mm := float64(len(p.CutCells(z))) * p.Grid.Size[0]; mm >= cutMm {
		return mm
	}
	return 0
}

// CutCells are the cells of a plane, counted in the plane, where the outline
// lies at the border of the scanned field.
func (p *Planes) CutCells(z int) []int {
	var out []int
	size := p.Grid.NX * p.Grid.NY
	for i := range size {
		if p.cutAt(z*size + i) {
			out = append(out, i)
		}
	}
	return out
}

// cutAt reports whether a cell of the outline lies at the border of the scanned
// field. Gas inside the body can have the value of the filling, so cells away
// from the outline do not count.
func (p *Planes) cutAt(i int) bool {
	if !p.cut[i] || !p.Body[i] {
		return false
	}
	x, y, _ := p.Grid.Place(i)
	return x == 0 || y == 0 || x == p.Grid.NX-1 || y == p.Grid.NY-1 ||
		!p.Body[i-1] || !p.Body[i+1] || !p.Body[i-p.Grid.NX] || !p.Body[i+p.Grid.NX]
}

// CutNear reports whether the outline is cut off within mm of a place.
func (p *Planes) CutNear(at Vec, mm float64) bool {
	for i := range p.cut {
		x, y, z := p.Grid.Place(i)
		cell := Vec{float64(x) * p.Grid.Size[0], float64(y) * p.Grid.Size[1], float64(z) * p.Grid.Size[2]}
		if p.cutAt(i) && Length(Minus(Along(p.First, cell, 1), at)) <= mm {
			return true
		}
	}
	return false
}
