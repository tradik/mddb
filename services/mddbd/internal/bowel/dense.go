package bowel

import "math"

const (
	// gasBesideMm is how close to gas contrast agent lies in the same lumen.
	gasBesideMm = 4
	// clearlyDense is how far above Options.DenseHu the usual value of a region
	// without gas must lie. Vessels and organs with contrast agent are less dense.
	clearlyDense = 100
	// leastDenseMl is more than calcifications have.
	leastDenseMl = 0.5
	// Vessels, ureters and kidneys lie closer to the column than vesselMm and
	// vesselFrontMm.
	vesselMm, vesselFrontMm = 45, 40
)

// markDense finds contrast agent in the bowel. It returns the volume of dense
// regions that may as well be vessels, kidneys or the bladder.
func (c *scene) markDense(from float64) (unclearMl float64) {
	set := c.set(func(hu int16) bool { return float64(hu) >= from })
	free := make([]bool, len(set))
	for i, what := range c.what {
		free[i] = what == gas
	}
	near := c.grid.Near(free, gasBesideMm)
	for _, part := range c.grid.Components(set, int(math.Ceil(leastDenseMl*1000/c.grid.CellVolume()))) {
		beside := 0
		all := make([]float64, 0, len(part))
		for _, i := range part {
			if near[i] {
				beside++
			}
			all = append(all, float64(c.hu[i]))
		}
		if beside >= 5 || !c.amongVessels(part) && median(all) >= from+clearlyDense {
			c.mark(part, dense)
		} else {
			unclearMl += c.ml(len(part))
		}
	}
	return unclearMl
}

// amongVessels reports whether at least half of a part lies where vessels, ureters
// and kidneys do, or where the bladder does.
func (c *scene) amongVessels(part []int32) bool {
	vessel, pelvis := 0, 0
	for _, i := range part {
		at, _ := c.spotOf(c.place(int(i)))
		if math.Abs(at.besideMm) < vesselMm && at.toColumnMm < vesselFrontMm || at.toColumnMm < 0 {
			vessel++
		}
		if at.pelvic && math.Abs(at.besideMm) < vesselMm {
			pelvis++
		}
	}
	return 2*vessel >= len(part) || 2*pelvis >= len(part)
}
