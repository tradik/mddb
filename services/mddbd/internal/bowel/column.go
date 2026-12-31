package bowel

import (
	"math"

	"mddb/internal/spine"
)

// column is where the vertebral bodies lie in every plane of the survey.
type column struct {
	ring *ring
	// x is the middle and front the y of the front side.
	x, front []float64
}

const (
	// columnWide and columnDeep are how far from the middle of the trunk the column
	// is looked for, and bodyMm about the half depth of a vertebral body.
	columnWide = 35
	bodyMm     = 17
	// leastBoneCells of a plane show the column.
	leastBoneCells = 60
	columnSmooth   = 5 // planes
)

// newColumn takes the column from the result of package spine, and elsewhere from
// the bone near the middle of the back.
func newColumn(r *ring, s *spine.Spine) *column {
	n := r.Grid.NZ
	c := &column{ring: r, x: make([]float64, n), front: make([]float64, n)}
	known := make([]bool, n)
	for z := range n {
		if r.valid[z] {
			c.x[z], c.front[z], known[z] = r.bones(z)
		}
	}
	if s != nil {
		for i := 1; i < len(s.Centreline); i++ {
			a, b := s.Centreline[i-1].Mm, s.Centreline[i].Mm
			for z := range n {
				if h := r.Height(z); h <= max(a[2], b[2]) && h >= min(a[2], b[2]) && a[2] != b[2] {
					t := (h - a[2]) / (b[2] - a[2])
					c.x[z], c.front[z], known[z] = a[0]+t*(b[0]-a[0]), a[1]+t*(b[1]-a[1])-bodyMm, true
				}
			}
		}
	}
	c.fill(known)
	return c
}

// bones finds the column in a plane.
func (r *ring) bones(z int) (x, front float64, ok bool) {
	var xs, ys []float64
	for i, v := range r.LayerOf(z) {
		px, py := r.Cell(i)
		if v >= boneHu && math.Abs(px-r.centre[z][0]) <= columnWide && py > r.centre[z][1]-10 {
			xs, ys = append(xs, px), append(ys, py)
		}
	}
	if len(xs) < leastBoneCells {
		return 0, 0, false
	}
	return median(xs), quantile(ys, 0.08), true
}

// fill smooths the course and gives planes without bone that of the next one.
func (c *column) fill(known []bool) {
	raw := [2][]float64{append([]float64(nil), c.x...), append([]float64(nil), c.front...)}
	for z := range known {
		if !c.ring.valid[z] {
			continue
		}
		var near [2][]float64
		for reach := columnSmooth; len(near[0]) == 0 && reach <= 2*len(known); reach *= 2 {
			for at := max(0, z-reach); at < min(len(known), z+reach+1); at++ {
				if known[at] {
					near[0], near[1] = append(near[0], raw[0][at]), append(near[1], raw[1][at])
				}
			}
		}
		if len(near[0]) == 0 { // no bone at all, as in a drawing without a spine
			c.x[z], c.front[z] = c.ring.centre[z][0], c.ring.centre[z][1]+20
			continue
		}
		c.x[z], c.front[z] = median(near[0]), median(near[1])
	}
}

// at is the column at a height, that of the nearest plane.
func (c *column) at(height float64) (x, front float64) {
	z, ok := c.ring.plane(height)
	if !ok {
		z = max(0, min(len(c.x)-1, z))
	}
	return c.x[z], c.front[z]
}
