package wall

import (
	"cmp"
	"math"
	"slices"
)

const (
	// navelMm is how far from the front the umbilicus may lie, and navelAcross
	// about how wide it is.
	navelMm, navelInner, navelOuter = 35, 24, 40
	// navelShare and navelLess: the skin over it is closer to the layer than
	// around it, by a share and by mm.
	navelShare, navelLess = 0.65, 5
)

// fatOver is the thickness of the fat between the layer and the skin with its
// folds. It is the lower third of a small surrounding, because a fold is narrow.
func (s *sheet) fatOver() []float64 {
	own := make([]float64, len(s.edge))
	for i := range own {
		x, z := i%across, i/across
		soft := func(depth int) bool { return s.hu[s.cell(x, depth, z)] >= navelHu }
		depth := int(s.top[i])
		skin := depth - skinEdge
		for depth > skin && !soft(depth) {
			depth--
		}
		for float64(depth) > s.edge[i] && soft(depth) {
			depth--
		}
		own[i] = max(0, float64(depth)-s.edge[i])
	}
	out := make([]float64, len(own))
	var near []float64
	for i := range out {
		x, z := i%across, i/across
		near = near[:0]
		for row := max(0, z-1); row <= min(s.grid.NZ-1, z+1); row++ {
			for col := max(0, x-3); col <= min(across-1, x+3); col++ {
				near = append(near, own[s.at(col, row)])
			}
		}
		slices.Sort(near)
		out[i] = near[len(near)/3]
	}
	return out
}

// navelHu is between fat and skin.
const navelHu = -20

// skinEdge is how deep in mm the blurred edge of the skin, or air between its
// folds, reaches.
const skinEdge = 8

// navelPlace is a place that looks like an umbilicus.
type navelPlace struct {
	x, z int
	// depth is the fat left over it, and less how much that is less than around it.
	depth, less float64
}

// findNavel finds the umbilicus as the place in the midline where the skin, or
// its folds, come clearly closer to the layer than around it. All such places are
// returned, the clearest first.
func (s *sheet) findNavel() []navelPlace {
	reach := int(navelMm / s.grid.Size[0])
	var out []navelPlace
	fat := s.fatOver()
	for row := range s.grid.NZ {
		for col := arcRays - reach; col <= arcRays+reach; col++ {
			if place, ok := s.navelAt(fat, col, row); ok {
				out = append(out, place)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b navelPlace) int { return cmp.Compare(b.less, a.less) })
	return out
}

// navelAt reports whether the fat over a place is clearly less than around it.
func (s *sheet) navelAt(fat []float64, col, row int) (navelPlace, bool) {
	i := s.at(col, row)
	if s.skipped[i] != skipNothing && s.skipped[i] != skipThin {
		return navelPlace{}, false
	}
	own := fat[i]
	around, along := s.fatAround(fat, col, row)
	if len(around) < 30 { // too close to the end of the scan
		return navelPlace{}, false
	}
	slices.Sort(along)
	if along[len(along)/2] < own+navelLess { // a scar goes on above and below
		return navelPlace{}, false
	}
	slices.Sort(around)
	usual := around[len(around)/4]
	less := usual - own
	return navelPlace{col, row, own, less}, less >= navelLess && own <= navelShare*usual
}

// fatAround is the fat on rings around a place, and that above and below it alone.
func (s *sheet) fatAround(fat []float64, col, row int) (around, along []float64) {
	step := s.grid.Size
	for turn := range 16 {
		sin, cos := math.Sincos(2 * math.Pi * float64(turn) / 16)
		for r := float64(navelInner); r <= navelOuter; r += 8 {
			c, w := col+int(r*sin/step[0]), row+int(r*cos/step[2])
			if w < 0 || w >= s.grid.NZ {
				continue
			}
			j := s.at(c, w)
			around = append(around, fat[j])
			if turn%8 == 0 {
				along = append(along, fat[j])
			}
		}
	}
	return around, along
}
