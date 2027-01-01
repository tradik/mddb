package locate

import (
	"context"
	"math"

	"mddb/internal/segment"
)

// Heads of the thigh bones. They are the only balls of bone beside the middle of
// the body, so they give the pelvis its frame: organs of the pelvis are searched
// from the middle between them.

const (
	// headBone is below the density of the spongy bone of a head, in averaged
	// cells, and above muscle.
	headBone = 115
	// marrowMm closes the spaces in bone.
	marrowMm = 4
	// The heads lie headSideLeast to headSideMost from the middle. A ball of
	// headBallMm in them is bone at least to the part leastBall.
	headSideLeast, headSideMost = 60, 115
	// crestLeast and crestMost enclose how far below the iliac crests they lie. The
	// thick bone beside the sacrum lies higher.
	crestLeast, crestMost = 90, 190
	headBallMm            = 18
	leastBall             = 0.88
	// headSearchMm is how far from there the middle may be.
	headSearchMm = 9
	// headEdgeMm is how far inside and outside its surface the ball is looked at.
	headEdgeMm = 1.5
	// headFallHU is a full fall of the values there.
	headFallHU = 160
	// levelMm is how far one head may lie above the other.
	levelMm = 35
)

// headRadii are those of adults.
var headRadii = [2]float64{18, 31}

// ball is a head of a thigh bone, in mm from the first voxel along the axes of
// the patient (grid.mmOf).
type ball struct {
	at     [3]float64
	radius float64
	// edge is by how many HU the values fall at its surface, round the part of
	// the surface where they do.
	edge, round float64
}

// hips are both heads, the left one first.
type hips [2]ball

// middle is the place between the heads.
func (h *hips) middle() (at [3]float64) {
	for axis := range at {
		at[axis] = (h[0].at[axis] + h[1].at[axis]) / 2
	}
	return at
}

// findHips looks for the heads, nil when the scan does not show both.
func (g *grid) findHips(ctx context.Context, s Series, l *landmarks) (*hips, error) {
	bone := make([]bool, len(g.values))
	for i, v := range g.values {
		bone[i] = l.body[i] && v >= headBone
	}
	bone = g.Close(bone, marrowMm)
	found := g.pairOfHeads(g.headsBySlice(l, bone, 1), g.headsBySlice(l, bone, -1))
	if found == nil {
		return nil, ctx.Err()
	}
	for i := range found {
		var from, to [3]int
		reach := headRadii[1] + headSearchMm + 2*headEdgeMm
		for axis, mm := range found[i].at {
			from[axis], to[axis] = int(g.cellAt(axis, mm-reach)), int(g.cellAt(axis, mm+reach))+1
		}
		fine, err := g.finer(ctx, s, from, to, fineMm)
		if err != nil {
			return nil, err
		}
		found[i] = fine.fitBall(found[i])
	}
	return found, nil
}

// pairOfHeads takes the two that are most like balls and at about one height.
func (g *grid) pairOfHeads(left, right []ball) *hips {
	var best *hips
	most, level := 0.0, cellsOf(levelMm, g.Size[2])
	for z, a := range left {
		for _, b := range right[max(0, z-level):min(len(right), z+level+1)] {
			if a.radius > 0 && b.radius > 0 && a.edge+b.edge > most {
				most, best = a.edge+b.edge, &hips{a, b}
			}
		}
	}
	return best
}

// headsBySlice is for every cross-section the place on a side, 1 for the left,
// that is most like the middle of a ball of bone; radius is 0 without one.
func (g *grid) headsBySlice(l *landmarks, bone []bool, side float64) []ball {
	inBall, directions := g.ballCells(headBallMm), evenDirections(ballDirections/2)
	best := make([]ball, g.NZ)
	for i, d := range g.Distances(bone, true) {
		x, y, z := g.Place(i)
		beside := side * (float64(x) - l.spineX[z]) * g.Size[0]
		if d < headBallMm*headBallMm/4 || beside < headSideLeast || beside > headSideMost || !g.belowCrest(l, z) {
			continue
		}
		if float64(g.countAround(bone, [3]int{x, y, z}, inBall)) < leastBall*float64(len(inBall)) {
			continue
		}
		b := ball{at: [3]float64{g.mmOf(0, float64(x)), g.mmOf(1, float64(y)), g.mmOf(2, float64(z))}}
		for b.radius = headRadii[0] + 2; b.radius < headRadii[1]; b.radius += 2 {
			if b.edge, b.round = g.edgeOf(&b, directions); b.edge > best[z].edge {
				best[z] = b
			}
		}
	}
	return best
}

