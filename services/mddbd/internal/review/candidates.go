package review

import (
	"cmp"
	"context"
	"math"
	"slices"

	"mddb/internal/register"
	"mddb/internal/stats"
)

// Candidate is a connected part of a structure whose density differs from the
// rest of it.
type Candidate struct {
	Focus

	// Direction is lower or higher.
	Direction string
	VolumeMl  float64
	MeanHU    float64
	// DifferenceHU is MeanHU less the median of the structure, Z the same in
	// robust standard deviations of its averaged values.
	DifferenceHU, Z float64
	// Measured describes the voxels of the part; the errors are those of VolumeMl
	// and MeanHU.
	Measured               Measured
	VolumeError, MeanError *stats.Uncertainty
}

// The directions of a candidate.
const (
	Lower  = "lower"
	Higher = "higher"
)

const (
	// rimMm is how far from the border of the structure a cell must lie: closer
	// ones contain a part of what is beside it.
	rimMm = 3.5
	// leastSD is the least robust standard deviation in HU that is reckoned
	// with, so that a very even structure is not full of candidates.
	leastSD = 4
)

// Candidates looks for parts of at least minMl whose averaged values lie minZ
// robust standard deviations from the median or more. Values are averaged over
// a cube of about 6 mm.
func (s *Structure) Candidates(ctx context.Context, minZ, minMl float64) ([]Candidate, error) {
	// The hollow of a kidney is no part of it; the holes of another structure
	// are what a person would want to look at.
	area := s.inside
	if s.kind != Kidney {
		area = s.solid
	}
	means, err := s.cellMeans(ctx)
	if err != nil {
		return nil, err
	}
	core := make([]bool, len(area))
	for i, d := range s.grid.Distances(area, true) {
		if core[i] = area[i] && float64(d) > rimMm*rimMm; core[i] {
			means[i] = s.around(means, area, i)
		}
	}
	known := histogramOf(means, core)
	if known.Count() == 0 {
		return nil, ctx.Err()
	}
	usual := known.Density()
	o := outliers{means: means, core: core, median: usual.Median, sd: max(leastSD, usual.RobustSD), minZ: minZ}
	var found []Candidate
	for direction, sign := range map[string]float64{Lower: -1, Higher: 1} {
		for _, part := range s.grid.Components(o.cells(sign), 1) {
			c := Candidate{Direction: direction, VolumeMl: float64(len(part)) * s.grid.CellVolume() / 1000}
			if c.VolumeMl < minMl {
				continue
			}
			s.describeCandidate(&c, part, &o, sign)
			found = append(found, c)
		}
	}
	slices.SortFunc(found, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.VolumeMl, a.VolumeMl), slices.Compare(a.CentreMm[:], b.CentreMm[:]))
	})
	return found, ctx.Err()
}

// histogramOf has the means of the cells of a set.
func histogramOf(means []float64, set []bool) stats.Histogram {
	var h stats.Histogram
	for i, in := range set {
		if in {
			h.Add(int16(math.Round(means[i]))) // #nosec G115 -- a mean of int16 values
		}
	}
	return h
}

// outliers says which cells of core lie off the median. A sign of -1 stands for lower
// means, 1 for higher ones.
type outliers struct {
	means            []float64
	core             []bool
	median, sd, minZ float64
}

// cells marks those at least minZ standard deviations off.
func (o *outliers) cells(sign float64) []bool {
	off := make([]bool, len(o.core))
	for i, in := range o.core {
		off[i] = in && sign*(o.means[i]-o.median) >= o.minZ*o.sd
	}
	return off
}

