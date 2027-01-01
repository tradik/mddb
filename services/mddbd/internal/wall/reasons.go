package wall

import (
	"fmt"
	"math"
)

// surroundings are the share of the ring around an opening in which the layer
// shows, the usual fat over it, and whether all of it lies in the field.
func (a *analysis) surroundings(f found) (seen, fat float64, complete bool) {
	s := a.sheet
	n, sum := 0.0, 0.0
	complete = true
	for _, i := range f.ring {
		complete = complete && s.skipped[i] != skipCut
		if float64(f.barriers[i]) >= a.tones.at(openPart) {
			n++
		}
		sum += s.top[i] - s.edge[i]
	}
	total := math.Max(1, float64(len(f.ring)))
	return n / total, sum / total, complete
}

func (a *analysis) reasons(f found) []string {
	out := []string{fmt.Sprintf("The layer of muscle and fascia is open over %.0f × %.0f mm.", f.hole.width, f.hole.length)}
	if f.p.bounded {
		out = append(out, "Fat continues from inside the abdomen through the opening and has a border of its own there. A thin layer that bulges as a whole looks the same.")
	}
	if f.gas {
		out = append(out, "Gas as in bowel lies outside the layer.")
	}
	if f.byGas {
		out = append(out, "Bowel fills the opening. The size is that of the bowel seen in it, and the opening may be wider.")
	}
	if a.scarLike(f) {
		out = append(out, "A line of denser tissue runs from the layer to the skin beside it, as a scar does.")
	}
	return out
}

const (
	// scarFrom and scarTo are how far from a protrusion a scar is looked for.
	scarFrom, scarTo = 3, 30
	// scarCm2 is the least area on which a scar stands on the layer.
	scarCm2 = 1
	// scarBesideMm is how far a scar may lean to the side.
	scarBesideMm = 3
)

// scarLike reports whether soft tissue runs from the layer to the skin beside a
// protrusion, away from the umbilicus.
func (a *analysis) scarLike(f found) bool {
	s, area := a.sheet, 0.0
	for _, i := range s.aroundRing(f.p.columns(), scarFrom, scarTo) {
		x, z := int(i)%across, int(i)/across
		if s.skipped[i] == skipNothing && !a.nearNavel([]int32{i}) && s.strandToSkin(x, z, a.tones.at(layerPart)) {
			area += s.widthOf(x, z) * s.grid.Size[2]
		}
	}
	return area >= scarCm2*100
}

// strandToSkin reports whether tissue denser than fat lies at every depth from
// the layer to the skin.
func (s *sheet) strandToSkin(x, z int, layerHu float64) bool {
	i := s.at(x, z)
	from, to := int(math.Ceil(s.edge[i]))+1, min(s.grid.NY-inwards-1, int(s.top[i])-skinDeep-2)
	beside := int(math.Round(scarBesideMm / s.widthOf(x, z)))
	for depth := from; depth <= to; depth++ {
		dense := false
		for col := max(0, x-beside); col <= min(across-1, x+beside) && !dense; col++ {
			dense = float64(s.hu[s.cell(col, depth, z)]) >= layerHu
		}
		if !dense {
			return false
		}
	}
	return to-from >= 2*thinMm
}
