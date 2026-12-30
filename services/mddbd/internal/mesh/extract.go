package mesh

import (
	"context"
	"math"
)

// minCrossing keeps vertices off the grid samples, as a fraction of the
// distance between two samples. A vertex on a sample would coincide with those
// of the neighbouring edges and give triangles without area.
const minCrossing = 0.02

// abandonFactor ends a pass once its triangles exceed the limit so far that the
// exact number no longer matters: coarsen grows by at most 2, and the count
// goes with the square.
const abandonFactor = 4

// extraction is one pass of marching cubes over the volume.
type extraction struct {
	geometry *Geometry
	stack    stack
	sampler  sampler
	xs, ys   []float64
	flip     bool
	limit    int

	below, above *layer
	// zVertices holds the vertices between the two layers, like
	// layer.xVertices.
	zVertices []uint32

	resolution resolution
	triangles  int
	open       bool
	mesh       Mesh
}

func newExtraction(volume Volume, opts Options, res resolution, raw []int16) *extraction {
	g := &volume.Geometry
	xs := planeAxis(opts.Box.Cols, res.inPlane, g.ColSpacing)
	ys := planeAxis(opts.Box.Rows, res.inPlane, g.RowSpacing)
	size := len(xs) * len(ys)
	return &extraction{
		geometry: g,
		stack:    planStack(g, opts, res.slices),
		sampler: sampler{
			reader: volume.Slices, cols: g.Cols, box: opts.Box, block: res.inPlane, width: len(xs), raw: raw,
			min: int16(opts.Min), max: int16(opts.Max), // #nosec G115 -- Options.normalise bounds both
			// Source values are integers: half a step beyond the interval
			// includes its ends and never falls on a sample.
			lower: float32(opts.Min) - 0.5, upper: float32(opts.Max) + 0.5,
		},
		xs: xs, ys: ys,
		flip:       g.leftHanded(),
		limit:      opts.MaxTriangles,
		below:      newLayer(size),
		above:      newLayer(size),
		zVertices:  make([]uint32, size),
		resolution: res,
	}
}

func (e *extraction) overLimit() bool { return e.triangles > e.limit }

func (e *extraction) run(ctx context.Context) error {
	for _, plan := range e.stack.layers {
		e.below, e.above = e.above, e.below
		if err := e.sampler.load(ctx, e.above, plan, e.stack.thickness); err != nil {
			return err
		}
		if !plan.begins {
			e.march()
		}
		if e.triangles >= abandonFactor*e.limit {
			return nil
		}
	}
	return nil
}

// march places the surface between the layers below and above.
func (e *extraction) march() {
	if !e.below.hasInside && !e.above.hasInside {
		return
	}
	clear(e.zVertices)
	width := len(e.xs)
	for y := range len(e.ys) - 1 {
		left := e.cornerColumn(y * width)
		for x := range width - 1 {
			at := y*width + x
			right := e.cornerColumn(at + 1)
			cubeCase := left | right<<1
			left = right
			if triangles := caseTable[cubeCase]; len(triangles) > 0 {
				e.emit(x, y, triangles)
			}
		}
	}
}

// cornerColumn collects the four corners of a cube that share the grid column
// at, as the case bits of x = 0.
func (e *extraction) cornerColumn(at int) uint8 {
	next := at + len(e.xs)
	return e.below.inside[at] | e.below.inside[next]<<2 | e.above.inside[at]<<4 | e.above.inside[next]<<6
}

// emit adds the triangles of one cube. Beyond the limit it only counts, which
// tells the next pass how much coarser to sample.
func (e *extraction) emit(x, y int, edges []uint8) {
	e.triangles += len(edges) / 3
	if e.overLimit() {
		e.mesh = Mesh{}
		return
	}
	for i := 0; i < len(edges); i += 3 {
		a, b, c := e.vertex(x, y, edges[i]), e.vertex(x, y, edges[i+1]), e.vertex(x, y, edges[i+2])
		if e.flip {
			b, c = c, b
		}
		e.mesh.Indices = append(e.mesh.Indices, a, b, c)
	}
}

// vertex returns the index of the vertex on a cube edge, placing it on first
// use. Neighbouring cubes find the same entry, which welds the surface.
func (e *extraction) vertex(x, y int, edge uint8) uint32 {
	axis, base := edgeTable[edge].axis, edgeTable[edge].base
	x += base & 1
	y += base >> 1 & 1
	at := y*len(e.xs) + x
	from := e.below
	if base>>2 == 1 {
		from = e.above
	}
	entries := [3][]uint32{from.xVertices, from.yVertices, e.zVertices}[axis]
	if entries[at] == 0 {
		e.place(x, y, axis, from)
		entries[at] = uint32(len(e.mesh.Positions) / 3) // #nosec G115 -- at most three vertices per triangle, and MaxMaxTriangles bounds those
	}
	return entries[at] - 1
}

// place appends the vertex on the grid edge that starts at (x, y) of layer from
// and follows axis.
func (e *extraction) place(x, y, axis int, from *layer) {
	at := y*len(e.xs) + x
	start := Vec3{e.xs[x], e.ys[y], from.plan.z}
	end := start
	var t float64
	switch axis {
	case 0:
		end[0] = e.xs[x+1]
		t = e.crossing(from.values[at], from.values[at+1])
	case 1:
		end[1] = e.ys[y+1]
		t = e.crossing(from.values[at], from.values[at+len(e.xs)])
	default:
		end[2] = e.above.plan.z
		t = e.crossingBetweenLayers(at)
	}
	for i := range start {
		start[i] += t * (end[i] - start[i])
	}
	for _, coordinate := range e.geometry.world(start[0], start[1], start[2]) {
		e.mesh.Positions = append(e.mesh.Positions, float32(coordinate))
	}
}

// crossingBetweenLayers is crossing along the slice normal, where the virtual
// samples are whole layers.
func (e *extraction) crossingBetweenLayers(at int) float64 {
	for _, plan := range []layerPlan{e.below.plan, e.above.plan} {
		if !plan.isVirtual() {
			continue
		}
		if plan.gap != noGap {
			e.stack.gaps[plan.gap].Cut = true
		}
		e.open = true
		return 0.5
	}
	return e.crossing(e.below.values[at], e.above.values[at])
}

// crossing returns where, as a fraction of the way from a to b, the value
// leaves the interval. One of the two lies inside. Interpolating the value up
// to the bound that is crossed is exact for a linear change even when the
// inside sample is close to the other bound.
func (e *extraction) crossing(a, b float32) float64 {
	if a == outsideValue || b == outsideValue {
		e.open = true
		return 0.5
	}
	bound := e.sampler.upper
	if min(a, b) <= e.sampler.lower {
		bound = e.sampler.lower
	}
	t := float64(bound-a) / float64(b-a)
	return math.Max(minCrossing, math.Min(1-minCrossing, t))
}

// finish measures the surface and completes the mesh.
func (e *extraction) finish() (Mesh, Report) {
	area, volume := e.mesh.measure()
	voxelArea := e.geometry.RowSpacing * e.geometry.ColSpacing
	return e.mesh, Report{
		Triangles:      e.triangles,
		Vertices:       len(e.mesh.Positions) / 3,
		SlicesUsed:     e.sampler.slicesRead,
		InPlaneFactor:  e.resolution.inPlane,
		SliceFactor:    e.resolution.slices,
		MeshVolumeMm3:  volume,
		Voxels:         e.sampler.voxels,
		VoxelVolumeMm3: e.sampler.weightedVoxels * voxelArea,
		AreaMm2:        area,
		Open:           e.open,
		Gaps:           e.stack.gaps,
	}
}
