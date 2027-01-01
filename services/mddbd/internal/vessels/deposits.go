package vessels

import (
	"cmp"
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

const (
	// wallMm is how far beyond the lumen calcium counts as that of the wall.
	wallMm = 2.4
	// spotMm3 is the least volume of a spot; less is noise.
	spotMm3 = 1.0
)

// deposit is the calcium of a station.
type deposit struct {
	// volume is that in mm³, least and most those with a higher and a lower
	// threshold.
	volume, least, most float64
	// angles are the directions of a cross-section with calcium.
	angles uint32
}

func (d *deposit) share() float64 {
	n := 0
	for i := range rays {
		n += int(d.angles >> i & 1)
	}
	return float64(n) / rays
}

func (d deposit) plus(o deposit) deposit {
	return deposit{d.volume + o.volume, d.least + o.least, d.most + o.most, d.angles | o.angles}
}

// value is the volume with its error.
func (d *deposit) value() Value {
	return measured.New(d.volume, 1,
		measured.Source{Basis: "threshold of the density", Minus: max(0, d.volume-d.least), Plus: max(0, d.most-d.volume)},
		measured.Even("voxels that are calcium in part", 0.2*d.volume),
	).NotBelow(0)
}

// grain is a voxel of calcium.
type grain struct {
	voxel  segment.Voxel
	owner  int32 // the station, by its number in the tree
	value  float64
	angle  int
	region string
}

// owners gives every cell near the line of a vessel to the nearest station.
func (t *tree) owners() (owner []int32, stations []*station) {
	l := t.work.lattice
	owner = make([]int32, l.Count())
	least := make([]float32, l.Count())
	for i := range owner {
		owner[i] = -1
	}
	for i := range t.courses {
		c := &t.courses[i]
		if c.dead {
			continue
		}
		for k := range c.stations {
			s := &c.stations[k]
			n := int32(len(stations)) // #nosec G115 -- at most maxCourses courses
			stations = append(stations, s)
			l.ball(s.at, max(s.equivalent/2, s.grid)+wallMm+l.Size[0], func(j int, d2 float64) {
				if owner[j] < 0 || float32(d2) < least[j] {
					owner[j], least[j] = n, float32(d2)
				}
			})
		}
	}
	return owner, stations
}

// fill gives the voxels of the lumen to a mask and those of calcium in the wall to
// the stations. It gives the calcium as grains, by slice.
func (t *tree) fill(ctx context.Context) (*segment.Mask, []grain, error) {
	owner, stations := t.owners()
	w := t.work
	mask, _ := segment.NewMask(w.in.Series.Dims) // the dimensions were checked before
	box := w.field.Part.Box
	found := make([][]grain, box.Slices.End-box.Slices.Start)
	err := parallel(ctx, len(found), func(k int) {
		found[k] = t.fillSlice(box.Slices.Start+k, owner, stations, mask)
	})
	if err != nil {
		return nil, nil, err
	}
	return mask, t.weigh(slices.Concat(found...), stations), nil
}

// calciumStep is by how many HU the threshold of calcium is moved for the error.
func (t *tree) calciumStep() float64 { return max(20, t.work.noise) }

// fillSlice gives the voxels of the lumen in one slice to the mask, and returns
// those that may be calcium in the wall.
func (t *tree) fillSlice(slice int, owner []int32, stations []*station, mask *segment.Mask) (found []grain) {
	w := t.work
	box := w.field.Part.Box
	for row := box.Rows.Start; row < box.Rows.End; row++ {
		for column := box.Columns.Start; column < box.Columns.End; column++ {
			p := w.geometry.Place(float64(slice), float64(row), float64(column))
			cell := w.lattice.at(p)
			if cell < 0 || owner[cell] < 0 || t.blocked[cell] != free || t.trunkSet[cell] {
				continue
			}
			s, hu := stations[owner[cell]], float64(w.field.Part.At(slice, row, column))
			away, angle := s.polar(p)
			if t.inWall(s, hu, away, angle) && !t.besideBone(cell) {
				found = append(found, grain{segment.Voxel{Slice: slice, Row: row, Column: column}, owner[cell], hu, angle, ""})
			}
			if t.inLumen(s, hu, away, angle) || t.inDefect[cell] {
				mask.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
			}
		}
	}
	return found
}

// polar is the place of p in the cross-section: how far from its middle and in
// which direction.
func (s *section) polar(p Vec) (away float64, angle int) {
	d := trunk.Minus(p, s.at)
	x, y := trunk.Dot(d, s.u), trunk.Dot(d, s.v)
	return math.Hypot(x, y), angleOf(x, y)
}

// inWall reports whether a voxel is dense enough for calcium and lies no farther
// out than the wall.
func (t *tree) inWall(s *station, hu, away float64, angle int) bool {
	return s.disturbed != DisturbedDense && hu >= t.scale.calcium-t.calciumStep() && hu < metalHu && away <= s.radii[angle]+wallMm
}

// inLumen reports whether a voxel lies inside the edge of the lumen and is as dense
// as blood.
func (t *tree) inLumen(s *station, hu, away float64, angle int) bool {
	return away <= s.radii[angle]+0.7 && hu >= (s.lumen+t.work.soft)/2 && hu < t.scale.calcium
}

// weigh adds the calcium to the stations and returns the grains of the spots that
// are no noise.
func (t *tree) weigh(all []grain, stations []*station) (kept []grain) {
	voxel := t.work.geometry.VoxelVolume()
	for _, spot := range spotsOf(all, t.scale.calcium, voxel) {
		for _, g := range spot {
			s := stations[g.owner]
			s.calcium.volume += voxel
			s.calcium.angles |= 1 << g.angle
			kept = append(kept, g)
		}
	}
	for _, g := range all {
		if g.value >= t.scale.calcium+t.calciumStep() {
			stations[g.owner].calcium.least += voxel
		}
		stations[g.owner].calcium.most += voxel
	}
	return kept
}

// besideBone reports whether bone is within two cells. What is dense there is more
// likely the edge of the bone than calcium in the wall of a vessel.
func (t *tree) besideBone(cell int) (yes bool) {
	l := t.work.lattice
	l.ball(l.middle(cell), 2.1*l.Size[0], func(j int, _ float64) { yes = yes || t.blocked[j] == isBone })
	return yes
}

func angleOf(x, y float64) int {
	return (int(math.Round(math.Atan2(y, x)/(2*math.Pi)*rays)) + rays) % rays
}

// spotsOf groups the grains from a density on that touch each other, the largest
// group first, and leaves out noise.
func spotsOf(grains []grain, from, voxelMm3 float64) [][]grain {
	at := map[segment.Voxel]int{}
	for i, g := range grains {
		if g.value >= from {
			at[g.voxel] = i
		}
	}
	var out [][]grain
	for i := range grains {
		if j, ok := at[grains[i].voxel]; !ok || j != i {
			continue
		}
		group := takeSpot(grains, at, i)
		if len(group) >= 2 && float64(len(group))*voxelMm3 >= spotMm3 {
			out = append(out, group)
		}
	}
	slices.SortStableFunc(out, func(a, b []grain) int { return cmp.Compare(len(b), len(a)) })
	return out
}

// takeSpot takes the grains that are connected with the first one out of at, the
// numbers of the grains by their voxel.
func takeSpot(grains []grain, at map[segment.Voxel]int, first int) []grain {
	delete(at, grains[first].voxel)
	group := []grain{grains[first]}
	for next := 0; next < len(group); next++ {
		v := group[next].voxel
		for d := range 27 {
			n := segment.Voxel{Slice: v.Slice + d/9 - 1, Row: v.Row + d/3%3 - 1, Column: v.Column + d%3 - 1}
			if j, ok := at[n]; ok {
				delete(at, n)
				group = append(group, grains[j])
			}
		}
	}
	return group
}
