package aorta

import "math"

// chest is a drawn upper trunk with the arch: up in front, over to the back and
// down beside the column.
type chest struct {
	lumen float64
	line  []vec
}

const (
	chestTop    = 170.0
	chestHeart  = 60.0 // the ascending part ends here
	chestRadius = 13.0
)

func (c *chest) scan() Series {
	c.line = nil
	for z := chestHeart; z < 110; z += 2 {
		c.line = append(c.line, vec{-14, -50, z})
	}
	for turn := 0.0; turn <= 1; turn += 0.02 {
		sin, cos := math.Sincos(math.Pi * turn)
		c.line = append(c.line, vec{-14 + 34*turn, -25 - 25*cos, 110 + 25*sin})
	}
	for z := 108.0; z > -30; z -= 2 {
		c.line = append(c.line, vec{20, 0, z})
	}
	return drawn(c.value, 8, vec{-90, -90, 0}, vec{90, 76, chestTop}, supine, usualSpacing)
}

func (c *chest) value(at vec) float64 {
	trunk := math.Hypot(at[0]/88, at[1]/80)
	if trunk > 1 {
		return -1000
	}
	column := phantom{}
	if hu, ok := column.bone(at[0], at[1]-8, at[2]); ok {
		return hu
	}
	nearest := math.Inf(1)
	for _, p := range c.line {
		x, y, z := at[0]-p[0], at[1]-p[1], at[2]-p[2]
		nearest = min(nearest, x*x+y*y+z*z)
	}
	r := math.Sqrt(nearest)
	switch {
	case r < chestRadius-drawnWall:
		return c.lumen
	case r < chestRadius:
		return drawnSoft
	case trunk > 0.88:
		return drawnSoft
	case at[2] < chestHeart && math.Hypot(at[0]+5, at[1]+40) < 30:
		return drawnSoft + 20 // heart
	case math.Hypot(at[0], (at[1]+30)/1.6) < 32 || math.Hypot(at[0], at[1]-28) < 30:
		return -100
	}
	return -850
}
