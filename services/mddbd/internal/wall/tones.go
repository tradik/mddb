package wall

import (
	"mddb/internal/bodycomp/trunk"
)

// tones are the values of fat and muscle in this scan. Tube voltage and contrast
// agent move them, so they are taken from the scan itself.
type tones struct {
	fat, muscle float64
}

const (
	fatLow, fatHigh       = -150, -60
	muscleLow, muscleHigh = 15, 120
	toneBin               = 5
	// leastToneCells is the number of cells a tone needs to count as seen.
	leastToneCells = 200
)

// newTones takes the most frequent value of each tissue.
func newTones(p *trunk.Planes) (tones, bool) {
	fat, okFat := peak(p, fatLow, fatHigh)
	muscle, okMuscle := peak(p, muscleLow, muscleHigh)
	return tones{fat: fat, muscle: muscle}, okFat && okMuscle
}

func peak(p *trunk.Planes, low, high int) (float64, bool) {
	counts := make([]int, (high-low)/toneBin+1)
	total, best := 0, 0
	for i, v := range p.Values {
		if !p.Body[i] || int(v) < low || int(v) > high {
			continue
		}
		bin := (int(v) - low) / toneBin
		counts[bin]++
		total++
		if counts[bin] > counts[best] {
			best = bin
		}
	}
	return float64(low + best*toneBin + toneBin/2), total >= leastToneCells
}

// at is the value a part of the way from fat to muscle.
func (t tones) at(part float64) float64 { return t.fat + part*(t.muscle-t.fat) }

const (
	// layerPart is what parts of the layer thinner than a few voxels reach.
	layerPart = 0.4
	// openPart is what nothing in an opening reaches. The linea alba can be
	// thinner than the blur of the scan and still lies above it.
	openPart = 0.28
	// openSpread is how far openPart is moved to see how much a size depends on
	// it.
	openSpread = 0.1
	// membranePart is what the border of a protrusion reaches.
	membranePart = 0.27
	// gasHu and softest separate gas from fat, and lung from the rest.
	gasHu = -250
	// fluidLow and fluidHigh enclose the density of water.
	fluidLow, fluidHigh = -10, 22
)
