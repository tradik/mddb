package vessels

import (
	"math"

	"mddb/internal/cells"
)

// What a cell belongs to that is not a vessel.
const (
	free uint8 = iota
	isBone
	isDense // bowel, the urinary tract, metal or an organ
	isOrgan // a mask of the caller
)

const (
	// denseAbove is how much denser than the blood bone, bowel and urine with
	// contrast agent are, and denseMm3 the least volume that is no calcium.
	denseAbove = 90
	denseMm3   = 500
	// marrowCm2 is the largest hole inside a ring of bone in a cross-section.
	marrowCm2 = 25
	// leakMm is how wide a gap in a thin ring may be, on each side of its middle.
	leakMm = 3.0
	// widestMm is the largest radius of a branch. What is wider is an organ, or
	// a vessel when its density is that of the blood.
	widestMm = 9.5
	// aroundWide is how far around a wide thing its edge reaches.
	aroundWide = 2.5
)

// obstacles marks what has the density of a vessel and is none. blood is the
// density of the vessels looked for, level the lowest one that is taken for
// blood, and trunkSet what they are followed from.
func (w *work) obstacles(blood, level float64, trunkSet []bool) []uint8 {
	l := w.lattice
	out := make([]uint8, l.Count())
	dense := make([]bool, l.Count())
	for i, v := range l.values {
		dense[i] = float64(v) > blood+denseAbove && !trunkSet[i]
	}
	large := make([]bool, l.Count())
	for _, part := range l.Components(dense, int(denseMm3/l.CellVolume())) {
		for _, i := range part {
			large[i] = true
		}
	}
	w.fillRings(large)
	w.markParts(out, l.Near(large, 1.05*l.Size[0]))

	solid := make([]bool, l.Count())
	for i, v := range l.values {
		solid[i] = large[i] || float64(v) >= level && !trunkSet[i]
	}
	w.markParts(out, w.wide(solid, blood))
	for _, organ := range [][]bool{w.leftKidney, w.rightKidney} {
		for i, in := range organ {
			if in {
				out[i] = isOrgan
			}
		}
	}
	return out
}

// markParts marks the connected parts of a set as bone when they lie beside or
// behind the aorta as a whole, and as something else when they lie in front.
func (w *work) markParts(out []uint8, set []bool) {
	for _, part := range w.lattice.Components(set, 1) {
		behind := 0.0
		for _, i := range part {
			p := w.lattice.middle(int(i))
			behind += p[1] - w.aortaAt(p[2])[1]
		}
		kind := isDense
		if behind > 0 {
			kind = isBone
		}
		for _, i := range part {
			out[i] = kind
		}
	}
}

// fillRings adds the marrow: holes in a cross-section that bone encloses. Larger
// holes are the inside of the pelvis.
func (w *work) fillRings(set []bool) {
	l := w.lattice
	most := int(marrowCm2 * 100 / (l.Size[0] * l.Size[1]))
	layer := cells.Grid{NX: l.NX, NY: l.NY, NZ: 1, Size: l.Size}
	// Bone thinner than a cell loses its density in places.
	closed := l.Close(set, leakMm)
	for z := range l.NZ {
		plane, ring := l.Layer(set, z), l.Layer(closed, z)
		open := make([]bool, len(plane))
		for i, in := range ring {
			open[i] = !in
		}
		for _, hole := range layer.Components(open, 1) {
			if len(hole) > most {
				continue
			}
			for _, i := range hole {
				plane[i] = true
			}
		}
	}
}

// wide are the cells of what is thicker than a branch.
func (w *work) wide(solid []bool, blood float64) []bool {
	l := w.lattice
	depth := l.Distances(solid, true)
	core := make([]bool, l.Count())
	for i, d2 := range depth {
		core[i] = d2 >= widestMm*widestMm
	}
	kept := make([]bool, l.Count())
	for _, part := range l.Components(core, 1) {
		if w.isBlood(part, blood) {
			continue
		}
		for _, i := range part {
			kept[i] = true
		}
	}
	return l.Near(kept, widestMm+aroundWide)
}

// isBlood reports whether the inside of a wide thing is as dense and as even as
// blood: then it is a wide vessel.
func (w *work) isBlood(part []int32, blood float64) bool {
	var sum, squares float64
	for _, i := range part {
		v := float64(w.lattice.values[i])
		sum, squares = sum+v, squares+v*v
	}
	n := float64(len(part))
	mean := sum / n
	sd := math.Sqrt(max(0, squares/n-mean*mean))
	enhanced := blood - w.soft
	return math.Abs(mean-blood) <= max(0.08*enhanced, w.noise/2) && sd <= max(0.1*enhanced, 1.3*w.noise)
}
