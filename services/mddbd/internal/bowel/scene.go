package bowel

import (
	"context"
	"fmt"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/segment"
)

const (
	// cellMm is about the side of a cell. Voxels that are larger set it.
	cellMm = 1.5
	// marginMm is how much is kept in memory beyond the outer side of the layer.
	marginMm = 6
	// boneHu is the value from which a cell counts as bone when it hangs together
	// with the skeleton.
	boneHu = 180
)

// What a cell of the scene is.
const (
	other = uint8(iota)
	outside
	lung
	bone
	organ
	// loose is gas outside bowel. What follows is inside it.
	loose
	gas
	stool
	fluid
	dense
)

// scene is the inside of the abdomen in memory: the voxels, and their means in
// cells along the axes of the patient.
type scene struct {
	*trunk.Field
	ring  *ring
	tones tones
	grid  cells.Grid
	first Vec
	hu    []int16
	what  []uint8
	// down is the direction of gravity.
	down         Vec
	gravityBasis string
	column       *column
	divide       Divide
	// lungLow is the lowest height with much lung, infinite when none is in the scan.
	lungLow float64
	// liver are the cells of the mask of the liver, nil without one.
	liver   []bool
	voxelMm float64
	sliceMm float64
}

func quantile(all []float64, part float64) float64 {
	if len(all) == 0 {
		return math.NaN()
	}
	slices.Sort(all)
	return all[int(part*float64(len(all)-1)+0.5)]
}

// gridOf lays cells over the voxels between two corners.
func gridOf(g *trunk.Geometry, low, high Vec) cells.Grid {
	grid := cells.Grid{Size: [3]float64{cellMm, cellMm, cellMm}}
	var n [3]int
	for axis := range n {
		for _, step := range g.Steps {
			grid.Size[axis] = max(grid.Size[axis], math.Abs(step[axis]))
		}
		n[axis] = max(1, int((high[axis]-low[axis])/grid.Size[axis])+1)
	}
	grid.NX, grid.NY, grid.NZ = n[0], n[1], n[2]
	return grid
}

// newScene reads what lies inside the layer.
func newScene(ctx context.Context, s Series, r *ring, t tones) (*scene, error) {
	low, high := r.corners()
	field, err := trunk.NewField(ctx, s, r.Geometry, r.Box(low, high))
	if err != nil {
		return nil, fmt.Errorf("bowel: %w", err)
	}
	c := &scene{Field: field, ring: r, tones: t, grid: gridOf(r.Geometry, low, high), first: low}
	c.average()
	c.what = make([]uint8, len(c.hu))
	for i := range c.what {
		if _, outer, ok := r.depth(c.place(i)); !ok || outer < 0 {
			c.what[i] = outside
		}
	}
	return c, ctx.Err()
}

// average puts the mean of the voxels of every cell into hu.
func (c *scene) average() {
	count := c.grid.Count()
	sums, counts := make([]int32, count), make([]uint16, count)
	box := c.Part.Box
	i := 0
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			p := c.Place(float64(slice), float64(row), float64(box.Columns.Start))
			for column := box.Columns.Start; column < box.Columns.End; column++ {
				if cell, ok := c.at(p); ok && counts[cell] < math.MaxUint16 {
					sums[cell] += int32(c.Part.Values[i])
					counts[cell]++
				}
				p = trunk.Along(p, c.Steps[2], 1)
				i++
			}
		}
	}
	c.hu = make([]int16, count)
	last := int16(0)
	for cell, n := range counts {
		if n > 0 {
			last = int16(sums[cell] / int32(n)) // #nosec G115 -- a mean of int16 values
		}
		// Slices at an angle can leave a cell without a voxel. It takes the value of
		// the cell beside it.
		c.hu[cell] = last
	}
}

// at is the cell a place lies in.
func (c *scene) at(p Vec) (i int, ok bool) {
	x := int(math.Floor((p[0]-c.first[0])/c.grid.Size[0] + 0.5))
	y := int(math.Floor((p[1]-c.first[1])/c.grid.Size[1] + 0.5))
	z := int(math.Floor((p[2]-c.first[2])/c.grid.Size[2] + 0.5))
	if x < 0 || y < 0 || z < 0 || x >= c.grid.NX || y >= c.grid.NY || z >= c.grid.NZ {
		return 0, false
	}
	return c.grid.Index(x, y, z), true
}

// place is the middle of a cell.
func (c *scene) place(i int) Vec {
	x, y, z := c.grid.Place(i)
	return Vec{c.first[0] + float64(x)*c.grid.Size[0], c.first[1] + float64(y)*c.grid.Size[1], c.first[2] + float64(z)*c.grid.Size[2]}
}

// is reports what lies at a place, outside beyond the scene.
func (c *scene) is(p Vec) uint8 {
	if i, ok := c.at(p); ok {
		return c.what[i]
	}
	return outside
}

// ml is the volume of a number of cells.
func (c *scene) ml(count int) float64 { return float64(count) * c.grid.CellVolume() / 1000 }

// cellBytes is the memory of a cell: its value, kind, sums and counts, the sets
// the steps work on, and the distances in the largest region.
const cellBytes = 28

// sceneBytes is the memory a scene needs, reading included.
func sceneBytes(g *trunk.Geometry, low, high Vec) int64 {
	grid := gridOf(g, low, high)
	return trunk.FieldBytes(g, g.Box(low, high)) + cellBytes*int64(grid.Count())
}

// exclude marks the voxels of a mask as organ. Masks have a border of partial
// volume, which stays.
func (c *scene) exclude(masks ...*segment.Mask) {
	for i, what := range c.what {
		if what == outside {
			continue
		}
		v := c.Voxel(c.place(i))
		for _, m := range masks {
			if m != nil && m.At(int(math.Round(v.Slice)), int(math.Round(v.Row)), int(math.Round(v.Column))) {
				c.what[i] = organ
			}
		}
	}
}
