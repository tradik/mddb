package vessels

import (
	"context"
	"math"

	"golang.org/x/sync/errgroup"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/segment"
)

const (
	// cellMm is about the side of a cell of the lattice. Vessels are searched for
	// in it and measured in the voxels.
	cellMm = 1.2
	// maxWorkers bounds how much of the work is done at once, so that one request
	// leaves room for others.
	maxWorkers = 8
)

// lattice is the part of the series around the trunk in cubes along the axes of
// the patient, so that the search does not depend on how the patient lay.
type lattice struct {
	cells.Grid
	first  Vec // the middle of the first cell
	values []int16
}

// latticeOf lays cells over the part of a series between two corners.
func latticeOf(g *trunk.Geometry, low, high Vec) *lattice {
	// Cells smaller than a voxel would not show more.
	size := max(cellMm, min(trunk.Length(g.Steps[0]), trunk.Length(g.Steps[1]), trunk.Length(g.Steps[2])))
	ends, tops := g.Ends()
	l := &lattice{}
	var n [3]int
	for axis := range n {
		from, to := max(low[axis], ends[axis]), min(high[axis], tops[axis])
		n[axis] = max(1, int((to-from)/size)+1)
		l.first[axis], l.Size[axis] = from, size
	}
	l.NX, l.NY, l.NZ = n[0], n[1], n[2]
	return l
}

// last is the middle of the last cell.
func (l *lattice) last() Vec { return l.middle(l.Count() - 1) }

// middle is that of a cell.
func (l *lattice) middle(i int) Vec {
	x, y, z := l.Place(i)
	return Vec{l.first[0] + float64(x)*l.Size[0], l.first[1] + float64(y)*l.Size[1], l.first[2] + float64(z)*l.Size[2]}
}

// at is the cell a place lies in, -1 beyond the lattice.
func (l *lattice) at(p Vec) int {
	x := int(math.Floor((p[0]-l.first[0])/l.Size[0] + 0.5))
	y := int(math.Floor((p[1]-l.first[1])/l.Size[1] + 0.5))
	z := int(math.Floor((p[2]-l.first[2])/l.Size[2] + 0.5))
	if x < 0 || y < 0 || z < 0 || x >= l.NX || y >= l.NY || z >= l.NZ {
		return -1
	}
	return l.Index(x, y, z)
}

// in reports whether a place lies in a set of cells.
func (l *lattice) in(set []bool, p Vec) bool {
	i := l.at(p)
	return i >= 0 && set[i]
}

// slices calls work for every height, several at once, until ctx ends.
func (l *lattice) slices(ctx context.Context, work func(z int)) error {
	return parallel(ctx, l.NZ, work)
}

func parallel(ctx context.Context, n int, work func(int)) error {
	var group errgroup.Group
	group.SetLimit(maxWorkers)
	for i := range n {
		group.Go(func() error {
			err := ctx.Err()
			if err == nil {
				work(i)
			}
			return err
		})
	}
	return group.Wait()
}

// fill takes the values of the cells from the field. Voxels smaller than a cell
// are averaged, so that their noise is.
func (l *lattice) fill(ctx context.Context, f *trunk.Field) error {
	l.values = make([]int16, l.Count())
	offsets := []Vec{{}}
	if f.VoxelVolume() < 0.7*l.CellVolume() {
		d := l.Size[0] / 4
		offsets = []Vec{{d, d, d}, {-d, -d, d}, {-d, d, -d}, {d, -d, -d}}
	}
	plane := l.NX * l.NY
	return l.slices(ctx, func(z int) {
		for i := z * plane; i < (z+1)*plane; i++ {
			middle, sum := l.middle(i), 0.0
			for _, o := range offsets {
				hu, _ := f.At(trunk.Along(middle, o, 1))
				sum += hu
			}
			l.values[i] = int16(max(math.MinInt16, min(math.MaxInt16, math.Round(sum/float64(len(offsets))))))
		}
	})
}

// setOf are the cells whose middle lies in a mask; nil gives nil.
func (l *lattice) setOf(g *trunk.Geometry, mask *segment.Mask) []bool {
	if mask == nil {
		return nil
	}
	set := make([]bool, l.Count())
	for i := range set {
		p := g.Voxel(l.middle(i))
		set[i] = mask.At(int(math.Round(p.Slice)), int(math.Round(p.Row)), int(math.Round(p.Column)))
	}
	return set
}

// ball calls visit with the cells whose middle is within mm of a place.
func (l *lattice) ball(p Vec, mm float64, visit func(i int, d2 float64)) {
	var from, to [3]int
	for axis, n := range [3]int{l.NX, l.NY, l.NZ} {
		from[axis] = max(0, int(math.Ceil((p[axis]-mm-l.first[axis])/l.Size[axis])))
		to[axis] = min(n-1, int(math.Floor((p[axis]+mm-l.first[axis])/l.Size[axis])))
	}
	for z := from[2]; z <= to[2]; z++ {
		dz := l.first[2] + float64(z)*l.Size[2] - p[2]
		for y := from[1]; y <= to[1]; y++ {
			dy := l.first[1] + float64(y)*l.Size[1] - p[1]
			for x := from[0]; x <= to[0]; x++ {
				dx := l.first[0] + float64(x)*l.Size[0] - p[0]
				if d2 := dx*dx + dy*dy + dz*dz; d2 <= mm*mm {
					visit(l.Index(x, y, z), d2)
				}
			}
		}
	}
}

// mean is the mean value within mm of a place.
func (l *lattice) mean(p Vec, mm float64) float64 {
	sum, n := 0.0, 0.0
	l.ball(p, mm, func(i int, _ float64) { sum, n = sum+float64(l.values[i]), n+1 })
	return sum / max(n, 1)
}

// touches reports whether a set has a cell within mm of a place.
func (l *lattice) touches(set []bool, p Vec, mm float64) bool {
	found := false
	if set != nil {
		l.ball(p, mm, func(i int, _ float64) { found = found || set[i] })
	}
	return found
}
