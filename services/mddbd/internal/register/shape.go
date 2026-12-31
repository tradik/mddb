package register

import (
	"context"
	"math"

	"mddb/internal/cells"
	"mddb/internal/segment"
)

// Shape is the outline of an organ in one scan, on cells along the axes of the
// patient.
type Shape struct {
	grid cells.Grid
	// low is the centre of the first cell.
	low Vec
	// set are the cells of the organ, its hollows filled.
	set []bool
	// depth is the distance in mm from every cell to the surface, negative
	// inside.
	depth []float32
	// surface are the points of the surface the scan shows.
	surface []Vec
	centre  Vec
	// floor and ceiling are the ends of the scan along z.
	floor, ceiling float64
}

const (
	cellMm = 2
	// marginMm is how far around the organ distances are known.
	marginMm = 30
	// closeMm fills the hollow of a kidney, which one mask counts as part of
	// the organ and another does not.
	closeMm = 8
	// endMm is how close to the end of a scan the outline is not trusted.
	endMm = 4
	// maxPoints of the surface are used.
	maxPoints = 6000
)

// bytesPerCell is what a cell takes while a Shape is made.
const bytesPerCell = 20

// box is the grid around a mask.
func box(f *Frame, mask *segment.Mask) (cells.Grid, Vec, bool) {
	bounds, ok := mask.Bounds()
	if !ok {
		return cells.Grid{}, Vec{}, false
	}
	low, high := f.Bounds(bounds)
	var count [3]int
	for a := range 3 {
		low[a] -= marginMm
		count[a] = int(math.Ceil((high[a] + marginMm - low[a]) / cellMm))
	}
	return cells.Grid{NX: count[0], NY: count[1], NZ: count[2], Size: Vec{cellMm, cellMm, cellMm}}, low, true
}

// ShapeBytes is the memory NewShape needs.
func ShapeBytes(f *Frame, mask *segment.Mask) int64 {
	g, _, _ := box(f, mask)
	return int64(g.Count()) * bytesPerCell
}

// NewShape takes the outline of a mask, nil for an empty one.
func NewShape(ctx context.Context, f *Frame, mask *segment.Mask) (*Shape, error) {
	g, low, ok := box(f, mask)
	if !ok {
		return nil, nil
	}
	s := &Shape{grid: g, low: low, set: make([]bool, g.Count())}
	scan := segment.Box{Slices: segment.Range{End: f.Dims.Slices}, Rows: segment.Range{End: f.Dims.Rows}, Columns: segment.Range{End: f.Dims.Columns}}
	first, last := f.Bounds(scan)
	s.floor, s.ceiling = first[2], last[2]
	for z := range g.NZ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for y := range g.NY {
			for x := range g.NX {
				if v, inside := f.Nearest(s.place(x, y, z)); inside {
					s.set[g.Index(x, y, z)] = mask.At(v.Slice, v.Row, v.Column)
				}
			}
		}
	}
	s.set = g.Close(s.set, closeMm)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.measure()
	return s, nil
}

func (s *Shape) place(x, y, z int) Vec {
	return add(s.low, Vec{float64(x) * cellMm, float64(y) * cellMm, float64(z) * cellMm})
}

// measure fills in the distances, the centre and the surface.
func (s *Shape) measure() {
	s.depth = s.grid.Distances(s.set, false)
	inner := s.grid.Distances(s.set, true)
	var border []Vec
	count := 0.0
	for i, in := range s.set {
		// The surface runs midway between the last cell of the organ and the
		// first one outside.
		if !in {
			s.depth[i] = float32(math.Sqrt(float64(s.depth[i])) - cellMm/2.0)
			continue
		}
		p := s.place(s.grid.Place(i))
		s.centre, count = add(s.centre, p), count+1
		s.depth[i] = float32(cellMm/2.0 - math.Sqrt(float64(inner[i])))
		if s.depth[i] > -cellMm && p[2] > s.floor+endMm && p[2] < s.ceiling-endMm {
			border = append(border, p)
		}
	}
	s.centre = scaled(s.centre, 1/max(1, count))
	step := max(1, float64(len(border))/maxPoints)
	for at := 0.0; int(at) < len(border); at += step {
		p := border[int(at)]
		depth, outwards := s.at(p)
		s.surface = append(s.surface, sub(p, scaled(outwards, depth)))
	}
}

// at is the distance from a point to the surface, negative inside, and the
// direction away from it. Beyond the grid the distance from its border is
// added.
func (s *Shape) at(p Vec) (depth float64, outwards Vec) {
	var whole [3]int
	var part, beyond Vec
	size := [3]int{s.grid.NX, s.grid.NY, s.grid.NZ}
	for a := range 3 {
		c := (p[a] - s.low[a]) / cellMm
		inside := max(0, min(float64(size[a]-1)-1e-6, c))
		beyond[a] = (c - inside) * cellMm
		whole[a], part[a] = int(inside), inside-math.Floor(inside)
	}
	var corner [2][2][2]float64
	for i := range 8 {
		x, y, z := i&1, i>>1&1, i>>2
		corner[x][y][z] = float64(s.depth[s.grid.Index(whole[0]+x, whole[1]+y, whole[2]+z)])
	}
	mix := func(a, b, t float64) float64 { return a + (b-a)*t }
	face := func(x int, y, z float64) float64 {
		return mix(mix(corner[x][0][0], corner[x][1][0], y), mix(corner[x][0][1], corner[x][1][1], y), z)
	}
	depth = mix(face(0, part[1], part[2]), face(1, part[1], part[2]), part[0])
	outwards[0] = face(1, part[1], part[2]) - face(0, part[1], part[2])
	outwards[1] = mix(face(0, 1, part[2]), face(1, 1, part[2]), part[0]) - mix(face(0, 0, part[2]), face(1, 0, part[2]), part[0])
	outwards[2] = mix(face(0, part[1], 1), face(1, part[1], 1), part[0]) - mix(face(0, part[1], 0), face(1, part[1], 0), part[0])
	if far := length(beyond); far > 0 {
		return depth + far, scaled(beyond, 1/far)
	}
	if n := length(outwards); n > 1e-9 {
		outwards = scaled(outwards, 1/n)
	}
	return depth, outwards
}

// VolumeMl is the volume with the hollows filled.
func (s *Shape) VolumeMl() float64 {
	n := 0
	for _, in := range s.set {
		if in {
			n++
		}
	}
	return float64(n) * s.grid.CellVolume() / 1000
}
