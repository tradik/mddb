package bodycomp

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// CrestToLevelMm is about how far the middle of L3 lies above the top of the
	// iliac wings of an adult.
	CrestToLevelMm = 45
	// wingFrom and wingTo are how far from the middle the iliac wings lie.
	wingFrom, wingTo = 50, 170
	// wingCm2 is the bone of one side in a plane through a wing, clearly more than
	// that of ribs, and topCm2 what is left at its top.
	wingCm2, topCm2 = 4, 1.5
)

// span are the heights of the longest run of planes of the abdomen.
func (s *stack) span() (low, high float64, ok bool) {
	var start, best, from int
	for i := 0; i <= len(s.planes); i++ {
		if i < len(s.planes) && s.planes[i].counted {
			continue
		}
		if i-start > best {
			best, from = i-start, start
		}
		start = i + 1
	}
	if best == 0 {
		return 0, 0, false
	}
	return s.planes[from].z - s.step/2, s.planes[from+best-1].z + s.step/2, true
}

// referenceLevel chooses where the areas are measured, by the first of these
// that the scan allows: the middle of the named vertebra when its name is
// certain, the lower ends of the kidneys, a distance above the iliac wings, and
// the middle of the abdomen in the scan.
func referenceLevel(in *Input, p *trunk.Planes, columns []column, s *stack, o *Options) (z float64, basis string, ok bool) {
	low, high, ok := s.span()
	if !ok {
		return 0, "", false
	}
	if in.Spine != nil && in.Spine.LabelsCertain {
		for i := range in.Spine.Vertebrae {
			if v := &in.Spine.Vertebrae[i]; v.Label == o.Level && within(v.Centre.Mm[2], low, high) {
				return v.Centre.Mm[2], BasisVertebra, true
			}
		}
	}
	if n := float64(len(in.KidneyLowerPolesMm)); n > 0 {
		sum := 0.0
		for _, pole := range in.KidneyLowerPolesMm {
			sum += pole
		}
		if within(sum/n, low, high) {
			return sum / n, BasisKidneyPoles, true
		}
	}
	if top, found := crest(p, columns, o.BoneHu); found && within(top+CrestToLevelMm, low, high) {
		return top + CrestToLevelMm, BasisIliacCrest, true
	}
	return (low + high) / 2, BasisMiddle, true
}

func within(z, low, high float64) bool { return z >= low && z <= high }

// crest is the height of the top of the iliac wings, the higher one.
func crest(p *trunk.Planes, columns []column, bone float64) (float64, bool) {
	area := p.Grid.Size[0] * p.Grid.Size[1] / 100
	top, ok := 0.0, false
	for side := -1.0; side <= 1; side += 2 {
		seen := false
		for z := range p.Grid.NZ {
			sum := 0.0
			body, values := p.Grid.Layer(p.Body, z), p.LayerOf(z)
			for i, in := range body {
				x, _ := p.Cell(i)
				if off := side * (x - columns[z].x); in && off > wingFrom && off < wingTo && float64(values[i]) >= bone {
					sum += area
				}
			}
			if seen && sum < topCm2 {
				if at := p.Height(z) - p.Grid.Size[2]/2; !ok || at > top {
					top, ok = at, true
				}
				break
			}
			seen = seen || sum >= wingCm2
		}
	}
	return top, ok
}

// sliceAt is the slice of a series closest to a height in the middle of the
// picture.
func sliceAt(p *trunk.Planes, z float64) int {
	best, off := 0, math.Inf(1)
	for slice := range p.Dims.Slices {
		at := p.Place(float64(slice), float64(p.Dims.Rows-1)/2, float64(p.Dims.Columns-1)/2)[2]
		if d := math.Abs(at - z); d < off {
			best, off = slice, d
		}
	}
	return best
}
