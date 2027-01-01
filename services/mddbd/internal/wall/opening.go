package wall

import (
	"context"
	"math"
	"slices"

	"mddb/internal/cells"
)

// opening is a part of the sheet in which nothing closes the wall.
type opening struct {
	// places are the numbers of its places on the sheet.
	places []int32
	width, length,
	// area is in mm².
	area float64
}

// flat is the sheet as a grid of one layer.
func (s *sheet) flat() cells.Grid {
	return cells.Grid{NX: across, NY: s.grid.NZ, NZ: 1, Size: [3]float64{s.grid.Size[0], s.grid.Size[2], 1}}
}

// barriers is the barrier of every place that is looked at. Others count as
// closed.
func (s *sheet) barriers(ctx context.Context) ([]float32, error) {
	out := make([]float32, len(s.edge))
	err := s.parallel(ctx, s.grid.NZ, func(z int) {
		for x := range across {
			i := s.at(x, z)
			out[i] = math.MaxFloat32
			if s.skipped[i] == 0 {
				out[i] = float32(s.barrier(x, z))
			}
		}
	})
	return out, err
}

func below(values []float32, limit float64) []bool {
	set := make([]bool, len(values))
	for i, v := range values {
		set[i] = float64(v) < limit
	}
	return set
}

// sized measures a part of the sheet in the patient.
func (s *sheet) sized(places []int32) opening {
	o := opening{places: places}
	lowRow, highRow := s.grid.NZ, -1
	ends := map[int][2]int{}
	for _, i := range places {
		x, z := int(i)%across, int(i)/across
		lowRow, highRow = min(lowRow, z), max(highRow, z)
		e, ok := ends[z]
		if !ok {
			e = [2]int{x, x}
		}
		ends[z] = [2]int{min(e[0], x), max(e[1], x)}
		o.area += s.widthOf(x, z) * s.grid.Size[2]
	}
	for z, e := range ends {
		a, b := s.place(e[0], s.edge[s.at(e[0], z)], z), s.place(e[1], s.edge[s.at(e[1], z)], z)
		o.width = max(o.width, math.Hypot(a[0]-b[0], a[1]-b[1])+s.widthOf(e[0], z))
	}
	if highRow >= 0 {
		o.length = float64(highRow-lowRow+1) * s.grid.Size[2]
	}
	return o
}

// widthOf is the width in mm of a place of the sheet at the layer.
func (s *sheet) widthOf(x, z int) float64 {
	i := s.at(x, z)
	return (s.radius[i] + s.edge[i]) * 2 * math.Pi / rays
}

// within measures the part of set that lies within mm of an opening.
func (s *sheet) within(set []bool, o opening, mm float64) opening {
	g := s.flat()
	near := g.Near(g.SetOf(o.places), mm)
	var places []int32
	for i, in := range near {
		if in && set[i] {
			places = append(places, int32(i)) // #nosec G115 -- a sheet has fewer places
		}
	}
	return s.sized(places)
}

// aroundRing are the places from one distance in mm to another around an
// opening.
func (s *sheet) aroundRing(places []int32, from, to float64) []int32 {
	g := s.flat()
	var out []int32
	for i, d := range g.Distances(g.SetOf(places), false) {
		if float64(d) >= from*from && float64(d) <= to*to {
			out = append(out, int32(i)) // #nosec G115 -- a sheet has fewer places
		}
	}
	return out
}

// thicknessAround is the usual thickness of the wall beside an opening, 0 where
// it does not show.
func (s *sheet) thicknessAround(ring []int32, layerHu float64) float64 {
	var all []float64
	for _, i := range ring {
		if t := s.thickness(int(i)%across, int(i)/across, layerHu); t > 0 && t < mostThick {
			all = append(all, t)
		}
	}
	if len(all) == 0 {
		return 0
	}
	slices.Sort(all)
	return all[len(all)/2]
}

const (
	// usualThick is taken where the thickness does not show.
	usualThick = 12
	// behindMl is the least volume of fat or gas behind the wall that counts as
	// the inside of the abdomen. A furrow between two muscles holds less.
	behindMl = 1.5
	// behindMm is how far to the sides the fat behind the wall is followed.
	behindMm = 40
)

// reachesCavity reports whether an opening leads through the wall to its inner
// side, and not only into a furrow between muscles.
func (s *sheet) reachesCavity(o opening, thick, layerHu float64) bool {
	if thick == 0 {
		thick = usualThick
	}
	w := s.window(o.places, behindMm)
	free, starts := w.freeBehind(o.places, layerHu)
	ml := 0.0
	for _, start := range starts {
		if !free[start] {
			continue
		}
		for _, i := range w.grid.Component(free, start) {
			if x, depth, z := w.locate(int(i)); depth < s.edge[s.at(x, z)]-thick-2 {
				ml += s.volume(x, depth, z)
			}
		}
	}
	return ml >= behindMl
}

// freeBehind are the cells under the edge that are no part of the layer, and
// those of them right under the places.
func (w *window) freeBehind(places []int32, layerHu float64) (free []bool, starts []int) {
	s := w.sheet
	free = make([]bool, w.grid.Count())
	seeds := w.over(places)
	starts = make([]int, 0, len(places))
	for i := range free {
		x, depth, z := w.locate(i)
		at := s.at(x, z)
		if depth > s.edge[at] || float64(s.hu[s.cell(x, int(depth), z)]) >= layerHu {
			continue
		}
		free[i] = true
		if seeds[at] && depth > s.edge[at]-2 {
			starts = append(starts, i)
		}
	}
	return free, starts
}

// volume is that of a cell in ml.
func (s *sheet) volume(x int, depth float64, z int) float64 {
	return (s.radius[s.at(x, z)] + depth) * 2 * math.Pi / rays * s.grid.Size[2] / 1000
}
