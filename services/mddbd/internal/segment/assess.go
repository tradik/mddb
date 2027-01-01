package segment

import (
	"context"
	"math"
	"slices"

	"mddb/internal/stats"
)

const (
	// BlockMm is about the side of the blocks whose averages are taken as
	// independent of each other.
	BlockMm = 8
	// EdgeStepHU is how far the range of values is widened and narrowed to see
	// how much the outline depends on it.
	EdgeStepHU = 10
)

// Assessment is what the voxels of a mask say about the errors of its volume
// and its mean.
type Assessment struct {
	// Voxels and SurfaceVoxels are those of the mask, and those with a neighbour
	// outside it.
	Voxels, SurfaceVoxels int64
	// Lost are the voxels at the surface that a range narrower by EdgeStepHU
	// leaves out, Gained those next to it that a wider one takes in. Both are 0
	// for a mask without a range.
	Lost, Gained Layer
	// Blocks are the averages of the blocks at least half of which is in the
	// mask.
	Blocks []float64
	// NoiseHU is the median standard deviation within the blocks that lie in the
	// mask as a whole, NoiseBlocks their number. Fine structure of the tissue
	// counts as noise.
	NoiseHU     float64
	NoiseBlocks int

	// mean and sd are those of all voxels, independent about how many of them
	// have a noise of their own.
	mean, sd, independent float64
}

// IndependentMm3 is about the volume over which the noise of a scan is the
// same.
const IndependentMm3 = 8

// Layer is a set of voxels at the surface.
type Layer struct {
	Voxels int64
	Sum    float64
}

func (l *Layer) add(v int16) { l.Voxels, l.Sum = l.Voxels+1, l.Sum+float64(v) }

// Edge is the range of values a mask was grown over.
type Edge struct{ Min, Max int }

// Assess reads the slices of the mask and the ones next to it. edge is nil for
// a mask that was not grown by value.
func Assess(ctx context.Context, mask *Mask, reader SliceReader, spacing Spacing, edge *Edge) (*Assessment, error) {
	a := &assessor{mask: mask, edge: edge, blocks: map[[3]int]*blockSum{}, values: make([]int16, mask.rows*mask.columns), shell: mask.newPlane()}
	a.full = 1
	for i, mm := range [3]float64{spacing.Slice, spacing.Row, spacing.Column} {
		a.side[i] = max(1, int(math.Round(BlockMm/mm)))
		a.full *= int64(a.side[i])
	}
	for slice := range mask.planes {
		below, here, above := mask.at(slice-1).orNil(), mask.at(slice).orNil(), mask.at(slice+1).orNil()
		if here == nil && (edge == nil || below == nil && above == nil) {
			continue
		}
		if err := readSlice(ctx, reader, slice, a.values); err != nil {
			return nil, err
		}
		a.slice(slice, below, here, above)
	}
	a.finish(spacing.Slice * spacing.Row * spacing.Column)
	return &a.out, nil
}

// slice takes up the values of one slice; here is its part of the mask, below and above
// are those of the slices next to it.
func (a *assessor) slice(slice int, below, here, above plane) {
	if here != nil {
		a.inside(slice, here)
		for i, word := range here {
			a.shell[i] = word &^ a.mask.interior(below, here, above, i)
		}
		a.out.SurfaceVoxels += a.shell.count()
		a.surface(true)
	}
	if a.edge != nil {
		a.mask.dilateInto(a.shell, below, here, above)
		for i := range here {
			a.shell[i] &^= here[i]
		}
		a.surface(false)
	}
}

type blockSum struct {
	n            int64
	sum, squares float64
}

type assessor struct {
	mask   *Mask
	edge   *Edge
	side   [3]int
	full   int64
	blocks map[[3]int]*blockSum
	values []int16
	shell  plane
	runs   []Run
	out    Assessment
}

// eachIn visits the voxels of a plane.
func (a *assessor) eachIn(p plane, use func(row, column int, v int16)) {
	for row := range a.mask.rows {
		a.runs = a.mask.appendRuns(a.runs[:0], p, row)
		for _, run := range a.runs {
			for column := run.Start; column < run.End; column++ {
				use(row, column, a.values[row*a.mask.columns+column])
			}
		}
	}
}

