package mesh

import (
	"context"
	"fmt"
	"math"
)

// outsideValue marks a virtual sample. It lies above every interval.
const outsideValue = math.MaxFloat32

// layer is one plane of the grid with the vertices already placed on its edges.
// Vertex entries are the vertex index plus one, 0 where there is none yet.
type layer struct {
	plan      layerPlan
	values    []float32
	inside    []uint8
	hasInside bool
	xVertices []uint32
	yVertices []uint32
}

func newLayer(size int) *layer {
	return &layer{
		values:    make([]float32, size),
		inside:    make([]uint8, size),
		xVertices: make([]uint32, size),
		yVertices: make([]uint32, size),
	}
}

// sampler reads source slices into layers and counts the voxels in the
// interval on the way.
type sampler struct {
	reader   SliceReader
	cols     int
	box      Box
	block    int
	width    int // samples per grid row, virtual ones included
	min, max int16
	lower    float32
	upper    float32
	raw      []int16

	voxels int64
	// weightedVoxels is the voxel count with each voxel weighted by the
	// thickness of its slice.
	weightedVoxels float64
	slicesRead     int
}

// load fills l according to plan.
func (s *sampler) load(ctx context.Context, l *layer, plan layerPlan, thickness []float64) error {
	l.plan = plan
	l.hasInside = false
	clear(l.xVertices)
	clear(l.yVertices)
	clear(l.inside)
	if plan.isVirtual() {
		return nil
	}
	clear(l.values)
	for index := plan.first; index < plan.end; index++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.reader.ReadSlice(ctx, index, s.raw); err != nil {
			return fmt.Errorf("mesh: read slice %d: %w", index, err)
		}
		found := s.add(l.values)
		s.voxels += found
		s.weightedVoxels += float64(found) * thickness[index-s.box.Slices.Start]
		s.slicesRead++
	}
	s.classify(l)
	return nil
}

// add sums the blocks of the current source slice into values and returns the
// number of its voxels in the interval.
func (s *sampler) add(values []float32) int64 {
	var found int64
	rows, cols := s.box.Rows, s.box.Cols
	for row := rows.Start; row < rows.End; row++ {
		source := s.raw[row*s.cols+cols.Start : row*s.cols+cols.End]
		target := values[((row-rows.Start)/s.block+1)*s.width+1:]
		for sample := 0; len(source) > 0; sample++ {
			size := min(s.block, len(source))
			var sum int64
			for _, value := range source[:size] {
				sum += int64(value)
				if value >= s.min && value <= s.max {
					found++
				}
			}
			target[sample] += float32(sum)
			source = source[size:]
		}
	}
	return found
}

// classify turns the sums into means, marks the samples in the interval and
// surrounds the layer with virtual samples.
func (s *sampler) classify(l *layer) {
	height := len(l.values) / s.width
	depth := l.plan.end - l.plan.first
	for y := range height {
		blockRows := s.blockSize(s.box.Rows, y)
		for x := range s.width {
			at := y*s.width + x
			voxels := depth * blockRows * s.blockSize(s.box.Cols, x)
			if voxels == 0 {
				l.values[at] = outsideValue
				continue
			}
			value := l.values[at] / float32(voxels)
			l.values[at] = value
			if value > s.lower && value < s.upper {
				l.inside[at] = 1
				l.hasInside = true
			}
		}
	}
}

// blockSize is the number of source samples along r behind the grid sample at
// index, 0 for a virtual one.
func (s *sampler) blockSize(r Range, index int) int {
	start := (index - 1) * s.block
	if index == 0 {
		return 0
	}
	return max(0, min(s.block, r.size()-start))
}
