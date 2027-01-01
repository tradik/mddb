package locate

import (
	"context"
	"math"

	"mddb/internal/segment"
)

// The bones of the pelvis: both hip bones, the sacrum and the heads of the thigh
// bones.

const (
	// boneMin is the least value of bone, in cells of about boneMm.
	boneMin, boneMm = 150, 1.7
	// pelvisSideMost, pelvisDown and pelvisUp enclose the bones of the pelvis, from
	// the middle between the hips and from the iliac crests.
	pelvisSideMost, pelvisDown, pelvisUp = 200, 110, 12
	// The socket lies up to socketMm beyond the head. The neck leaves the head
	// towards neckSide and downwards.
	socketGapMm, socketMm = 1.5, 9
	neckSide, neckDown    = 0.45, 0.5
	// The bone beside and below the head, up to trochanterMm from it, is the thigh.
	trochanterSide, trochanterMm = 0.75, 50
	// The sacrum crosses the middle between sacrumFrom and sacrumTo above the hips.
	sacrumFrom, sacrumTo, sacrumSide = 40, 65, 12
	// Inside the bodies on both sides of the lowest disc a ball of discMm lies
	// lumbarUp above the lower end of the lumbar one and sacralDown below it.
	discMm, lumbarUp, sacralDown = 9, 13, 20
	// sacrumLate: the way from the socket to the joint with the sacrum is longer
	// than the one from the middle of the sacrum by about so many steps.
	sacrumLate = 50
)

// The owners of the cells of bone in the pelvis.
const (
	ownerHead   = 1 // of the left side; the right one is next
	ownerHip    = 3
	ownerSacrum = 5
	ownerLumbar = 6
)

// pelvicBones are the bones of the pelvis in smaller cells.
type pelvicBones struct {
	*grid
	owner []uint8
	hips  *hips
	// top is the lower end of the lowest lumbar vertebra, nil when it is not known.
	top *plane
}

// plane is one across the spine, in mm (grid.mmOf).
type plane struct{ at, normal [3]float64 }

// above is how far a place lies above the plane.
func (p *plane) above(at [3]float64) (mm float64) {
	for axis := range at {
		mm += (at[axis] - p.at[axis]) * p.normal[axis]
	}
	return mm
}

// along is the place mm above the middle.
func (p *plane) along(mm float64) (at [3]float64) {
	for axis := range at {
		at[axis] = p.at[axis] + mm*p.normal[axis]
	}
	return at
}

// findPelvicBones parts the bones of the pelvis.
func (f *Finder) findPelvicBones(ctx context.Context) (*pelvicBones, error) {
	h, err := f.findHips(ctx)
	if err != nil {
		return nil, err
	}
	coarse, middle, top := f.grid, h.middle(), f.marks.pelvisTop
	from := [3]int{int(coarse.cellAt(0, middle[0]-pelvisSideMost)), 0, int(coarse.cellAt(2, middle[2]-pelvisDown))}
	to := [3]int{int(coarse.cellAt(0, middle[0]+pelvisSideMost)), coarse.NY - 1, top + cellsOf(pelvisUp, coarse.Size[2])}
	fine, err := coarse.finer(ctx, f.series, from, to, boneMm)
	if err != nil {
		return nil, err
	}
	p := &pelvicBones{grid: fine, hips: h, top: f.sacrumTop(), owner: make([]uint8, len(fine.values))}
	bone := make([]bool, len(fine.values))
	for i, v := range fine.values {
		at := fine.placeMm(i)
		if bone[i] = v >= boneMin && f.inBody(at); bone[i] {
			p.owner[i] = p.marker(at, middle)
		}
	}
	fine.spread(bone, p.owner, map[uint8]int32{ownerSacrum: sacrumLate, ownerLumbar: sacrumLate}, p.allowed)
	for i := range p.owner {
		if !bone[i] {
			p.owner[i] = 0
		}
	}
	// The spaces inside a bone go to the one that is nearest to them.
	whole := fine.Close(bone, marrowMm)
	fine.FillHoles(whole)
	fine.spread(whole, p.owner, nil, func(int, uint8) bool { return true })
	return p, ctx.Err()
}

// hipLimits and sacrumLimits are the volumes of the bones with their marrow.
var hipLimits, sacrumLimits = limits{60, 130, 520, 700}, limits{40, 90, 380, 520}

// sideLimits are for the volume of one hip bone over that of the other.
var sideLimits = limits{0.6, 0.8, 1.25, 1.65}

