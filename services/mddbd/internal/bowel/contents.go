package bowel

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
)

const (
	// bubbleHu is below fat with its noise: a cell with some gas in it.
	bubbleHu = -190
	// bubbleMm is about the largest radius of a bubble in stool.
	bubbleMm = 5
	// stoolMm is half the distance of bubbles that lie in the same stool.
	stoolMm = 4
	// leastStoolMl is the least volume of such stool. At least
	// leastBetween of it is no gas, and it has leastBubbles separate bubbles. In a
	// loop of gas neither holds.
	leastStoolMl = 1.0
	leastBetween = 0.1
	leastBubbles = 3
	// solidMm is the radius of a ball that fits into solidPart of stool with what
	// lies between its bubbles. Outpouchings in a row beside the lumen are bubbles
	// close to each other, too, but no ball fits between them.
	solidMm   = 4
	solidPart = 0.35
	// fatSpreadHu is how far a cell of fat lies from the usual value.
	fatSpreadHu = 35
	// lumpCm2 is the largest cross-section of a lump inside stool, and lumpFat the
	// largest part of it with the value of fat.
	lumpCm2 = 6
	lumpFat = 0.25
)

// fatLike reports whether a cell and those beside it have the value of fat.
func (c *scene) fatLike(i int) bool {
	like := func(j int) bool { return math.Abs(float64(c.hu[j])-c.tones.fat) <= fatSpreadHu }
	all := like(i)
	c.grid.Neighbours(i, func(j int) { all = all && like(j) })
	return all
}

// markGas finds the gas inside the layer, and stool by the bubbles in it.
func (c *scene) markGas() {
	free := c.set(func(hu int16) bool { return hu < bubbleHu })
	content := c.bubbly(free)
	c.fillLumps(content)
	c.keepSolid(content)
	for i, in := range content {
		if in && c.what[i] == other {
			c.what[i] = stool
		}
	}
	for i, in := range free {
		if in && c.hu[i] < gasHu {
			c.what[i] = gas
		}
	}
}

// bubbly are the cells of the regions that hold enough separate bubbles. free are
// the cells with some gas.
func (c *scene) bubbly(free []bool) []bool {
	bubbles := trunk.Open(&c.grid, free, bubbleMm)
	for i, wide := range bubbles {
		bubbles[i] = free[i] && !wide
	}
	near := c.grid.Near(bubbles, stoolMm)
	closed := c.grid.Close(free, stoolMm)
	for i := range closed {
		closed[i] = closed[i] && near[i] && c.what[i] == other && !c.fatLike(i)
	}
	content, cores := make([]bool, len(closed)), make([]bool, len(closed))
	for _, part := range c.grid.Components(closed, int(leastStoolMl*1000/c.grid.CellVolume())) {
		if !c.holdsBubbles(part, free, cores) {
			continue
		}
		for _, i := range part {
			content[i] = true
		}
	}
	return content
}

// holdsBubbles reports whether a part has enough separate bubbles, and enough
// between them. cores is a set to work on, empty before and after.
func (c *scene) holdsBubbles(part []int32, free, cores []bool) bool {
	between := 0
	for _, i := range part {
		if !free[i] {
			between++
		}
		cores[i] = c.hu[i] < gasHu
	}
	bubbles := 0
	for _, i := range part { // this empties cores again
		if cores[i] && len(c.grid.Component(cores, int(i))) > 1 {
			bubbles++
		}
	}
	return bubbles >= leastBubbles && float64(between) >= leastBetween*float64(len(part))
}

// keepSolid takes the parts out of a set into which hardly any ball fits.
func (c *scene) keepSolid(content []bool) {
	solid := trunk.Open(&c.grid, content, solidMm)
	for _, part := range c.grid.Components(slices.Clone(content), 1) {
		n := 0
		for _, i := range part {
			if solid[i] {
				n++
			}
		}
		if float64(n) >= solidPart*float64(len(part)) {
			continue
		}
		for _, i := range part {
			content[i] = false
		}
	}
}

// fillLumps adds the lumps without bubbles that stool encloses in some plane.
func (c *scene) fillLumps(set []bool) {
	g := &c.grid
	n, stride := [3]int{g.NX, g.NY, g.NZ}, [3]int{1, g.NX, g.NX * g.NY}
	for axis := range n {
		u, v := (axis+1)%3, (axis+2)%3
		plane := cells.Grid{NX: n[u], NY: n[v], NZ: 1, Size: [3]float64{g.Size[u], g.Size[v], 1}}
		open := make([]bool, plane.Count())
		for k := range n[axis] {
			c.fillPlane(set, &plane, open, func(i int32) int { return k*stride[axis] + int(i)%n[u]*stride[u] + int(i)/n[u]*stride[v] })
		}
	}
}

// fillPlane adds the lumps of one plane. cell is the cell of the scene at a place of
// the plane, and open a set to work on.
func (c *scene) fillPlane(set []bool, plane *cells.Grid, open []bool, cell func(i int32) int) {
	most := int(lumpCm2 * 100 / (plane.Size[0] * plane.Size[1]))
	filled := false
	for i := range open {
		open[i] = !set[cell(int32(i))] // #nosec G115 -- a cell of a plane
		filled = filled || !open[i]
	}
	if !filled {
		return
	}
	for _, part := range plane.Components(open, 1) {
		if len(part) > most {
			continue
		}
		fat := 0
		for _, i := range part {
			if c.fatLike(cell(i)) {
				fat++
			}
		}
		for _, i := range part {
			set[cell(i)] = float64(fat) <= lumpFat*float64(len(part))
		}
	}
}
