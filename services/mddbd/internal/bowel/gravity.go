package bowel

import (
	"math"
	"mddb/internal/bodycomp/trunk"
)

// gravity is the direction in which fluid collects: from the position the scan
// was made in, and else from the pictures, whose lower side is the table.
func gravity(g *trunk.Geometry, position string) (down Vec, basis string) {
	if len(position) > 2 {
		switch position[2:] {
		case "S":
			return Vec{0, 1, 0}, GravityByPosition
		case "P":
			return Vec{0, -1, 0}, GravityByPosition
		case "DL":
			return Vec{1, 0, 0}, GravityByPosition
		case "DR":
			return Vec{-1, 0, 0}, GravityByPosition
		}
	}
	row := g.Steps[1]
	axis := 1
	if math.Abs(row[0]) > math.Abs(row[1]) {
		axis = 0
	}
	if math.Abs(row[2]) > math.Abs(row[axis]) {
		return Vec{0, 1, 0}, GravityAssumed
	}
	down[axis] = math.Copysign(1, row[axis])
	return down, GravityByPictures
}
