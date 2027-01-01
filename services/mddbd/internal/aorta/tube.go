package aorta

import (
	"context"
	"math"

	"mddb/internal/segment"
)

const (
	// calciumLeast is the usual value in HU from which on a voxel is calcium in
	// a scan without contrast agent.
	calciumLeast = 130
	// calciumAboveBlood is how much denser it has to be than blood with contrast
	// agent, and noiseTimes how many times the noise it lies above the blood.
	calciumAboveBlood = 100
	noiseTimes        = 4
	// calciumIn and calciumOut enclose the wall, in mm from the outline.
	calciumIn, calciumOut = 4.0, 1.0
	// leastStep is the least step in HU for the error of a volume.
	leastStep = 20
	// calciumMm2 is the least area of a spot in a slice; one voxel is noise.
	calciumMm2 = 1
)

// tube is what a pass over the voxels of the vessel finds.
type tube struct {
	mask, calcium *segment.Mask
	threshold     float64
	// step is by how much the threshold is moved for the error of the volume.
	step float64
	// noise is the standard deviation of the voxels in the blood.
	noise float64
	// amounts is the calcium of every cross-section, and beside whether it shows
	// in a direction.
	amounts []amount
	beside  [][rays]bool
	score   float64
}

// amount is a volume of calcium in mm³.
type amount struct {
	volume float64
	// least and most are the volumes with a higher and a lower threshold.
	least, most float64
	// edge is the volume of the voxels at the edge of the calcium.
	edge float64
}

// spot is a voxel of calcium.
type spot struct {
	row, column, section, ray int
	value                     float64
}

// fill gives every voxel in the vessel to the cross-section it is nearest to.
func (v *vessel) fill(ctx context.Context, f *field, dims segment.Dims, voxelMm3, pixelMm2 float64) (*tube, error) {
	t := &tube{noise: v.noise(f), amounts: make([]amount, len(v.sections)), beside: make([][rays]bool, len(v.sections))}
	lumen := make([]float64, len(v.sections))
	for i := range lumen {
		lumen[i] = v.sections[i].lumen
	}
	above := noiseTimes * t.noise
	if v.contrast {
		above = max(above, calciumAboveBlood)
	}
	t.threshold = max(calciumLeast, median(lumen)+above)
	t.mask, _ = segment.NewMask(dims) // the dimensions were checked before
	t.calcium, _ = segment.NewMask(dims)
	t.step = max(leastStep, t.noise)
	spots := map[int][]spot{}
	for i := range v.sections {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v.fillSection(f, i, t, spots)
	}
	for slice := f.box.Slices.Start; slice < f.box.Slices.End; slice++ {
		t.keep(slice, spots[slice], voxelMm3, pixelMm2)
	}
	return t, nil
}

// slab is the part of space between two planes across the vessel.
type slab struct{ from, fromAxis, to, toAxis vec }

func (v *vessel) slab(i int) slab {
	s := &v.sections[i]
	out := slab{s.place(0, 0, -sectionMm/2), s.along, s.place(0, 0, sectionMm/2), s.along}
	if i > 0 {
		above := &v.sections[i-1]
		out.from, out.fromAxis = above.origin.plus(s.origin).times(0.5), above.along.plus(s.along)
	}
	if i < len(v.sections)-1 {
		below := &v.sections[i+1]
		out.to, out.toAxis = below.origin.plus(s.origin).times(0.5), below.along.plus(s.along)
	}
	return out
}

func (s *slab) holds(p vec) bool {
	return p.minus(s.from).dot(s.fromAxis) >= 0 && p.minus(s.to).dot(s.toAxis) < 0
}

func (v *vessel) fillSection(f *field, i int, t *tube, spots map[int][]spot) {
	between := v.slab(i)
	box := v.boxOfSection(f, i, t.mask.Dims())
	for slice := box.Slices.Start; slice < box.Slices.End; slice++ {
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			for column := box.Columns.Start; column < box.Columns.End; column++ {
				if p := f.place(float64(slice), float64(row), float64(column)); between.holds(p) {
					v.fillVoxel(f, t, p, slice, spot{row: row, column: column, section: i}, spots)
				}
			}
		}
	}
}

// boxOfSection encloses the voxels that can belong to a cross-section and its
// wall.
func (v *vessel) boxOfSection(f *field, i int, dims segment.Dims) segment.Box {
	s, b := &v.sections[i], newBounds()
	for ray, d := range rayDirections {
		r := s.radii[ray] + calciumOut
		b.add(f.voxel(s.place(r*d[0], r*d[1], -sectionMm)))
		b.add(f.voxel(s.place(r*d[0], r*d[1], sectionMm)))
	}
	box := b.box(dims)
	return segment.Box{Slices: within(box.Slices, f.box.Slices), Rows: within(box.Rows, f.box.Rows), Columns: within(box.Columns, f.box.Columns)}
}

// fillVoxel adds the voxel of a slice at p to the mask when it lies in the vessel,
// and to the spots when it may be calcium in the wall. at is its row, column and
// cross-section.
func (v *vessel) fillVoxel(f *field, t *tube, p vec, slice int, at spot, spots map[int][]spot) {
	s := &v.sections[at.section]
	x, y, _ := s.within(p)
	beyond := math.Hypot(x, y) - s.radiusAt(x, y)
	if beyond > calciumOut {
		return
	}
	if beyond <= 0 {
		t.mask.Add(slice, segment.Run{Row: at.row, Start: at.column, End: at.column + 1})
	}
	at.ray = (int(math.Round(math.Atan2(y, x)/(2*math.Pi)*rays)) + rays) % rays
	at.value = f.voxelAt(slice, at.row, at.column)
	if at.value >= t.threshold-t.step && at.value < metalValue && beyond >= -calciumIn && !s.hidden[at.ray] {
		spots[slice] = append(spots[slice], at)
	}
}

func within(a, b segment.Range) segment.Range {
	return segment.Range{Start: max(a.Start, b.Start), End: min(a.End, b.End)}
}

// noise is the usual deviation of the voxels in the middle of the vessel from
// their mean.
func (v *vessel) noise(f *field) float64 {
	values := make([]float64, 0, len(v.sections))
	for i := range v.sections {
		s := &v.sections[i]
		var n, sum, squares float64
		for d := -3.0; d <= 3; d++ {
			for e := -3.0; e <= 3; e++ {
				p := f.voxel(s.place(d, e, 0))
				slice, row, column := int(math.Round(p.Slice)), int(math.Round(p.Row)), int(math.Round(p.Column))
				if slice < f.box.Slices.Start || slice >= f.box.Slices.End || row < f.box.Rows.Start || row >= f.box.Rows.End ||
					column < f.box.Columns.Start || column >= f.box.Columns.End {
					continue
				}
				value := f.voxelAt(slice, row, column)
				n, sum, squares = n+1, sum+value, squares+value*value
			}
		}
		if n > 1 {
			values = append(values, math.Sqrt(max(0, squares/n-sum*sum/(n*n))))
		}
	}
	return median(values)
}
