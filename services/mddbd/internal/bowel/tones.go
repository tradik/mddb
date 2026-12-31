package bowel

import "mddb/internal/bodycomp/trunk"

// tones are the values of fat and soft tissue in this scan. Tube voltage and
// contrast agent move them.
type tones struct{ fat, soft float64 }

const (
	fatLow, fatHigh   = -150, -60
	softLow, softHigh = 15, 120
	toneBin           = 5
	// leastToneCells is the number of cells a tone needs to count as seen.
	leastToneCells = 200
)

func newTones(p *trunk.Planes) (tones, bool) {
	fat, seenFat := peak(p, fatLow, fatHigh)
	soft, seenSoft := peak(p, softLow, softHigh)
	return tones{fat, soft}, seenFat && seenSoft
}

// peak is the most frequent value of the trunk between two values.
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

// middle is halfway between fat and soft tissue.
func (t tones) middle() float64 { return (t.fat + t.soft) / 2 }

const (
	// gasHu is about halfway between gas and the wall of a bowel, where the edge
	// of the lumen is.
	gasHu = -480
	// edgeSpreadHu is how far gasHu is moved to see how much a size depends on it.
	edgeSpreadHu = 100
	// fluidLow and fluidHigh enclose fluid and thin bowel contents.
	fluidLow, fluidHigh = -25, 85
)
