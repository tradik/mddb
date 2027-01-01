package bowel

import "math"

const (
	// lungPure is the mean value of a region up to which it is gas. Lung holds
	// tissue, too.
	lungPure = -935
	// leastLungMl is less than a lung base, and wholeLungMl less than a lung. The
	// base of a lung reaches the upper end of the scan, topMm at most below it.
	leastLungMl = 60
	wholeLungMl = 500
	topMm       = 15
	// lungNearMm is how close to the lung small parts of it lie.
	lungNearMm = 6
	// leastBoneMl is the least size of a part of the skeleton.
	leastBoneMl = 2
	// chestCm2 is the lung in a plane from which on it shows the chest.
	chestCm2 = 100
	// chestShare is the part of a plane that is lung above the abdomen.
	chestShare = 0.5
)

// set are the cells of undetermined kind for which a value holds.
func (c *scene) set(holds func(hu int16) bool) []bool {
	set := make([]bool, len(c.hu))
	for i, what := range c.what {
		set[i] = what == other && holds(c.hu[i])
	}
	return set
}

func (c *scene) mark(part []int32, what uint8) {
	for _, i := range part {
		c.what[i] = what
	}
}

// markSkeleton finds the bones: dense parts that reach into the layer around the
// abdomen or into the column. Contrast agent in the bowel does neither.
func (c *scene) markSkeleton() {
	set := make([]bool, len(c.hu))
	for i, v := range c.hu {
		set[i] = v >= boneHu && c.what[i] != organ
	}
	for _, part := range c.grid.Components(set, int(leastBoneMl*1000/c.grid.CellVolume())) {
		skeleton := 0
		for _, i := range part {
			p := c.place(int(i))
			x, front := c.column.at(p[2])
			inner, _, _ := c.ring.depth(p)
			if inner < 0 || math.Abs(p[0]-x) < bodyMm && p[1] > front {
				skeleton++
			}
		}
		if float64(skeleton) >= 0.05*float64(len(part)) {
			c.mark(part, bone)
		}
	}
}

// markLungs finds the lungs, what belongs to them, and gas in the chest.
func (c *scene) markLungs() (low float64, seen bool) {
	parts := c.grid.Components(c.set(func(hu int16) bool { return hu < gasHu }), 1)
	found := c.markWholeLungs(parts)
	if found == nil {
		return math.Inf(1), false
	}
	near := c.grid.Near(found, lungNearMm)
	chest, low := c.chestPlanes(found)
	for _, part := range parts {
		if c.ofLung(part, near, chest) {
			c.mark(part, lung)
		}
	}
	size := c.grid.NX * c.grid.NY
	for i, what := range c.what { // vessels and bronchi
		if what == other && near[i] && chest[i/size] {
			c.what[i] = lung
		}
	}
	return low, true
}

// leastLungCells is leastLungMl in cells.
func (c *scene) leastLungCells() int { return int(leastLungMl * 1000 / c.grid.CellVolume()) }

// markWholeLungs marks the parts that are a lung or its base, and returns their
// cells, nil without any.
func (c *scene) markWholeLungs(parts [][]int32) (found []bool) {
	size := c.grid.NX * c.grid.NY
	for _, part := range parts {
		sum, high := 0.0, 0
		for _, i := range part {
			sum += float64(c.hu[i])
			high = max(high, int(i)/size)
		}
		whole := c.ml(len(part)) >= wholeLungMl || float64(c.grid.NZ-1-high)*c.grid.Size[2] <= topMm
		if len(part) < c.leastLungCells() || !whole || sum/float64(len(part)) < lungPure {
			continue
		}
		c.mark(part, lung)
		if found == nil {
			found = make([]bool, len(c.hu))
		}
		for _, i := range part {
			found[i] = true
		}
	}
	return found
}

// chestPlanes are the planes that lung fills for the most part. low is the lowest
// height with much lung.
func (c *scene) chestPlanes(found []bool) (chest []bool, low float64) {
	area := c.grid.Size[0] * c.grid.Size[1] / 100
	low = math.Inf(1)
	chest = make([]bool, c.grid.NZ)
	for z := range c.grid.NZ {
		n := 0
		for _, in := range c.grid.Layer(found, z) {
			if in {
				n++
			}
		}
		height := c.place(z * c.grid.NX * c.grid.NY)[2]
		if cm2 := float64(n) * area; cm2 >= chestCm2 {
			low = min(low, height)
			plane, ok := c.ring.plane(height)
			chest[z] = ok && cm2 >= chestShare*c.ring.areaCm2(plane)
		}
	}
	return chest, low
}

// ofLung reports whether a part is a small piece of lung or lies in the chest. Gas
// under the diaphragm lies beside the lung, too, and is purer.
func (c *scene) ofLung(part []int32, near, chest []bool) bool {
	size := c.grid.NX * c.grid.NY
	beside, above, pure := 0, 0, 0
	for _, i := range part {
		if c.hu[i] < lungPure {
			pure++
		}
		if near[i] {
			beside++
		}
		if chest[int(i)/size] {
			above++
		}
	}
	return len(part) < c.leastLungCells() && 2*beside > len(part) && 10*pure < len(part) || 2*above > len(part)
}

// metal is the share of the planes with metal inside the outer side of the layer.
// Buttons and belts lie outside it.
func (r *ring) metal() float64 {
	const metalHu, leastCells = 2500, 3
	n, all := 0, 0
	for z := range r.Grid.NZ {
		if !r.valid[z] {
			continue
		}
		cells := 0
		for i, v := range r.LayerOf(z) {
			if v < metalHu {
				continue
			}
			x, y := r.Cell(i)
			if _, outer, _ := r.depth(Vec{x, y, r.Height(z)}); outer > 0 {
				cells++
			}
		}
		all++
		if cells >= leastCells {
			n++
		}
	}
	return float64(n) / float64(max(1, all))
}
