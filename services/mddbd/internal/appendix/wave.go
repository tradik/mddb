package appendix

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// layerMm is the thickness of a front of the wave.
	layerMm = 2.0
	// leastFrontCells is the least size of a part of a front.
	leastFrontCells = 6
)

// front is a part of the cells the wave reaches at the same time.
type front struct {
	id     int
	cells  []int32
	centre Vec
	// parent is the front it comes from, -1 at the caecum, and children those it
	// leads to.
	parent   int
	children []int
	// layer is how many fronts it is from the caecum, and height how many follow it
	// at most.
	layer, height int
	// diameter is that of a tube with the volume of the front, and long the
	// largest extent of its cells.
	diameter, long float64
	// touch is the part of it that lies against something wide.
	touch float64
}

// layered lists the cells the wave from the caecum reaches, by layer. last is the
// farthest layer.
func (s *scene) layered() (layers map[int][]int32, last int) {
	var from []int32
	for i, d := range s.off {
		if s.thin[i] && d <= (wallMm+touchMm)*(wallMm+touchMm) {
			from = append(from, int32(i)) // #nosec G115 -- a cell of the grid
		}
	}
	layers = map[int][]int32{}
	for i, mm := range closeup.Ways(&s.Grid, s.thin, from) {
		if mm != closeup.Unreached {
			layer := int(float64(mm) / layerMm)
			layers[layer] = append(layers[layer], int32(i)) // #nosec G115 -- a cell of the grid
			last = max(last, layer)
		}
	}
	return layers, last
}

// grow adds the fronts of a layer to those before it. owner holds the number of the
// front of each cell, from 1 on.
func (s *scene) grow(out []*front, parts [][]int32, owner []int32, layer int) []*front {
	for _, part := range parts {
		f := s.newFront(part, layer)
		f.id, f.parent = len(out), s.before(part, owner, out, layer)
		if layer > 0 && f.parent < 0 || len(part) < leastFrontCells {
			continue // a splinter
		}
		for _, i := range part {
			owner[i] = int32(len(out) + 1) // #nosec G115 -- far fewer fronts than cells
		}
		if f.parent >= 0 {
			out[f.parent].children = append(out[f.parent].children, len(out))
		}
		out = append(out, f)
	}
	return out
}

// waves runs from the caecum through all thin parts that touch it.
func (s *scene) waves() []*front {
	layers, last := s.layered()
	var out []*front
	owner := make([]int32, s.Grid.Count())
	set := make([]bool, s.Grid.Count())
	for layer := range last + 1 {
		for _, i := range layers[layer] {
			set[i] = true
		}
		out = s.grow(out, s.partsOf(layers[layer], set), owner, layer)
	}
	for k := len(out) - 1; k >= 0; k-- {
		if up := out[k].parent; up >= 0 {
			out[up].height = max(out[up].height, out[k].height+1)
		}
	}
	return out
}

// partsOf lists the connected parts of a layer, and takes them out of set.
func (s *scene) partsOf(layer []int32, set []bool) [][]int32 {
	var out [][]int32
	for _, i := range layer {
		if !set[i] {
			continue
		}
		set[i] = false
		part := []int32{i}
		for next := 0; next < len(part); next++ {
			closeup.Around(&s.Grid, int(part[next]), func(j int, _ float64) {
				if set[j] {
					set[j] = false
					part = append(part, int32(j)) // #nosec G115 -- a cell of the grid
				}
			})
		}
		out = append(out, part)
	}
	return out
}

func (s *scene) newFront(part []int32, layer int) *front {
	f := &front{cells: part, layer: layer, parent: -1}
	for _, i := range part {
		f.centre = trunk.Along(f.centre, s.Place(int(i)), 1/float64(len(part)))
	}
	for _, i := range part {
		f.long = max(f.long, 2*trunk.Length(trunk.Minus(s.Place(int(i)), f.centre)))
	}
	f.long += cellMm
	f.diameter = 2 * math.Sqrt(float64(len(part))*s.Grid.CellVolume()/layerMm/math.Pi)
	f.touch = s.touches(part)
	return f
}

// before is the front of the layer before that a part shares most of its border
// with.
func (s *scene) before(part, owner []int32, all []*front, layer int) int {
	counts := map[int32]int{}
	for _, i := range part {
		closeup.Around(&s.Grid, int(i), func(j int, _ float64) {
			if o := owner[j]; o > 0 && all[o-1].layer == layer-1 {
				counts[o]++
			}
		})
	}
	best, most := -1, 0
	for o, n := range counts {
		if n > most || n == most && int(o)-1 < best {
			best, most = int(o)-1, n
		}
	}
	return best
}
