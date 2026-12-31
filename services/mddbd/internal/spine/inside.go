package spine

import (
	"math"
	"slices"

	"mddb/internal/segment"
)

// What the bodies and the disc spaces are made of.

const (
	gasHu = -150 // a thin cleft of gas is averaged with the disc around it

	discInside    = 0.85 // of the outline
	gasMargin     = 0.75 // mm from the endplates
	calciumMargin = 2.0
	// calciumSlice is the largest slice distance in mm at which calcium in a disc
	// can be told from the endplates that slant through a slice.
	calciumSlice = 1.5
	discStep     = 0.5 // mm along the axis; 1 mm across it

	coreInside = 0.7 // of the outline
	coreMargin = 6.0 // mm from the endplates
	// coreFront leaves out the back of the body, where veins leave it.
	coreFront = 0.3 // of the depth
)

// content is what fills a disc space.
type content struct {
	mean, gasMl, calciumMl float64
	box                    segment.Box
}

func (f *field) discContent(d *disc, bone float64, dims segment.Dims) content {
	top, bottom := d.surfaces()
	var out content
	var sum, n, gas, calcium float64
	bounds := newBounds()
	reach := math.Ceil(max(d.width, d.depth) / 2)
	for u := -reach; u <= reach; u++ {
		for v := -reach; v <= reach; v++ {
			if math.Hypot(u, v) > discInside*min(d.upper.at(u, v), d.lower.at(u, v)) {
				continue
			}
			low, high := bottom.at(u, v), top.at(u, v)
			for h := low + discStep/2; h < high; h += discStep {
				p := d.frame.place(u, v, h)
				value := f.at(p)
				sum, n = sum+value, n+1
				bounds.add(f.voxel(p))
				margin := min(h-low, high-h)
				if value <= gasHu && margin >= gasMargin {
					gas++
				}
				if value >= bone && margin >= calciumMargin {
					calcium++
				}
			}
		}
	}
	if n > 0 {
		out.mean = sum / n
	}
	out.gasMl, out.calciumMl = gas*discStep/1000, calcium*discStep/1000
	out.box = bounds.box(dims)
	return out
}

// trabecular is the mean density in the core of a body.
func (f *field) trabecular(b *body) float64 {
	var sum, n float64
	reach := math.Ceil(max(b.width, b.depth) / 2)
	for u := -reach; u <= reach; u++ {
		for v := coreFront*b.depth - b.waist[back]; v <= reach; v++ {
			if math.Hypot(u, v) > coreInside*b.waist.at(u, v) {
				continue
			}
			for h := b.bottom.at(u, v) + coreMargin; h <= b.top.at(u, v)-coreMargin; h++ {
				sum, n = sum+f.at(b.frame.place(u, v, h)), n+1
			}
		}
	}
	if n == 0 {
		return math.NaN() // a body flatter than twice the margin
	}
	return sum / n
}

const (
	canalDeepest    = 30 // mm from front to back, at most
	canalShallowest = 5
	// canalNarrow picks the depth: the narrowest tenth may be noise.
	canalNarrow = 0.1
	// canalHeights is the least number of heights, 1 mm apart, with a back wall.
	canalHeights = 5
)

// canalDepth is the distance from the back of a body to the arch behind it at
// the narrowest height. ok is false when the arch does not show.
func (f *field) canalDepth(b *body, bone float64) (mm float64, ok bool) {
	var all []float64
	for h := b.bottom.flat.a + 1; h < b.top.flat.a; h++ {
		wall := b.outlineAt(h).wall(back)
		var line []float64
		for _, u := range [3]float64{-3, 0, 3} {
			for r := float64(canalShallowest); r <= canalDeepest; r += 0.5 {
				if f.at(b.frame.place(u, -wall-r, h)) >= bone {
					line = append(line, r)
					break
				}
			}
		}
		if len(line) == 3 {
			all = append(all, median(line))
		}
	}
	if len(all) < canalHeights {
		return 0, false
	}
	slices.Sort(all)
	return all[int(canalNarrow*float64(len(all)))], true
}
