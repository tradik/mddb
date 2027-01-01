package wall

import "math"

// shape is the size of a protrusion.
type shape struct {
	ml, height, width, length float64
	// surfaceMl is the volume of a layer half a voxel thick around it.
	surfaceMl float64
	contents  Contents
	gasMl     float64
	low, high Vec
	centre    Vec
}

// extreme is the first or the last place of a protrusion in a row.
type extreme struct {
	x     int
	place Vec
}

// stairs turns the area of the sides of cells into that of the smooth surface
// they stand for: a ball has 1.5 times its surface in sides.
const stairs = 2.0 / 3

// measure adds up the cells of a protrusion. voxel is the size of a voxel in mm.
func (p *protrusion) measure(t tones, voxel float64) shape {
	inf := math.Inf(1)
	s := shape{low: Vec{inf, inf, inf}, high: Vec{-inf, -inf, -inf}}
	rows := map[int][2]extreme{}
	for i, in := range p.region {
		if !in {
			continue
		}
		x, depth, z := p.locate(i)
		at := p.at(x, z)
		ml := p.volume(x, depth, z)
		s.ml += ml
		s.height = max(s.height, depth-p.edge[at]+0.5)
		s.surfaceMl += p.surface(i) * stairs * voxel / 2 / 1000
		*contentOf(&s.contents, p.value(i), t) += ml
		place := p.place(x, depth, z)
		widen(rows, z, extreme{x, place})
		for axis, v := range place {
			s.low[axis], s.high[axis] = min(s.low[axis], v), max(s.high[axis], v)
			s.centre[axis] += v * ml
		}
	}
	if s.ml == 0 {
		return s
	}
	for z, row := range rows {
		a, b := row[0].place, row[1].place
		s.width = max(s.width, math.Hypot(a[0]-b[0], a[1]-b[1])+p.widthOf(row[0].x, z))
	}
	s.length = float64(len(rows)) * p.grid.Size[2]
	s.gasMl = s.contents.Gas
	for axis := range s.centre {
		s.centre[axis] /= s.ml
	}
	for _, share := range []*float64{&s.contents.Fat, &s.contents.SoftTissue, &s.contents.Fluid, &s.contents.Gas} {
		*share = math.Round(100**share/s.ml) / 100
	}
	return s
}

// contentOf is the part of the contents to which a value in HU belongs.
func contentOf(c *Contents, hu float64, t tones) *float64 {
	switch {
	case hu < gasHu:
		return &c.Gas
	case hu < t.at(layerPart):
		return &c.Fat
	case hu >= fluidLow && hu <= fluidHigh:
		return &c.Fluid
	}
	return &c.SoftTissue
}

// widen moves the two ends of row z out to a place.
func widen(rows map[int][2]extreme, z int, to extreme) {
	row, ok := rows[z]
	if !ok || to.x < row[0].x {
		row[0] = to
	}
	if !ok || to.x > row[1].x {
		row[1] = to
	}
	rows[z] = row
}

// surface is the area in mm² of the sides of a cell that border on what does not
// belong to the region.
func (p *protrusion) surface(i int) float64 {
	area := 0.0
	g := &p.grid
	p.grid.Neighbours(i, func(next int) {
		if p.region[next] {
			return
		}
		switch d := next - i; d {
		case 1, -1:
			area += g.Size[1] * g.Size[2]
		case g.NX, -g.NX:
			area += g.Size[0] * g.Size[2]
		default:
			area += g.Size[0] * g.Size[1]
		}
	})
	return area
}
