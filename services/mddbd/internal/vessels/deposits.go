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
	step := max(20, w.noise)
	found := make([][]grain, box.Slices.End-box.Slices.Start)
	err := parallel(ctx, len(found), func(k int) {
		slice := box.Slices.Start + k
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			for column := box.Columns.Start; column < box.Columns.End; column++ {
				p := w.geometry.Place(float64(slice), float64(row), float64(column))
				cell := w.lattice.at(p)
				if cell < 0 || owner[cell] < 0 || t.blocked[cell] != free || t.trunkSet[cell] {
					continue
				}
				s, hu := stations[owner[cell]], float64(w.field.Part.At(slice, row, column))
				d := trunk.Minus(p, s.at)
				x, y := trunk.Dot(d, s.u), trunk.Dot(d, s.v)
				away, angle := math.Hypot(x, y), angleOf(x, y)
				if s.disturbed != DisturbedDense && hu >= t.scale.calcium-step && hu < metalHu && away <= s.radii[angle]+wallMm && !t.besideBone(cell) {
					found[k] = append(found[k], grain{segment.Voxel{Slice: slice, Row: row, Column: column}, owner[cell], hu, angle, ""})
				}
				inside := away <= s.radii[angle]+0.7 && hu >= (s.lumen+w.soft)/2 && hu < t.scale.calcium
				if inside || t.inDefect[cell] {
					mask.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
				}
			}
		}
	})
	if err != nil {
		return nil, nil, err
	}
	all := slices.Concat(found...)
	voxel := w.geometry.VoxelVolume()
	var kept []grain
	for _, spot := range spotsOf(all, t.scale.calcium, voxel) {
		for _, g := range spot {
			s := stations[g.owner]
			s.calcium.volume += voxel
			s.calcium.angles |= 1 << g.angle
			kept = append(kept, g)
		}
	}
	for _, g := range all {
		if g.value >= t.scale.calcium+step {
			stations[g.owner].calcium.least += voxel
		}
		stations[g.owner].calcium.most += voxel
	}
	return mask, kept, nil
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
		delete(at, grains[i].voxel)
		group := []grain{grains[i]}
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
		if len(group) >= 2 && float64(len(group))*voxelMm3 >= spotMm3 {
			out = append(out, group)
		}
	}
	slices.SortStableFunc(out, func(a, b []grain) int { return cmp.Compare(len(b), len(a)) })
	return out
}
