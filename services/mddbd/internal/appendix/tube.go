package appendix

import (
	"math"
	"slices"

	"mddb/internal/closeup"
)

const (
	// cellMm is the side of the cells. A normal appendix is several of them wide.
	cellMm = 1.0
	// aroundMm and aboveMm are how far from the lowest place of the caecum the
	// structure is looked for, to the sides and below, and above it.
	aroundMm, aboveMm = 80, 85
	// gasHu is below all fat, so that small bubbles count as gas, and besideGasMm is
	// how far the blur of gas reaches, in which the wall can read like fat.
	gasHu, besideGasMm = -150, 1.6
	// filletMm is how much more than the wide parts themselves is left out, for the
	// corners a ball does not reach.
	filletMm = 1.5
	// touchMm is up to which distance two parts touch.
	touchMm = 1.8
	// bytesPerCell is what the steps take for every cell, distances included.
	bytesPerCell = 32
)

// scene is the surroundings of the caecum.
type scene struct {
	*closeup.View
	caecum *caecum
	// fat, soft and middle are the values of the tissues in this scan.
	fat, soft, middle, noise float64
	// denseHu and maxDiameterMm are those of the options.
	denseHu, maxDiameterMm float64
	// solid is what is no fat, thin the part of it that is less wide than a loop of
	// bowel without the wall of the caecum.
	solid, thin []bool
	// beside is how far a cell lies from the wide parts, and off how far from the
	// content of the caecum, both squared.
	beside, off []float32
}

// part splits what stands out against fat into wide and thin parts.
func (s *scene) part() {
	g := &s.Grid
	n := g.Count()
	s.solid = make([]bool, n)
	gas := make([]bool, n)
	for i, hu := range s.Hu {
		gas[i] = hu < gasHu
	}
	nearGas := g.Near(gas, besideGasMm)
	inside := contents(g, s.Hu)
	for _, part := range g.Components(slices.Clone(inside), 1) {
		if !slices.ContainsFunc(part, func(i int32) bool { return s.caecum.holds(s.Place(int(i))) }) {
			for _, i := range part { // another loop
				inside[i] = false
			}
		}
	}
	s.off = g.Distances(inside, false)
	for i, hu := range s.Hu {
		s.solid[i] = nearGas[i] || float64(hu) >= s.middle
	}
	radius := s.maxDiameterMm / 2
	wide := make([]bool, n)
	for i, d := range g.Distances(s.solid, true) {
		wide[i] = float64(d) > radius*radius
	}
	s.thin = make([]bool, n)
	reach := radius + filletMm
	for i, d := range g.Distances(wide, false) {
		beyond := s.solid[i] && s.off[i] > wallMm*wallMm
		wide[i] = beyond && float64(d) <= reach*reach
		s.thin[i] = beyond && !wide[i]
	}
	s.beside = g.Distances(wide, false)
}

// fatShare is the part of the surroundings of the caecum, up to 25 mm from it and
// not far above its lowest place, that is fat.
func (s *scene) fatShare() float64 {
	const from, to, above = 6, 25, 30
	fat, all := 0, 0
	for i, hu := range s.Hu {
		if s.Place(i)[2] > s.caecum.lowest[2]+above {
			break // the cells run upwards
		}
		if s.off[i] < from*from || s.off[i] > to*to {
			continue
		}
		all++
		if float64(hu) < s.middle && hu > gasHu {
			fat++
		}
	}
	return float64(fat) / float64(max(1, all))
}

// touches is the part of some cells that lies against something wide that is not
// the caecum, or at the border of what was read.
func (s *scene) touches(cells []int32) float64 {
	n := 0
	for _, i := range cells {
		if s.AtEdge(int(i), touchMm) || s.beside[i] <= touchMm*touchMm {
			n++
		}
	}
	return float64(n) / float64(max(1, len(cells)))
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
