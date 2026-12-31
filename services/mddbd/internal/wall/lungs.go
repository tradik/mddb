package wall

import (
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

const (
	lungHu = -500
	// bowelGasHu is about the value of pure gas; lung holds tissue, too.
	bowelGasHu = -935
	// leastLungMl is less than a lung base and more than most gas in a bowel.
	leastLungMl = 60
	// chestCm2 is the lung in a plane from which on it shows the chest.
	chestCm2 = 100
)

// lungsOf are the cells of the lungs. Gas in the bowel is purer.
func lungsOf(p *trunk.Planes) []bool {
	set := make([]bool, len(p.Values))
	for i, v := range p.Values {
		set[i] = p.Body[i] && v < lungHu
	}
	lung := make([]bool, len(set))
	for _, part := range p.Grid.Components(set, int(leastLungMl*1000/p.Grid.CellVolume())) {
		sum := 0.0
		for _, i := range part {
			sum += float64(p.Values[i])
		}
		if sum/float64(len(part)) < bowelGasHu {
			continue
		}
		for _, i := range part {
			lung[i] = true
		}
	}
	return lung
}

// chest is the lowest plane that shows as much lung as the chest does, the
// number of planes when none does.
func chest(p *trunk.Planes, lung []bool) int {
	for z := range p.Grid.NZ {
		n := 0
		for _, in := range p.Grid.Layer(lung, z) {
			if in {
				n++
			}
		}
		if float64(n)*p.Grid.Size[0]*p.Grid.Size[1] >= chestCm2*100 {
			return z
		}
	}
	return p.Grid.NZ
}

// locate gives a place in both coordinates.
func locate(g *trunk.Geometry, p Vec) Place {
	v := g.Voxel(p)
	return Place{
		Voxel: segment.Point{Slice: round1(v.Slice), Row: round1(v.Row), Column: round1(v.Column)},
		Mm:    Vec{round1(p[0]), round1(p[1]), round1(p[2])},
	}
}
