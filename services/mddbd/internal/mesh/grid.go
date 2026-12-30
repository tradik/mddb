package mesh

import (
	"math"
	"slices"
)

const noGap = -1

// resolution is the number of source samples averaged into one grid sample.
type resolution struct {
	inPlane int
	slices  int
}

func firstResolution(opts Options) resolution {
	side := max(opts.Box.Rows.size(), opts.Box.Cols.size())
	return resolution{inPlane: blockCount(side, opts.MaxInPlane), slices: 1}
}

// coarsen picks the next resolution after a pass that found the given number of
// triangles. The count falls with the square of the sample distance, but
// averaging also removes noise and with it many triangles, so one step never
// more than doubles the blocks: a direct jump would lose detail for nothing.
// Slices are averaged too once the samples in the plane are further apart than
// the slices. It reports false when nothing is left to coarsen.
//
// Coarser sampling was chosen over clustering the vertices of the finished mesh
// because it keeps the surface closed and its enclosed volume meaningful.
func (r resolution) coarsen(g *Geometry, opts Options, triangles int) (resolution, bool) {
	side := max(opts.Box.Rows.size(), opts.Box.Cols.size())
	count := opts.Box.Slices.size()
	if r.inPlane >= side && r.slices >= count {
		return r, false
	}
	growth := min(2, math.Sqrt(float64(triangles)/float64(opts.MaxTriangles)))
	next := resolution{inPlane: min(side, max(r.inPlane+1, int(math.Ceil(growth*float64(r.inPlane)))))}
	sampleDistance := float64(next.inPlane) * min(g.RowSpacing, g.ColSpacing)
	next.slices = max(r.slices, int(sampleDistance/g.medianDistance()))
	if next.inPlane == r.inPlane {
		next.slices = max(next.slices, 2*r.slices)
	}
	next.slices = min(next.slices, count)
	return next, true
}

func (r Range) size() int { return r.End - r.Start }

func blockCount(size, block int) int { return (size + block - 1) / block }

// planeAxis returns the place, in mm, of the grid samples of a row or a column,
// with one virtual sample before and after them. The virtual samples mirror
// their neighbour at the outer face of the last voxel, so the middle between
// both lies on that face.
func planeAxis(r Range, block int, spacing float64) []float64 {
	count := blockCount(r.size(), block)
	axis := make([]float64, 0, count+2)
	axis = append(axis, 0)
	for start := r.Start; start < r.End; start += block {
		last := min(start+block, r.End) - 1
		axis = append(axis, float64(start+last)/2*spacing)
	}
	low, high := (float64(r.Start)-0.5)*spacing, (float64(r.End)-0.5)*spacing
	axis[0] = 2*low - axis[1]
	return append(axis, 2*high-axis[count])
}

// layerPlan is one layer of the grid: the average of the source slices
// first..end-1, or a virtual layer outside the region when there are none.
type layerPlan struct {
	first, end int
	z          float64
	// begins is true for the first layer of a part: nothing connects it to the
	// layer before.
	begins bool
	// gap is the index of the gap a virtual layer borders on, or noGap.
	gap int
}

func (p layerPlan) isVirtual() bool { return p.first == p.end }

// stack is the order of layers through the selected slices.
type stack struct {
	layers []layerPlan
	gaps   []Gap
	// thickness is the share of the stack each selected slice stands for, in
	// mm, indexed from the start of the range.
	thickness []float64
}

// medianDistance is the typical distance between neighbouring slices. It uses
// the whole volume, so a small box does not change what counts as a gap.
func (g *Geometry) medianDistance() float64 {
	distances := make([]float64, 0, maxSlices)
	for i := 1; i < len(g.Positions); i++ {
		distances = append(distances, math.Abs(g.Positions[i]-g.Positions[i-1]))
	}
	slices.Sort(distances)
	return distances[len(distances)/2]
}

// planStack splits the selected slices into parts at every gap and groups the
// slices of each part into layers.
func planStack(g *Geometry, opts Options, block int) stack {
	r := opts.Box.Slices
	median := g.medianDistance()
	s := stack{thickness: make([]float64, 0, maxSlices)}
	gapBefore := noGap
	for first := r.Start; first < r.End; {
		end := first + 1
		for end < r.End && g.distance(end) <= opts.GapTolerance*median {
			end++
		}
		gapAfter := noGap
		if end < r.End {
			gapAfter = len(s.gaps)
			s.gaps = append(s.gaps, Gap{AfterSlice: end - 1, DistanceMm: g.distance(end)})
		}
		s.addPart(g, part{slices: Range{first, end}, gapBefore: gapBefore, gapAfter: gapAfter, median: median}, block)
		first, gapBefore = end, gapAfter
	}
	return s
}

// distance is the distance between a slice and the one before it.
func (g *Geometry) distance(index int) float64 {
	return math.Abs(g.Positions[index] - g.Positions[index-1])
}

// part is a run of slices without a gap.
type part struct {
	slices              Range
	gapBefore, gapAfter int
	median              float64
}

func (s *stack) addPart(g *Geometry, p part, block int) {
	halfVoxel := g.stackDirection() * p.median / 2
	low := g.Positions[p.slices.Start] - g.Positions[0] - halfVoxel
	high := g.Positions[p.slices.End-1] - g.Positions[0] + halfVoxel

	opening := len(s.layers)
	s.layers = append(s.layers, layerPlan{begins: true, gap: p.gapBefore})
	for first := p.slices.Start; first < p.slices.End; first += block {
		end := min(first+block, p.slices.End)
		s.layers = append(s.layers, layerPlan{first: first, end: end, z: g.meanPosition(first, end), gap: noGap})
	}
	s.layers[opening].z = 2*low - s.layers[opening+1].z
	closing := layerPlan{z: 2*high - s.layers[len(s.layers)-1].z, gap: p.gapAfter}
	s.layers = append(s.layers, closing)

	for i := p.slices.Start; i < p.slices.End; i++ {
		before, after := p.median, p.median
		if i > p.slices.Start {
			before = g.distance(i)
		}
		if i < p.slices.End-1 {
			after = g.distance(i + 1)
		}
		s.thickness = append(s.thickness, (before+after)/2)
	}
}

// meanPosition is the place of an averaged layer relative to slice 0.
func (g *Geometry) meanPosition(first, end int) float64 {
	sum := 0.0
	for _, position := range g.Positions[first:end] {
		sum += position - g.Positions[0]
	}
	return sum / float64(end-first)
}