// describeCandidate fills in all but the direction of a part, whose VolumeMl is not
// rounded yet.
func (s *Structure) describeCandidate(c *Candidate, part []int32, o *outliers, sign float64) {
	voxels := s.voxels(part)
	c.Focus, c.Measured = s.focus(voxels), s.measured(voxels, math.Inf(1))
	c.VolumeError = s.cellsError(part, func(i int) bool { return sign*(o.means[i]-o.median) < (1+edgeStep)*o.minZ*o.sd })
	c.MeanError = c.Measured.Density.MeanUncertainty()
	for _, i := range part {
		c.MeanHU += o.means[i] / float64(len(part))
	}
	c.DifferenceHU = stats.Rounded(c.MeanHU-o.median, 1)
	c.Z = stats.Rounded(c.DifferenceHU/o.sd, 1)
	c.MeanHU, c.VolumeMl = stats.Rounded(c.MeanHU, 1), stats.Rounded(c.VolumeMl, 2)
}

// cellsError is the error of the volume of a set of cells in ml: its surface
// one cell off, for the values are averaged over the cells next to each, and half
// of the cells that a limit higher by edgeStep leaves out.
func (s *Structure) cellsError(part []int32, lost func(int) bool) *stats.Uncertainty {
	cell, n := s.grid.CellVolume()/1000, 0
	for _, i := range part {
		if lost(int(i)) {
			n++
		}
	}
	return stats.Combine(2, stats.Term{Source: stats.SourceVoxel, PlusMinus: float64(surfaceOf(&s.grid, part)) * cell},
		stats.Term{Source: stats.SourceThreshold, PlusMinus: float64(n) / 2 * cell})
}

// cellMeans averages the values of every cell; of one that is in the structure
// only those of the mask, so that what lies beside it does not count.
func (s *Structure) cellMeans(ctx context.Context) ([]float64, error) {
	sums, counts := make([]float64, s.grid.Count()), make([]float64, s.grid.Count())
	marked := make([]bool, len(s.part.Values))
	for at := s.part.Box.Slices.Start; at < s.part.Box.Slices.End; at++ {
		for _, run := range s.mask.Slice(at) {
			for column := run.Start; column < run.End; column++ {
				marked[s.part.Index(at, run.Row, column)] = true
			}
		}
	}
	for i, v := range s.part.Values {
		if i%(1<<16) == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		cell := s.cell(i)
		if s.inside[cell] && !marked[i] {
			continue
		}
		sums[cell] += float64(max(v, register.Outside))
		counts[cell]++
	}
	for i := range sums {
		sums[i] /= max(1, counts[i])
	}
	return sums, nil
}

// around is the mean of the cells next to a cell that are in the area.
func (s *Structure) around(means []float64, area []bool, cell int) float64 {
	x0, y0, z0 := s.grid.Place(cell)
	var sum, n float64
	for z := max(0, z0-1); z <= min(s.grid.NZ-1, z0+1); z++ {
		for y := max(0, y0-1); y <= min(s.grid.NY-1, y0+1); y++ {
			for x := max(0, x0-1); x <= min(s.grid.NX-1, x0+1); x++ {
				if i := s.grid.Index(x, y, z); area[i] {
					sum, n = sum+means[i], n+1
				}
			}
		}
	}
	return sum / n
}

// voxels are those of the part in some cells.
func (s *Structure) voxels(list []int32) []int32 {
	var out []int32
	b := s.part.Box
	for _, cell := range list {
		x0, y0, z0 := s.grid.Place(int(cell))
		for z := b.Slices.Start + z0*s.factor[2]; z < min(b.Slices.End, b.Slices.Start+(z0+1)*s.factor[2]); z++ {
			for y := b.Rows.Start + y0*s.factor[1]; y < min(b.Rows.End, b.Rows.Start+(y0+1)*s.factor[1]); y++ {
				for x := b.Columns.Start + x0*s.factor[0]; x < min(b.Columns.End, b.Columns.Start+(x0+1)*s.factor[0]); x++ {
					out = append(out, int32(s.part.Index(z, y, x))) // #nosec G115 -- a part of a series has far fewer voxels than 2^31
				}
			}
		}
	}
	return out
}