// pelvis finds the hip bones and the sacrum.
func (f *Finder) pelvis(ctx context.Context) (map[Organ]*part, error) {
	p, err := f.findPelvicBones(ctx)
	if err != nil {
		return nil, err
	}
	bone := func(owner uint8, volume limits) *part {
		set := make([]bool, len(p.owner))
		for i, o := range p.owner {
			set[i] = o == owner
		}
		return newPart(p.grid, p.SetOf(p.Largest(set)), boneMin, math.MaxInt16, volume)
	}
	left, right := bone(ownerHip, hipLimits), bone(ownerHip+1, hipLimits)
	ratio := left.volumeMl / max(right.volumeMl, 1)
	for _, hip := range []*part{left, right} {
		hip.judge(symmetryCheck, sideLimits.score(ratio), "The left hip bone has %.0f ml and the right one %.0f ml.", left.volumeMl, right.volumeMl)
	}
	sacrum := &part{err: refuse(ReasonNoSpine, "the lowest lumbar vertebra is not known, so the sacrum cannot be told from the spine")}
	if p.top != nil {
		sacrum = bone(ownerSacrum, sacrumLimits)
	}
	return map[Organ]*part{LeftHipBone: left, RightHipBone: right, Sacrum: sacrum}, nil
}

// symmetryCheck names the check that both sides are alike.
const symmetryCheck = "symmetry"

// marker says which bone a place certainly belongs to, 0 for none.
func (p *pelvicBones) marker(at, middle [3]float64) uint8 {
	if p.top != nil {
		if distance(at, p.top.along(lumbarUp)) < discMm {
			return ownerLumbar
		}
		if distance(at, p.top.along(-sacralDown)) < discMm {
			return ownerSacrum
		}
	}
	if up := at[2] - middle[2]; up >= sacrumFrom && up <= sacrumTo && math.Abs(at[0]-middle[0]) <= sacrumSide {
		return ownerSacrum
	}
	for side := range p.hips {
		if owner := p.markerByHead(at, side); owner > 0 {
			return owner
		}
	}
	return 0
}

// markerByHead is the marker of a place by where it lies to the head of a side, 0
// for none.
func (p *pelvicBones) markerByHead(at [3]float64, side int) uint8 {
	head := &p.hips[side]
	d := distance(at, head.at)
	if d <= head.radius {
		return ownerHead + uint8(side) // #nosec G115 -- 0 or 1
	}
	out := p.outward(at, side)
	if out/d > trochanterSide && at[2] < head.at[2] && d < head.radius+trochanterMm {
		return ownerHead + uint8(side) // #nosec G115 -- 0 or 1
	}
	if d >= head.radius+socketGapMm && d <= head.radius+socketMm && out/d < neckSide && (head.at[2]-at[2])/d < neckDown {
		return ownerHip + uint8(side) // #nosec G115 -- 0 or 1
	}
	return 0
}

// outward is how far a place lies beside the middle of a head, away from the
// middle of the body.
func (p *pelvicBones) outward(at [3]float64, side int) float64 {
	return (at[0] - p.hips[side].at[0]) * [2]float64{1, -1}[side]
}

// allowed keeps a thigh bone below the top of its head and beside it, and the
// sacrum and the spine on their sides of the disc between them.
func (p *pelvicBones) allowed(cell int, owner uint8) bool {
	switch owner {
	case ownerSacrum:
		return p.top == nil || p.top.above(p.placeMm(cell)) < 0
	case ownerLumbar:
		return p.top.above(p.placeMm(cell)) >= 0
	case ownerHip, ownerHip + 1:
		return true
	}
	side := int(owner - ownerHead)
	at, head := p.placeMm(cell), &p.hips[side]
	return at[2] < head.at[2]+head.radius && p.outward(at, side) > -head.radius
}

func distance(a, b [3]float64) float64 {
	return math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2])
}

// placeMm is the place of a cell in mm, see mmOf.
func (g *grid) placeMm(i int) [3]float64 {
	x, y, z := g.Place(i)
	return [3]float64{g.mmOf(0, float64(x)), g.mmOf(1, float64(y)), g.mmOf(2, float64(z))}
}

// cellOf is the cell at a place; ok is false beyond the grid.
func (g *grid) cellOf(at [3]float64) (cell int, ok bool) {
	x, y, z := int(math.Round(g.cellAt(0, at[0]))), int(math.Round(g.cellAt(1, at[1]))), int(math.Round(g.cellAt(2, at[2])))
	if !g.holds(x, y, z) {
		return 0, false
	}
	return g.Index(x, y, z), true
}

func (f *Finder) inBody(at [3]float64) bool {
	i, ok := f.grid.cellOf(at)
	return ok && f.marks.body[i]
}

// sacrumTop is the lower end of the lowest lumbar vertebra, nil when it is not
// known.
func (f *Finder) sacrumTop() *plane {
	s := f.series.Sacrum
	if s == nil {
		return nil
	}
	return &plane{f.grid.voxelMm(s.Centre), s.Normal}
}

// voxelMm is the place of a voxel in mm, see mmOf.
func (g *grid) voxelMm(p segment.Point) (at [3]float64) {
	index := [3]float64{p.Slice, p.Row, p.Column}
	for patient, axis := range g.source.axis {
		v := index[axis]
		if g.source.reversed[patient] {
			v = float64(g.source.dims[axis]-1) - v
		}
		at[patient] = (v + 0.5) * g.voxelSize(patient)
	}
	return at
}
