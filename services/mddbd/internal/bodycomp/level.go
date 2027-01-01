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
	if z, found := vertebraLevel(in, o.Level, low, high); found {
		return z, BasisVertebra, true
	}
	if z, found := polesLevel(in); found && within(z, low, high) {
		return z, BasisKidneyPoles, true
	}
	if top, found := crest(p, columns, o.BoneHu); found && within(top+CrestToLevelMm, low, high) {
		return top + CrestToLevelMm, BasisIliacCrest, true
	}
	return (low + high) / 2, BasisMiddle, true
}

// vertebraLevel is the middle of the vertebra with a name, when the names are
// certain and it lies between two heights.
func vertebraLevel(in *Input, level string, low, high float64) (z float64, ok bool) {
	if in.Spine == nil || !in.Spine.LabelsCertain {
		return 0, false
	}
	for i := range in.Spine.Vertebrae {
		if v := &in.Spine.Vertebrae[i]; v.Label == level && within(v.Centre.Mm[2], low, high) {
			return v.Centre.Mm[2], true
		}
	}
	return 0, false
}

// polesLevel is the mean height of the lower ends of the kidneys.
func polesLevel(in *Input) (z float64, ok bool) {
	n := float64(len(in.KidneyLowerPolesMm))
	if n == 0 {
		return 0, false
	}
	sum := 0.0
	for _, pole := range in.KidneyLowerPolesMm {
		sum += pole
	}
	return sum / n, true
}

func within(z, low, high float64) bool { return z >= low && z <= high }

// wingCm2At is the area of bone in a plane where the iliac wing of a side lies.
func wingCm2At(p *trunk.Planes, z int, middle, side, bone float64) float64 {
	area := p.Grid.Size[0] * p.Grid.Size[1] / 100
	sum := 0.0
	body, values := p.Grid.Layer(p.Body, z), p.LayerOf(z)
	for i, in := range body {
		x, _ := p.Cell(i)
		if off := side * (x - middle); in && off > wingFrom && off < wingTo && float64(values[i]) >= bone {
			sum += area
		}
	}
	return sum
}

// wingTop is the height of the top of the iliac wing of a side.
func wingTop(p *trunk.Planes, columns []column, side, bone float64) (float64, bool) {
	seen := false
	for z := range p.Grid.NZ {
		sum := wingCm2At(p, z, columns[z].x, side, bone)
		if seen && sum < topCm2 {
			return p.Height(z) - p.Grid.Size[2]/2, true
		}
		seen = seen || sum >= wingCm2
	}
	return 0, false
}

// crest is the height of the top of the iliac wings, the higher one.
func crest(p *trunk.Planes, columns []column, bone float64) (float64, bool) {
	top, ok := 0.0, false
	for side := -1.0; side <= 1; side += 2 {
		if at, found := wingTop(p, columns, side, bone); found && (!ok || at > top) {
			top, ok = at, true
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