func (a *assessor) inside(slice int, p plane) {
	var b *blockSum
	var last [3]int
	a.eachIn(p, func(row, column int, v int16) {
		if at := [3]int{slice / a.side[0], row / a.side[1], column / a.side[2]}; b == nil || at != last {
			if b = a.blocks[at]; b == nil {
				b = &blockSum{}
				a.blocks[at] = b
			}
			last = at
		}
		value := float64(v)
		b.n, b.sum, b.squares = b.n+1, b.sum+value, b.squares+value*value
	})
}

// surface counts the voxels of the shell that another range would treat
// otherwise.
func (a *assessor) surface(inside bool) {
	if a.edge == nil {
		return
	}
	a.eachIn(a.shell, func(_, _ int, v int16) {
		low, high := int(v)-a.edge.Min, a.edge.Max-int(v)
		switch nearest := min(low, high); {
		case inside && nearest < EdgeStepHU:
			a.out.Lost.add(v)
		case !inside && nearest < 0 && nearest >= -EdgeStepHU:
			a.out.Gained.add(v)
		}
	})
}

func (a *assessor) finish(voxelMm3 float64) {
	var spreads []float64
	var sum, squares float64
	for _, b := range a.blocks {
		mean := b.sum / float64(b.n)
		a.out.Voxels, sum, squares = a.out.Voxels+b.n, sum+b.sum, squares+b.squares
		if 2*b.n >= a.full {
			a.out.Blocks = append(a.out.Blocks, mean)
		}
		if b.n == a.full {
			spreads = append(spreads, math.Sqrt(max(0, b.squares/float64(b.n)-mean*mean)))
		}
	}
	slices.Sort(a.out.Blocks) // a map has no order, and sums depend on it
	n := float64(max(1, a.out.Voxels))
	a.out.mean = sum / n
	a.out.sd = math.Sqrt(max(0, squares/n-a.out.mean*a.out.mean))
	a.out.independent = n * voxelMm3 / IndependentMm3
	if a.out.NoiseBlocks = len(spreads); len(spreads) > 0 {
		slices.Sort(spreads)
		a.out.NoiseHU = stats.Rounded(spreads[len(spreads)/2], 1)
	}
}

// Noise is NoiseHU, nil when no block lies in the mask as a whole.
func (a *Assessment) Noise() *float64 {
	if a.NoiseBlocks == 0 {
		return nil
	}
	return &a.NoiseHU
}

// VolumeError is the error of the volume in units of the given size of a voxel:
// the surface half a voxel off, and half of what the range of values changes.
func (a *Assessment) VolumeError(voxel float64, digits int) *stats.Uncertainty {
	return stats.Combine(digits, stats.Term{Source: stats.SourceVoxel, PlusMinus: float64(a.SurfaceVoxels) / 2 * voxel},
		stats.Term{Source: stats.SourceThreshold, PlusMinus: float64(a.Lost.Voxels+a.Gained.Voxels) / 2 * voxel})
}

// NoiseError is the part of the error of the mean that comes from the noise,
// half of a 95 % confidence interval, and how many blocks it was taken from.
func (a *Assessment) NoiseError() (half float64, blocks int) {
	if half, ok := stats.MeanError(a.Blocks); ok {
		return half, len(a.Blocks)
	}
	return SmallMeanError(a.sd, a.independent), 0 // too small for blocks
}

// SmallMeanError is that of a mean of values with a standard deviation over a
// volume that holds so many independent ones, at least one.
func SmallMeanError(sd, independent float64) float64 { return 2 * sd / math.Sqrt(max(1, independent)) }

// MeanError is the error of the mean value.
func (a *Assessment) MeanError() *stats.Uncertainty {
	n, sum := float64(a.Voxels), a.mean*float64(a.Voxels)
	moved := 0.0
	if rest := n - float64(a.Lost.Voxels); rest > 0 {
		moved = math.Abs((sum-a.Lost.Sum)/rest - (sum+a.Gained.Sum)/(n+float64(a.Gained.Voxels)))
	}
	noise, _ := a.NoiseError()
	return stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: noise},
		stats.Term{Source: stats.SourceThreshold, PlusMinus: moved / 2})
}
