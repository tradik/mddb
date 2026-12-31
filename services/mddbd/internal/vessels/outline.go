package vessels

import (
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// complete fills in the directions without an edge and measures the outline.
func (c *section) complete(narrow, outer *[rays]float64) {
	seen := 0
	var found []float64
	for i := range c.radii {
		if c.seen[i] {
			seen++
			found = append(found, c.radii[i])
		}
	}
	c.clear = float64(seen) / rays
	usual := quantile(found, 0.5)
	if len(found) == 0 {
		usual = c.grid
	}
	for i := range c.radii {
		if c.seen[i] {
			continue
		}
		c.radii[i] = min(c.radii[i], usual)
		if opposite := (i + rays/2) % rays; c.seen[opposite] {
			c.radii[i] = max(usual/2, min(1.5*usual, c.radii[opposite]))
		}
		narrow[i], outer[i] = c.radii[i], c.radii[i]
	}
	own := 2 * areaRadius(&c.radii)
	small, large := 2*areaRadius(narrow), 2*areaRadius(outer)
	// A lumen thinner than a voxel is less dense than its blood. Measured against
	// its own density it is too wide, against that of the blood too narrow.
	c.atPeak, c.atWall = (own-small)/2, large-own
	c.equivalent = (own + small) / 2
	shrink := c.equivalent / max(own, 0.1)
	c.outline(shrink)
}

// areaRadius is the radius of the circle with the area of an outline.
func areaRadius(radii *[rays]float64) float64 {
	area := 0.0
	for i, r := range radii {
		area += r * radii[(i+1)%rays] / rays
	}
	return math.Sqrt(area)
}

// outline finds the middle and the largest and smallest diameter.
func (c *section) outline(shrink float64) {
	var x, y, weight float64
	for i, r := range c.radii {
		part := r * r
		x, y, weight = x+part*r*rayDirections[i][0]*2/3, y+part*r*rayDirections[i][1]*2/3, weight+part
	}
	if weight > 0 {
		x, y = x/weight, y/weight
	}
	c.middle = trunk.Along(trunk.Along(c.at, c.u, x), c.v, y)
	c.longest, c.shortest = 0, math.Inf(1)
	for k := range feretAngles {
		d := rayDirections[k]
		low, high := math.Inf(1), math.Inf(-1)
		for i, r := range c.radii {
			at := r * (rayDirections[i][0]*d[0] + rayDirections[i][1]*d[1])
			low, high = min(low, at), max(high, at)
		}
		c.longest, c.shortest = max(c.longest, shrink*(high-low)), min(c.shortest, shrink*(high-low))
	}
}

// diameter is a diameter of the section with its error.
func (w *work) diameter(c *section, mm float64) Value {
	across := (w.geometry.Extent(c.u) + w.geometry.Extent(c.v)) / 2
	return measured.New(mm, 1,
		measured.Even("size of a voxel", across/2),
		measured.Even("density of a lumen that is hardly wider than a voxel", c.atPeak),
		measured.Source{Basis: "density of the wall and of what lies around it", Minus: c.atWall / 2, Plus: c.atWall},
		measured.Even("part of the edge that does not show", 0.25*(1-c.clear)*mm),
		measured.Even("slant of the cross-section", 0.02*mm),
	).NotBelow(0)
}
