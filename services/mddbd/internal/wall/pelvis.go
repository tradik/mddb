package wall

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

// pelvis are the landmarks of the groins.
type pelvis struct {
	// heads are the middles of the femoral heads, the right one first.
	heads [2]Vec
	// middle is the x of the middle between them, and top the height of the upper
	// border of the pubic bones there.
	middle, top float64
	// spines are the front ends of the iliac wings, the right one first. The
	// inguinal ligament runs from there to the pubic bones.
	spines [2]Vec
}

const (
	// boneAbove leads from muscle to bone.
	boneAbove = 90
	// headInner is the least distance in mm from the middle of a femoral head to
	// its surface in a plane, and ballMm the radius of the ball that must be bone.
	headInner, ballMm = 14, 18
	leastBall         = 0.88
	// headFrom and headTo are how far to the side the heads lie.
	headFrom, headTo = 55, 112
	// marrowMm closes the spaces in bone.
	marrowMm = 3
	// symphysisMm is half the width in which the pubic bones are looked for.
	symphysisMm = 22
	// leastPubisCm2 is the least bone there.
	leastPubisCm2 = 0.8
	// pubisDown and pubisUp enclose the heights of the upper border, from the
	// middle of the heads.
	pubisDown, pubisUp = 60, 40
)

// findPelvis finds the femoral heads as balls of bone, and the pubic bones in
// front of and between them.
func findPelvis(p *trunk.Planes, t tones) (*pelvis, bool) {
	bone := bones(p, t)
	var best [2]float64
	out := &pelvis{}
	for z := range p.Grid.NZ {
		out.findHeads(p, bone, z, &best)
	}
	const level = 30 // mm one head may lie above the other
	if min(best[0], best[1]) < leastBall || math.Abs(out.heads[0][2]-out.heads[1][2]) > level {
		return nil, false
	}
	out.middle = (out.heads[0][0] + out.heads[1][0]) / 2
	return out, out.findPubis(p, bone) && out.findSpines(p, bone)
}

// findHeads keeps the places of one plane that are more like a ball of bone than
// the best so far of their side.
func (out *pelvis) findHeads(p *trunk.Planes, bone []bool, z int, best *[2]float64) {
	g := p.Layer()
	layer := p.Grid.Layer(bone, z)
	middle := middleOf(p, z)
	for i, d := range g.Distances(layer, true) {
		if !layer[i] || d < headInner*headInner || d > 4*headInner*headInner || i%2 > 0 {
			continue
		}
		x, y := p.Cell(i)
		aside := x - middle
		if math.Abs(aside) < headFrom || math.Abs(aside) > headTo {
			continue
		}
		side := 0
		if aside > 0 {
			side = 1
		}
		at := Vec{x, y, p.Height(z)}
		if share := ball(p, bone, at); share > best[side] {
			best[side], out.heads[side] = share, at
		}
	}
}

const (
	// spineFrom and spineTo enclose how far to the side the front ends of the
	// iliac wings lie, and spineUp and spineHigh how far above the heads.
	spineFrom, spineTo = 60, 170
	spineUp, spineHigh = 50, 120
	// tubercleMm is how far to the side the ligament ends at the pubic bones.
	tubercleMm = 25
)

// findSpines takes the foremost bone of each iliac wing.
func (b *pelvis) findSpines(p *trunk.Planes, bone []bool) bool {
	var found [2]bool
	for i, in := range bone {
		if !in {
			continue
		}
		cx, cy, cz := p.Grid.Place(i)
		at := Vec{p.First[0] + float64(cx)*p.Grid.Size[0], p.First[1] + float64(cy)*p.Grid.Size[1], p.Height(cz)}
		side := 0
		if at[0] > b.middle {
			side = 1
		}
		aside, up := math.Abs(at[0]-b.middle), at[2]-b.heads[side][2]
		if aside < spineFrom || aside > spineTo || up < spineUp || up > spineHigh {
			continue
		}
		if !found[side] || at[1] < b.spines[side][1] {
			b.spines[side], found[side] = at, true
		}
	}
	return found[0] && found[1]
}

// belowLigament reports whether a place in the front lies below the inguinal
// ligament, so that it belongs to the thigh.
func (b *pelvis) belowLigament(at Vec) bool {
	side := 0
	if at[0] > b.middle {
		side = 1
	}
	spine := b.spines[side]
	aside, end := math.Abs(at[0]-b.middle), math.Abs(spine[0]-b.middle)
	if at[2] >= spine[2] {
		return false
	}
	return aside > tubercleMm+(end-tubercleMm)*(at[2]-b.top)/(spine[2]-b.top)
}

// middleOf is the x of the middle of the body in a plane.
func middleOf(p *trunk.Planes, z int) float64 {
	sum, n := 0.0, 0.0
	for i, in := range p.Grid.Layer(p.Body, z) {
		if in {
			x, _ := p.Cell(i)
			sum, n = sum+x, n+1
		}
	}
	return sum / max(1, n)
}

// bones are the cells of bone. Metal of clothes lies on the skin or outside it.
func bones(p *trunk.Planes, t tones) []bool {
	set := make([]bool, len(p.Values))
	for z := range p.Grid.NZ {
		g := p.Layer()
		layer := make([]bool, g.Count())
		some := false
		depth := g.Distances(p.Grid.Layer(p.Body, z), true)
		for i, v := range p.LayerOf(z) {
			layer[i] = float64(v) >= t.muscle+boneAbove && p.Body[z*len(layer)+i] && depth[i] > skinDeep*skinDeep*4
			some = some || layer[i]
		}
		if some {
			copy(p.Grid.Layer(set, z), g.Close(layer, marrowMm))
		}
	}
	return set
}

// ball is the part of a ball that is bone.
func ball(p *trunk.Planes, bone []bool, at Vec) float64 {
	in, all := 0, 0
	size := p.Grid.Size
	for dz := -ballMm; float64(dz) <= ballMm; dz += int(size[2]) {
		for dy := -ballMm; dy <= ballMm; dy += 3 {
			for dx := -ballMm; dx <= ballMm; dx += 3 {
				if dx*dx+dy*dy+dz*dz > ballMm*ballMm {
					continue
				}
				all++
				if i, ok := p.At(Vec{at[0] + float64(dx), at[1] + float64(dy), at[2] + float64(dz)}); ok && bone[i] {
					in++
				}
			}
		}
	}
	return float64(in) / float64(all)
}

// findPubis finds the upper border of the pubic bones in the middle.
func (b *pelvis) findPubis(p *trunk.Planes, bone []bool) bool {
	front := (b.heads[0][1] + b.heads[1][1]) / 2
	height := (b.heads[0][2] + b.heads[1][2]) / 2
	found := false
	for z := range p.Grid.NZ {
		at := p.Height(z)
		if at < height-pubisDown || at > height+pubisUp {
			continue
		}
		area := 0.0
		for i, in := range p.Grid.Layer(bone, z) {
			if x, y := p.Cell(i); in && math.Abs(x-b.middle) < symphysisMm && y < front {
				area += p.Grid.Size[0] * p.Grid.Size[1] / 100
			}
		}
		if area >= leastPubisCm2 {
			b.top, found = at+p.Grid.Size[2]/2, true
		} else if found {
			break
		}
	}
	return found
}
