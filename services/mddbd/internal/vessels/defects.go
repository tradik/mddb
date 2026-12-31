package vessels

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// defectMm is the largest radius of a part without contrast agent that is
	// looked for inside a vessel.
	defectMm = 4.0
	// enclosed is the part of all directions in which contrast agent follows.
	enclosed = 0.8
	// defectFat is the density below which it is fat between two vessels.
	defectFat = -20
)

// sphere are directions spread evenly over all sides.
var sphere = func() []Vec {
	const n = 42
	out := make([]Vec, n)
	for i := range out {
		z := 1 - (2*float64(i)+1)/n
		sin, cos := math.Sincos(float64(i) * math.Pi * (3 - math.Sqrt(5)))
		r := math.Sqrt(1 - z*z)
		out[i] = Vec{r * cos, r * sin, z}
	}
	return out
}()

// fillDefects finds the parts without contrast agent that have blood all around
// them, keeps them as defects and adds them to the set, so that the line of the
// vessel runs through them.
func (t *tree) fillDefects(level float64) {
	l := t.work.lattice
	t.inDefect = make([]bool, l.Count())
	closed := l.Close(t.set, defectMm)
	open := make([]bool, len(closed))
	for i, in := range closed {
		open[i] = in && !t.set[i] && !t.trunkSet[i] && t.blocked[i] == free && float64(l.values[i]) < level && !t.inOrgan(i)
	}
	for i, in := range open {
		open[i] = in && t.surrounded(l.middle(i))
	}
	for _, part := range l.Components(open, max(2, int(t.work.opts.MinDefectMm3/4/l.CellVolume()))) {
		var sum float64
		for _, i := range part {
			sum += float64(l.values[i])
		}
		if sum/float64(len(part)) < defectFat {
			continue
		}
		t.defects = append(t.defects, part)
		for _, i := range part {
			t.set[i], t.inDefect[i] = true, true
		}
	}
}

// inOrgan reports whether a cell lies in a mask of an organ. Between the branches
// there lies the tissue of the organ.
func (t *tree) inOrgan(i int) bool {
	for _, o := range t.work.organSets() {
		if o.set[i] {
			return true
		}
	}
	return false
}

// surrounded reports whether blood lies in almost all directions around a place.
func (t *tree) surrounded(p Vec) bool {
	l, hits := t.work.lattice, 0
	for _, d := range sphere {
		for reach := l.Size[0]; reach <= 2*defectMm+l.Size[0]; reach += l.Size[0] {
			if l.in(t.set, trunk.Along(p, d, reach)) {
				hits++
				break
			}
		}
	}
	return float64(hits) >= enclosed*float64(len(sphere))
}
