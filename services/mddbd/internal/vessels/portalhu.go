package vessels

import (
	"math"

	"mddb/internal/cells"
)

const (
	portalStep = 20.0 // HU between the densities tried
	// The portal vein and the veins it forms from have a radius between these, in
	// mm. The arteries beside them are thinner, organs and bowel wider.
	portalThin, portalWide = 3.8, 9.5
	// arteryPart is the part of the enhancement of the aorta that its branches
	// have at least, once they are measured in cells.
	arteryPart = 0.7
)

// portalHu is the density of the largest tube with contrast agent in front of the
// vena cava and the aorta: the highest value at which one shows that is thicker
// than the arteries there. ok is false when there is none.
func (w *work) portalHu() (hu float64, ok bool) {
	top := w.aortaAt(math.Inf(1))
	low := Vec{top[0] - 70, top[1] - 75, top[2] - 110}
	high := Vec{top[0], top[1] - 12, top[2]}
	part, values := w.lattice.part(low, high)
	if artery := w.aorta.LumenHu - w.soft; w.cava != nil && w.cava.hu-w.soft < veinsEmpty*artery {
		// Before the vena cava is filled, what is as dense as the aorta is one of its
		// branches or calcium in its wall.
		for i, near := range part.Near(setFrom(values, w.soft+arteryPart*artery), 2*part.Size[0]) {
			if near {
				values[i] = int16(w.soft)
			}
		}
	}
	for level := min(w.aorta.LumenHu, w.soft+600) * 1.1; level >= w.soft+enhancedHu; level -= portalStep {
		if holdsPortal(&part, setFrom(values, level)) {
			return level + portalStep/2, true
		}
	}
	return 0, false
}

// setFrom are the cells from a density on.
func setFrom(values []int16, level float64) []bool {
	set := make([]bool, len(values))
	for i, v := range values {
		set[i] = float64(v) >= level
	}
	return set
}

// holdsPortal reports whether a part of a set is as thick and as large as the
// portal vein.
func holdsPortal(part *cells.Grid, set []bool) bool {
	depth := part.Distances(set, true)
	for _, c := range part.Components(set, 1) {
		deepest := float32(0)
		for _, i := range c {
			deepest = max(deepest, depth[i])
		}
		if r := math.Sqrt(float64(deepest)); r >= portalThin && r <= portalWide && float64(len(c))*part.CellVolume() >= 1500 {
			return true
		}
	}
	return false
}

// part copies the cells between two corners, with a layer of air around them so
// that what is cut off has a surface.
func (l *lattice) part(low, high Vec) (cells.Grid, []int16) {
	var from, to [3]int
	for axis, n := range [3]int{l.NX, l.NY, l.NZ} {
		from[axis] = max(0, min(n-1, int((low[axis]-l.first[axis])/l.Size[axis])))
		to[axis] = max(from[axis], min(n-1, int((high[axis]-l.first[axis])/l.Size[axis])))
	}
	g := cells.Grid{NX: to[0] - from[0] + 3, NY: to[1] - from[1] + 3, NZ: to[2] - from[2] + 3, Size: l.Size}
	values := make([]int16, g.Count())
	for i := range values {
		x, y, z := g.Place(i)
		if values[i] = -1000; x > 0 && y > 0 && z > 0 && x < g.NX-1 && y < g.NY-1 && z < g.NZ-1 {
			values[i] = l.values[l.Index(from[0]+x-1, from[1]+y-1, from[2]+z-1)]
		}
	}
	return g, values
}