// countAround is how many of the cells some steps away from one are in a set.
func (g *grid) countAround(set []bool, at [3]int, steps [][3]int) int {
	n := 0
	for _, c := range steps {
		if x, y, z := at[0]+c[0], at[1]+c[1], at[2]+c[2]; g.holds(x, y, z) && set[g.Index(x, y, z)] {
			n++
		}
	}
	return n
}

// belowCrest reports whether a cross-section is as far below the iliac crests as
// the heads. A scan without crests, their lowest part at least, has no heads that
// can be trusted: an organ full of contrast agent looks like one.
func (g *grid) belowCrest(l *landmarks, z int) bool {
	below := float64(l.pelvisTop-z) * g.Size[2]
	return l.pelvisTop == g.NZ-1 || l.pelvisTop >= 0 && below >= crestLeast && below <= crestMost
}

func (g *grid) holds(x, y, z int) bool {
	return x >= 0 && y >= 0 && z >= 0 && x < g.NX && y < g.NY && z < g.NZ
}

// ballCells are the steps to the cells of a ball around one.
func (g *grid) ballCells(mm float64) [][3]int {
	var out [][3]int
	nx, ny, nz := cellsOf(mm, g.Size[0]), cellsOf(mm, g.Size[1]), cellsOf(mm, g.Size[2])
	for z := -nz; z <= nz; z++ {
		for y := -ny; y <= ny; y++ {
			for x := -nx; x <= nx; x++ {
				if math.Hypot(math.Hypot(float64(x)*g.Size[0], float64(y)*g.Size[1]), float64(z)*g.Size[2]) <= mm {
					out = append(out, [3]int{x, y, z})
				}
			}
		}
	}
	return out
}

// fitBall moves a ball to where the values fall most at its surface.
func (g *grid) fitBall(best ball) ball {
	directions := evenDirections(ballDirections)
	best.edge = 0
	for step := headSearchMm / 3.0; step >= 0.5; step /= 2 {
		from := best
		for i := range 7 * 7 * 7 {
			b := from
			for axis, n := range [3]int{i % 7, i / 7 % 7, i / 49} {
				b.at[axis] += float64(n-3) * step
			}
			for b.radius = headRadii[0]; b.radius <= headRadii[1]; b.radius += 0.5 {
				if b.edge, b.round = g.edgeOf(&b, directions); b.edge > best.edge {
					best = b
				}
			}
		}
	}
	return best
}

const ballDirections = 150

// edgeOf is the mean fall of the values at the surface of a ball, and the part of
// the surface where they fall.
func (g *grid) edgeOf(b *ball, directions [][3]float64) (edge, round float64) {
	for _, d := range directions {
		fall := g.valueAlong(b, d, b.radius-headEdgeMm) - g.valueAlong(b, d, b.radius+headEdgeMm)
		edge += min(max(fall, 0), headFallHU)
		if fall > headFallHU/4 {
			round++
		}
	}
	n := float64(len(directions))
	return edge / n, round / n
}

func (g *grid) valueAlong(b *ball, d [3]float64, mm float64) float64 {
	return g.valueAt(g.cellAt(0, b.at[0]+d[0]*mm), g.cellAt(1, b.at[1]+d[1]*mm), g.cellAt(2, b.at[2]+d[2]*mm))
}

// valueAt interpolates between the cells; outside the grid is air.
func (g *grid) valueAt(x, y, z float64) float64 {
	x0, y0, z0 := math.Floor(x), math.Floor(y), math.Floor(z)
	sum := 0.0
	for corner := range 8 {
		dx, dy, dz := corner&1, corner>>1&1, corner>>2
		cx, cy, cz := int(x0)+dx, int(y0)+dy, int(z0)+dz
		v := float64(airValue)
		if cx >= 0 && cy >= 0 && cz >= 0 && cx < g.NX && cy < g.NY && cz < g.NZ {
			v = float64(g.values[g.Index(cx, cy, cz)])
		}
		sum += v * share(x-x0, dx) * share(y-y0, dy) * share(z-z0, dz)
	}
	return sum
}

func share(rest float64, upper int) float64 {
	if upper == 1 {
		return rest
	}
	return 1 - rest
}

