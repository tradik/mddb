package bodycomp

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
)

const (
	// skinMm is how deep the skin and its blurred edge reach.
	skinMm = 4
	// strandMm is half the thickness up to which strands and vessels in the
	// subcutaneous fat are cut off.
	strandMm = 2.5
	// gapMm is half the width of a gap in the muscles that is closed, such as
	// the one between the two straight muscles of the belly.
	gapMm = 15
	// hollowMm is the depth from which a hollow of the ring is its inside.
	hollowMm = 25
	// muscleCm2 is the least area of a part of the wall or what it encloses.
	muscleCm2 = 3

	sectors = 72
	// nearSectors is how far to each side a sector asks for a thickness.
	nearSectors = 6
	// thinWall and thickWall enclose the thickness of the wall in mm, usualWall is
	// taken when it shows nowhere.
	thinWall, thickWall, usualWall = 6, 40, 12
)

// inside finds what the muscles of the trunk enclose, the muscles included.
func inside(g *cells.Grid, body []bool, values []int16, fat Band) []bool {
	set := make([]bool, len(body))
	for i, d := range g.Distances(body, true) {
		set[i] = body[i] && d > skinMm*skinMm && !fat.Holds(float64(values[i]))
	}
	set = trunk.Open(g, set, strandMm)
	least := int(muscleCm2 * 100 / (g.Size[0] * g.Size[1]))
	kept := make([]bool, len(set))
	for _, part := range g.Components(set, least) {
		for _, i := range part {
			kept[i] = true
		}
	}
	closed := g.Close(kept, gapMm)
	fillOpen(g, closed)
	for i := range closed {
		closed[i] = closed[i] && body[i]
	}
	return closed
}

// fillOpen closes a ring with a wide gap, as a thin wall in the middle of the
// belly leaves one. The hull bridges the gap in a straight line. What lies in the
// hull and reaches deep is the belly; a shallow part is a hollow of the outer
// side, such as the groove over the spine, and stays outside.
func fillOpen(g *cells.Grid, set []bool) {
	hull := fillHull(g, set)
	depth := g.Distances(hull, true)
	missing := make([]bool, len(set))
	for i, in := range hull {
		missing[i] = in && !set[i]
	}
	for _, part := range g.Components(missing, 1) {
		most := float32(0)
		for _, i := range part {
			most = max(most, depth[i])
		}
		if most < hollowMm*hollowMm {
			continue
		}
		for _, i := range part {
			set[i] = true
		}
	}
}

// wall is the thickness of the muscles around the belly by direction.
type wall struct {
	x, y      float64
	thickness [sectors]float64
}

func (w *wall) sector(x, y float64) int {
	return int((math.Atan2(y-w.y, x-w.x)/(2*math.Pi)+1)*sectors) % sectors
}

// newWall measures the wall. In every sector it ends where the next 3 mm are
// mostly fat. Where bowel or an organ lies against it, the thickness of the
// sectors beside it is taken.
func newWall(p *trunk.Planes, in []bool, depth []float32, values []int16, fat Band) *wall {
	w := &wall{}
	n := 0.0
	for i, ok := range in {
		if ok {
			x, y := p.Cell(i)
			w.x, w.y, n = w.x+x, w.y+y, n+1
		}
	}
	w.x, w.y = w.x/max(1, n), w.y/max(1, n)
	step := p.Grid.Size[0]
	bins := int(thickWall/step) + 2
	total, fatty := make([][sectors]int, bins), make([][sectors]int, bins)
	for i, ok := range in {
		if !ok {
			continue
		}
		if bin := int(math.Sqrt(float64(depth[i])) / step); bin < bins {
			s := w.sector(p.Cell(i))
			total[bin][s]++
			if fat.Holds(float64(values[i])) {
				fatty[bin][s]++
			}
		}
	}
	mostly := func(bin, s int) bool { return total[bin][s] > 0 && 2*fatty[bin][s] >= total[bin][s] }
	var own [sectors]float64
	var all []float64
	for s := range sectors {
		for bin := int(math.Ceil(thinWall / step)); bin < bins-1; bin++ {
			if mostly(bin, s) && mostly(bin+1, s) {
				own[s] = (float64(bin) - 0.5) * step
				all = append(all, own[s])
				break
			}
		}
	}
	usual := float64(usualWall)
	if len(all) > 0 {
		usual = median(all)
	}
	for s := range sectors {
		var near []float64
		for off := -nearSectors; off <= nearSectors; off++ {
			if t := own[(s+off+sectors)%sectors]; t > 0 {
				near = append(near, t)
			}
		}
		switch {
		case own[s] > 0:
			w.thickness[s] = own[s]
		case len(near) > 0:
			w.thickness[s] = median(near)
		default:
			w.thickness[s] = usual
		}
	}
	return w
}
