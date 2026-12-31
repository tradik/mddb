package bowel

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

// shape is the size of a small part of the scene.
type shape struct {
	// long, broad and thin are its extents in three directions at right angles, and
	// deep is twice the largest distance to its surface.
	long, broad, thin, deep float64
	// broadHere is the middle extent close to the deepest place. A bent tube is
	// broad as a whole and not there.
	broadHere float64
	centre    Vec
	low, high Vec
}

// directions are spread over half a sphere.
var directions = func() (all []Vec) {
	const count = 64
	turn := math.Pi * (3 - math.Sqrt(5))
	for i := range count {
		z := (float64(i) + 0.5) / count
		sin, cos := math.Sincos(turn * float64(i))
		r := math.Sqrt(1 - z*z)
		all = append(all, Vec{r * cos, r * sin, z})
	}
	return all
}()

func (c *scene) extent(cells []int32, d Vec) float64 {
	low, high := math.Inf(1), math.Inf(-1)
	for _, i := range cells {
		at := trunk.Dot(c.place(int(i)), d)
		low, high = min(low, at), max(high, at)
	}
	return high - low + math.Abs(d[0])*c.grid.Size[0] + math.Abs(d[1])*c.grid.Size[1] + math.Abs(d[2])*c.grid.Size[2]
}

func (c *scene) shapeOf(cells []int32) shape {
	s := c.sizeOf(cells)
	p := c.patchOf(cells, 1)
	most, deepest := float32(0), Vec{}
	for i, d := range p.grid.Distances(p.set, true) {
		if d > most {
			most, deepest = d, p.where(int32(i)) // #nosec G115 -- a cell of the patch
		}
	}
	// The next cell outside lies half a cell beyond the surface.
	s.deep = 2*math.Sqrt(float64(most)) - c.grid.Size[0]
	reach := max(1.5*s.deep, 3*c.grid.Size[0])
	var here []int32
	for _, i := range cells {
		if distance(c.place(int(i)), deepest) <= reach {
			here = append(here, i)
		}
	}
	s.broadHere = c.sizeOf(here).broad
	return s
}

// sizeOf measures the extents of some cells.
func (c *scene) sizeOf(cells []int32) shape {
	inf := math.Inf(1)
	s := shape{thin: inf, low: Vec{inf, inf, inf}, high: Vec{-inf, -inf, -inf}}
	for _, i := range cells {
		p := c.place(int(i))
		s.centre = trunk.Along(s.centre, p, 1/float64(len(cells)))
		for axis := range p {
			s.low[axis], s.high[axis] = min(s.low[axis], p[axis]-c.grid.Size[axis]/2), max(s.high[axis], p[axis]+c.grid.Size[axis]/2)
		}
	}
	var flat Vec
	for _, d := range directions {
		if mm := c.extent(cells, d); mm < s.thin {
			s.thin, flat = mm, d
		}
	}
	const turns = 12
	e1, e2 := across(flat)
	var along float64
	for k := range turns {
		sin, cos := math.Sincos(math.Pi * float64(k) / turns)
		if mm := c.extent(cells, trunk.Along(trunk.Along(Vec{}, e1, cos), e2, sin)); mm > s.long {
			s.long, along = mm, math.Pi*float64(k)/turns
		}
	}
	sin, cos := math.Sincos(along + math.Pi/2)
	s.broad = c.extent(cells, trunk.Along(trunk.Along(Vec{}, e1, cos), e2, sin))
	return s
}

// flat reports whether the part is a layer: much thinner than it is broad.
func (s *shape) flat() bool { return s.deep <= flatShare*s.broadHere }

const flatShare = 0.45