// evenDirections are directions spread evenly over a sphere.
func evenDirections(count int) [][3]float64 {
	out := make([][3]float64, count)
	turn := math.Pi * (3 - math.Sqrt(5))
	for i := range out {
		z := 1 - (2*float64(i)+1)/float64(count)
		r, a := math.Sqrt(1-z*z), turn*float64(i)
		out[i] = [3]float64{r * math.Cos(a), r * math.Sin(a), z}
	}
	return out
}

// Head is the ball fitted to the head of a thigh bone.
type Head struct {
	Centre   segment.Point
	RadiusMm float64
}

// FemoralHeads fits a ball to the head of both thigh bones, the left one first.
// It searches no organ. The error is a *Refusal when the scan does not show both.
func (f *Finder) FemoralHeads(ctx context.Context) ([2]Head, error) {
	h, err := f.findHips(ctx)
	if err != nil {
		return [2]Head{}, err
	}
	var out [2]Head
	for side, b := range h {
		out[side] = Head{f.grid.point(b.at), b.radius}
	}
	return out, nil
}

// Limits of what counts as a head.
var (
	edgeLimits = limits{25, 60, headFallHU, headFallHU + 1}
	// radiusLimits are for the difference between the heads in mm.
	radiusLimits = limits{-1, 0, 2, 6}
)

// heads finds the heads of the thigh bones, as the balls fitted to them.
func (f *Finder) heads(ctx context.Context) (map[Organ]*part, error) {
	h, err := f.findHips(ctx)
	if err != nil {
		return nil, err
	}
	out := map[Organ]*part{}
	for side, organ := range []Organ{LeftFemoralHead, RightFemoralHead} {
		b := &h[side]
		p := &part{grid: &grid{Grid: f.grid.Grid, source: f.grid.source}, ball: b, min: boneMin, max: math.MaxInt16, confidence: 1,
			volumeMl: 4 * math.Pi / 3 * b.radius * b.radius * b.radius / 1000}
		p.cutOff = f.grid.mmOf(2, 0) > b.at[2]-b.radius
		p.judge("edge", edgeLimits.score(b.edge), "The density falls by %.0f HU on average at the surface of a ball with a radius of %.1f mm.", b.edge, b.radius)
		p.judge(symmetryCheck, radiusLimits.score(math.Abs(h[0].radius-h[1].radius)), "The radius is %.1f mm on the left and %.1f mm on the right.", h[0].radius, h[1].radius)
		out[organ] = p
	}
	return out, nil
}

// point is the place in voxels of one in mm (grid.mmOf), the inverse of voxelMm.
func (g *grid) point(at [3]float64) segment.Point {
	var index [3]float64
	m := &g.source
	for patient, axis := range m.axis {
		index[axis] = at[patient]/g.voxelSize(patient) - 0.5
		if m.reversed[patient] {
			index[axis] = float64(m.dims[axis]-1) - index[axis]
		}
	}
	return segment.Point{Slice: index[0], Row: index[1], Column: index[2]}
}

// ballVoxels are the voxels of a ball.
func (g *grid) ballVoxels(dims segment.Dims, b *ball) *segment.Mask {
	// away is for every index along an axis of the series the square of how far it
	// is from the middle in mm.
	var away [3][]float64
	middle := g.point(b.at)
	for patient, axis := range g.source.axis {
		voxel := g.voxelSize(patient)
		away[axis] = make([]float64, g.source.dims[axis])
		for i := range away[axis] {
			d := (float64(i) - [3]float64{middle.Slice, middle.Row, middle.Column}[axis]) * voxel
			away[axis][i] = d * d
		}
	}
	mask, _ := segment.NewMask(dims) // the dimensions are those of the grid
	for slice, a := range away[0] {
		for row, b2 := range away[1] {
			if start, end := spanWithin(away[2], a+b2, b.radius*b.radius); start >= 0 {
				mask.Add(slice, segment.Run{Row: row, Start: start, End: end})
			}
		}
	}
	return mask
}

// spanWithin is from the first to after the last value that is at most most
// together with sum; start is -1 without any.
func spanWithin(values []float64, sum, most float64) (start, end int) {
	start, end = -1, -1
	for i, v := range values {
		if sum+v > most {
			continue
		}
		if start < 0 {
			start = i
		}
		end = i + 1
	}
	return start, end
}
