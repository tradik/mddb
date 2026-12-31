package locate

import (
	"context"
	"fmt"
	"math"
)

// Ribs: the thin bones beside the spine, above the iliac crests.

const (
	// ribSideMm is how far from the middle of the spine a rib begins; what lies
	// nearer cannot be told from the vertebra it is joined to.
	ribSideMm = 42
	// ribDeepMm is less than the thickness of an organ full of contrast agent and
	// more than that of a rib.
	ribDeepMm = 9
	// ribPieceMl is the least size of a piece, ribHU the least of the highest value
	// in it: calcified cartilage and vessels stay below or are smaller.
	ribPieceMl, ribHU = 1.5, 330
)

var ribLimits = limits{3, 12, 400, 600}

// ribs finds those of both sides, as far as the scan shows them.
func (f *Finder) ribs(ctx context.Context) (map[Organ]*part, error) {
	coarse := f.grid
	bottom := f.marks.pelvisTop + 1 + cellsOf(ribAboveMm, coarse.Size[2])
	if bottom >= coarse.NZ {
		return nil, refuse(ReasonOutsideRange, "the scan does not reach the ribs")
	}
	top := min(coarse.NZ-1, bottom+cellsOf(ribReachMm, coarse.Size[2]))
	fine, err := coarse.finer(ctx, f.series, [3]int{0, 0, bottom}, [3]int{coarse.NX, coarse.NY, top}, boneMm)
	if err != nil {
		return nil, err
	}
	out := map[Organ]*part{}
	for organ, side := range map[Organ]float64{LeftRibs: 1, RightRibs: -1} {
		bone := make([]bool, len(fine.values))
		for i, v := range fine.values {
			if v < boneMin {
				continue
			}
			if at, ok := coarse.cellOf(fine.placeMm(i)); ok && f.marks.body[at] {
				x, _, z := coarse.Place(at)
				bone[i] = side*(float64(x)-f.marks.spineX[z])*coarse.Size[0] > ribSideMm
			}
		}
		bone = fine.Close(bone, marrowMm/2)
		p := newPart(fine, fine.thinBones(bone), boneMin, math.MaxInt16, ribLimits)
		// The ribs go as far up as the lungs.
		if p.cutOff = p.cutOff || count(coarse.Layer(f.marks.lung, coarse.NZ-1)) > 0; top < coarse.NZ-1 {
			p.cutOff, p.ends = true, fmt.Sprintf("Ribs more than %d mm above the iliac crests are left out, so the volume is a lower bound.", ribReachMm)
		}
		out[organ] = p
	}
	return out, ctx.Err()
}

// ribAboveMm keeps off the iliac crest, and no rib higher than ribReachMm above that
// is searched, which bounds the memory.
const ribAboveMm, ribReachMm = 6, 300

// thinBones keeps the pieces that are as thin and as dense as ribs.
func (g *grid) thinBones(bone []bool) []bool {
	depth, out := g.Distances(bone, true), make([]bool, len(bone))
	for _, piece := range g.Components(bone, cellsOf(ribPieceMl*1000, g.CellVolume())) {
		deepest, highest := float32(0), int16(0)
		for _, i := range piece {
			deepest, highest = max(deepest, depth[i]), max(highest, g.values[i])
		}
		if deepest > ribDeepMm*ribDeepMm || highest < ribHU {
			continue
		}
		for _, i := range piece {
			out[i] = true
		}
	}
	return out
}
