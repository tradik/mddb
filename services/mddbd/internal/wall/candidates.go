package wall

import (
	"math"
)

// candidate is a part of the sheet that is open or has something tall on it.
type candidate struct {
	all, open []int32
}

func (a *analysis) candidates(open []bool) []candidate {
	s := a.sheet
	g := s.flat()
	some := make([]bool, len(open))
	mid := a.tones.at(0.5)
	for i := range some {
		some[i] = open[i] || s.skipped[i] == skipNothing && s.tall(i%across, i/across, mid) >= a.opts.MinProtrusionMm
	}
	least := int(min(leastTallCm2*100, a.opts.MinOpeningMm*a.opts.MinOpeningMm/2) / (g.Size[0] * g.Size[1]))
	var out []candidate
	for _, part := range g.Components(g.Near(some, joinMm), least) {
		var c candidate
		for _, i := range part {
			if some[i] {
				c.all = append(c.all, i)
			}
			if open[i] {
				c.open = append(c.open, i)
			}
		}
		if len(c.all) >= least {
			out = append(out, c)
		}
	}
	return out
}

// tall is the height of the soft tissue or gas that stands on the layer.
func (s *sheet) tall(x, z int, mid float64) float64 {
	edge := int(math.Ceil(s.edge[s.at(x, z)]))
	last := min(s.grid.NY-inwards-1, int(s.top[s.at(x, z)])-skinDeep)
	for depth := edge + 1; depth <= last; depth++ {
		if v := float64(s.hu[s.cell(x, depth, z)]); v < mid && v >= gasHu {
			return float64(depth - edge - 1)
		}
	}
	return float64(max(0, last-edge))
}

// leastStomaCm2 is the least area over which the skin comes down to the layer and
// gas passes it.
const leastStomaCm2 = 1

// stomas lists the places where the skin comes down to the layer and gas lies in
// it. The umbilicus has no gas inside the layer.
func (a *analysis) stomas() {
	s := a.sheet
	g := s.flat()
	set := make([]bool, len(s.edge))
	for i, why := range s.skipped {
		set[i] = why == skipThin && s.gasInWall(i)
	}
	for _, part := range g.Components(set, int(leastStomaCm2*100/(g.Size[0]*g.Size[1]))) {
		if x, z := middleOfPlaces(part); !a.nearNavel(part) {
			a.wall.StomaLike = append(a.wall.StomaLike, locate(s.Geometry, s.place(x, s.edge[s.at(x, z)], z)))
		}
	}
}

// gasInWall reports whether gas lies in the outer half of the wall.
func (s *sheet) gasInWall(i int) bool {
	x, z := i%across, i/across
	edge := int(s.edge[i])
	for depth := edge - barrierIn/2; depth <= edge; depth++ {
		if s.hu[s.cell(x, depth, z)] < gasHu {
			return true
		}
	}
	return false
}

// passing are the places at which gas lies inside the wall, or the wall is
// thicker than around because bowel runs through it.
func (s *sheet) passing(places []int32, thick, layerHu float64) []int32 {
	var out []int32
	for _, i := range places {
		x, z := int(i)%across, int(i)/across
		if s.gasInWall(int(i)) || thick > 0 && s.thickness(x, z, layerHu) > thick+passMm {
			out = append(out, i)
		}
	}
	return out
}
