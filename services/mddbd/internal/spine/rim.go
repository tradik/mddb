package spine

import (
	"math"
	"slices"
)

// Bone beyond the rim of an endplate. A healthy endplate is wider than the waist
// of its body too, and how much is taken from the column itself.

const (
	flareMax  = 6.0 // mm, the most that counts as the usual shape
	rimBeyond = 1.0 // mm outside the expected outline where an outgrowth begins
	rimReach  = 16  // mm outside the expected outline
	rimBody   = 7   // mm from the endplate into the body
	rimDisc   = 6   // mm from the endplate into the disc space
	// rimRays is how far the front half reaches to both sides. Behind it ribs
	// and pedicles join the body.
	rimRays = rays / 4
	// rimWaist is half the height around the middle of the body in which dense
	// tissue beside it is taken for a vessel.
	rimWaist = 4
	// rimFew is the number of samples that may reach farther than the extent.
	rimFew = 3
)

// flare is how far the endplates usually reach beyond the waist, by direction:
// the median over all endplates of the column.
func (l *levels) flare() outline {
	var out outline
	for ray := range out {
		var all []float64
		for _, b := range l.bodies {
			if b == nil {
				continue
			}
			for _, h := range [2]float64{b.top.flat.a - besideFrom, b.bottom.flat.a + besideFrom} {
				all = append(all, b.outlineAt(h)[ray]-b.waist[ray])
			}
		}
		out[ray] = clamped(median(all), 0, flareMax)
	}
	return out
}

// rim looks for bone that is connected with the edge of an endplate and lies
// outside the expected outline. side is 1 for the upper endplate, -1 for the
// lower one.
func (f *field) rim(b *body, side float64, flare *outline, bone float64) (volumeMl, extentMm float64, tip Vec) {
	const (
		wide, far = 2*rimRays + 1, rimReach + 1
		high      = rimBody + rimDisc + 1
	)
	plate := b.top
	if side < 0 {
		plate = b.bottom
	}
	place := func(i int) (at Vec, r, h float64) {
		ray, off, up := front-rimRays+i/(far*high), i/high%far, i%high
		u, v := direction(ray)
		r = b.waist[ray] + flare[ray] + rimBeyond + float64(off)
		edge := b.waist[ray] + flare[ray]
		h = plate.flat.at(u*edge, v*edge) + side*float64(up-rimBody)
		return b.frame.place(u*r, v*r, h), r, h
	}
	var dense [wide * far * high]bool
	for i := range dense {
		at, _, _ := place(i)
		dense[i] = f.at(at) >= bone
	}
	// A vessel with contrast agent runs along the whole body.
	for ray := range wide {
		for off := range far {
			u, v := direction(front - rimRays + ray)
			r := b.waist[front-rimRays+ray] + flare[front-rimRays+ray] + rimBeyond + float64(off)
			for h := -float64(rimWaist); h <= rimWaist; h += rimWaist {
				if f.at(b.frame.place(u*r, v*r, h)) >= bone {
					clear(dense[(ray*far+off)*high : (ray*far+off+1)*high])
				}
			}
		}
	}
	// It has to start at the edge, on the side of the body.
	var queue []int
	for ray := range wide {
		for up := range rimBody + 1 {
			if i := ray*far*high + up; dense[i] {
				dense[i] = false
				queue = append(queue, i)
			}
		}
	}
	for next := 0; next < len(queue); next++ {
		i := queue[next]
		ray, off, up := i/(far*high), i/high%far, i%high
		for _, n := range [6][3]int{{ray - 1, off, up}, {ray + 1, off, up}, {ray, off - 1, up}, {ray, off + 1, up}, {ray, off, up - 1}, {ray, off, up + 1}} {
			if n[0] < 0 || n[0] >= wide || n[1] < 0 || n[1] >= far || n[2] < 0 || n[2] >= high {
				continue
			}
			if j := (n[0]*far+n[1])*high + n[2]; dense[j] {
				dense[j] = false
				queue = append(queue, j)
			}
		}
	}
	if len(queue) <= rimFew {
		return 0, 0, Vec{}
	}
	for _, i := range queue {
		_, r, _ := place(i)
		volumeMl += r * 2 * math.Pi / rays / 1000
	}
	slices.SortFunc(queue, func(a, b int) int { return b/high%far - a/high%far })
	at := queue[rimFew]
	tip, _, _ = place(at)
	return volumeMl, rimBeyond + float64(at/high%far), tip
}
