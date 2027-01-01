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

// The size of a belt: the directions, the steps outwards and the heights.
const (
	rimWide, rimFar = 2*rimRays + 1, rimReach + 1
	rimHigh         = rimBody + rimDisc + 1
)

// belt is the space outside the expected outline of an endplate, in front and
// beside the body. Its samples run by height, then outwards, then by direction.
type belt struct {
	*body
	flare *outline
	plate *surface
	// side is 1 for the upper endplate, -1 for the lower one.
	side float64
	// dense are the samples of bone.
	dense [rimWide * rimFar * rimHigh]bool
}

// place is where a sample lies, and its distance from the axis of the body.
func (t *belt) place(i int) (at Vec, r float64) {
	ray, off, up := front-rimRays+i/(rimFar*rimHigh), i/rimHigh%rimFar, i%rimHigh
	u, v := direction(ray)
	r = t.waist[ray] + t.flare[ray] + rimBeyond + float64(off)
	edge := t.waist[ray] + t.flare[ray]
	h := t.plate.flat.at(u*edge, v*edge) + t.side*float64(up-rimBody)
	return t.frame.place(u*r, v*r, h), r
}

// clearVessels takes out what is as dense beside the middle of the body: a vessel
// with contrast agent runs along the whole body.
func (t *belt) clearVessels(f *field, bone float64) {
	for ray := range rimWide {
		for off := range rimFar {
			u, v := direction(front - rimRays + ray)
			r := t.waist[front-rimRays+ray] + t.flare[front-rimRays+ray] + rimBeyond + float64(off)
			for h := -float64(rimWaist); h <= rimWaist; h += rimWaist {
				if f.at(t.frame.place(u*r, v*r, h)) >= bone {
					clear(t.dense[(ray*rimFar+off)*rimHigh : (ray*rimFar+off+1)*rimHigh])
				}
			}
		}
	}
}

// fromEdge takes the samples out of dense that hang together with the edge of the
// endplate, on the side of the body, and lists them.
func (t *belt) fromEdge() []int {
	var queue []int
	take := func(i int) {
		if t.dense[i] {
			t.dense[i] = false
			queue = append(queue, i)
		}
	}
	for ray := range rimWide {
		for up := range rimBody + 1 {
			take(ray*rimFar*rimHigh + up)
		}
	}
	for next := 0; next < len(queue); next++ {
		i := queue[next]
		ray, off, up := i/(rimFar*rimHigh), i/rimHigh%rimFar, i%rimHigh
		for _, n := range [6][3]int{{ray - 1, off, up}, {ray + 1, off, up}, {ray, off - 1, up}, {ray, off + 1, up}, {ray, off, up - 1}, {ray, off, up + 1}} {
			if n[0] >= 0 && n[0] < rimWide && n[1] >= 0 && n[1] < rimFar && n[2] >= 0 && n[2] < rimHigh {
				take((n[0]*rimFar+n[1])*rimHigh + n[2])
			}
		}
	}
	return queue
}

// rim looks for bone that is connected with the edge of an endplate and lies
// outside the expected outline. side is 1 for the upper endplate, -1 for the
// lower one.
func (f *field) rim(b *body, side float64, flare *outline, bone float64) (volumeMl, extentMm float64, tip Vec) {
	t := &belt{body: b, flare: flare, plate: b.top, side: side}
	if side < 0 {
		t.plate = b.bottom
	}
	for i := range t.dense {
		at, _ := t.place(i)
		t.dense[i] = f.at(at) >= bone
	}
	t.clearVessels(f, bone)
	queue := t.fromEdge()
	if len(queue) <= rimFew {
		return 0, 0, Vec{}
	}
	for _, i := range queue {
		_, r := t.place(i)
		volumeMl += r * 2 * math.Pi / rays / 1000
	}
	slices.SortFunc(queue, func(a, b int) int { return b/rimHigh%rimFar - a/rimHigh%rimFar })
	at := queue[rimFew]
	tip, _ = t.place(at)
	return volumeMl, rimBeyond + float64(at/rimHigh%rimFar), tip
}
