package spine

import "math"

const (
	metalHu     = 2000 // HU in an averaged cell: denser than any bone
	metalSide   = 45   // mm from the middle of the column
	metalAbove  = 5    // mm beyond the endplates of a level
	metalLayers = 0.1  // part of the column with metal that explains why none is found
	metalLevels = 0.5  // part of the levels with metal that is too much
)

// metal lists the cells with metal around the path of the column.
func (s *survey) metal(path []Vec) []Vec {
	var out []Vec
	for i, v := range s.values {
		if v < metalHu {
			continue
		}
		p := s.origin.plus(Vec{
			float64(i%s.n[0]) * s.cell[0], float64(i/s.n[0]%s.n[1]) * s.cell[1], float64(i/(s.n[0]*s.n[1])) * s.cell[2],
		})
		if at := along(path, p[2]); math.Hypot(p[0]-at[0], p[1]-at[1]) <= metalSide {
			out = append(out, p)
		}
	}
	return out
}

// metalPart is the part of the cross-sections that have metal.
func metalPart(metal []Vec, path []Vec) float64 {
	heights := map[float64]bool{}
	for _, p := range metal {
		heights[p[2]] = true
	}
	return float64(len(heights)) / float64(len(path))
}

func (b *body) hasMetal(metal []Vec) bool {
	for _, p := range metal {
		if _, _, h := b.frame.within(p); h > b.bottom.flat.a-metalAbove && h < b.top.flat.a+metalAbove {
			return true
		}
	}
	return false
}
