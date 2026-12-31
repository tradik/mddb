// Package cells works on sets of cells of a regular grid, one bool per cell:
// connected parts, holes, dilation and exact distances.
package cells

import "math"

// Grid is a box of cells; x runs fastest, then y, then z.
type Grid struct {
	NX, NY, NZ int
	// Size is that of a cell in mm.
	Size [3]float64
}

// Index is the number of a cell.
func (g *Grid) Index(x, y, z int) int { return (z*g.NY+y)*g.NX + x }

// Place is the inverse of Index.
func (g *Grid) Place(i int) (x, y, z int) { return i % g.NX, i / g.NX % g.NY, i / (g.NX * g.NY) }

// Count is the number of cells.
func (g *Grid) Count() int { return g.NX * g.NY * g.NZ }

// CellVolume is the volume of a cell in mm³.
func (g *Grid) CellVolume() float64 { return g.Size[0] * g.Size[1] * g.Size[2] }

// Neighbours calls visit with the 6 cells that share a face with cell i.
func (g *Grid) Neighbours(i int, visit func(int)) {
	x, y, z := g.Place(i)
	plane := g.NX * g.NY
	if x > 0 {
		visit(i - 1)
	}
	if x < g.NX-1 {
		visit(i + 1)
	}
	if y > 0 {
		visit(i - g.NX)
	}
	if y < g.NY-1 {
		visit(i + g.NX)
	}
	if z > 0 {
		visit(i - plane)
	}
	if z < g.NZ-1 {
		visit(i + plane)
	}
}

// Component lists the cells of set that are connected with start, which is in
// it, and takes them out of set.
func (g *Grid) Component(set []bool, start int) []int32 {
	found := []int32{int32(start)} // #nosec G115 -- a grid of a body has far fewer cells than 2^31
	set[start] = false
	for next := 0; next < len(found); next++ {
		g.Neighbours(int(found[next]), func(i int) {
			if set[i] {
				set[i] = false
				found = append(found, int32(i)) // #nosec G115 -- as above
			}
		})
	}
	return found
}

// Components lists the connected parts of set with at least least cells. It
// empties set.
func (g *Grid) Components(set []bool, least int) [][]int32 {
	var parts [][]int32
	for i := range set {
		if set[i] {
			if part := g.Component(set, i); len(part) >= least {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

// Largest is the largest connected part of set, which it empties.
func (g *Grid) Largest(set []bool) []int32 {
	var most []int32
	for i := range set {
		if set[i] {
			if part := g.Component(set, i); len(part) > len(most) {
				most = part
			}
		}
	}
	return most
}

// SetOf is the set of the cells listed.
func (g *Grid) SetOf(cells []int32) []bool {
	set := make([]bool, g.Count())
	for _, i := range cells {
		set[i] = true
	}
	return set
}

// FillHoles adds to set what it encloses on all sides: every cell that is not
// connected with the border of the grid. In a grid of one layer the sides are
// those of the layer.
func (g *Grid) FillHoles(set []bool) {
	open := make([]bool, len(set))
	for i, in := range set {
		open[i] = !in
	}
	for i := range open {
		x, y, z := g.Place(i)
		atBorder := x == 0 || y == 0 || x == g.NX-1 || y == g.NY-1 || g.NZ > 1 && (z == 0 || z == g.NZ-1)
		if open[i] && atBorder {
			g.Component(open, i)
		}
	}
	for i, hole := range open {
		set[i] = set[i] || hole
	}
}

// FillSlices does the same in every cross-section on its own.
func (g *Grid) FillSlices(set []bool) {
	layer := &Grid{NX: g.NX, NY: g.NY, NZ: 1}
	for z := range g.NZ {
		layer.FillHoles(g.Layer(set, z))
	}
}

// Layer is the cross-section z of a set.
func (g *Grid) Layer(set []bool, z int) []bool { return set[z*g.NX*g.NY : (z+1)*g.NX*g.NY] }

// Distances is the square of the distance in mm from the centre of every cell
// to that of the next cell for which inside is not want. Beyond the grid
// nothing is known, so its border does not count.
//
// It is the exact transform that takes one axis after the other, each by the
// lower envelope of the parabolas over a line.
func (g *Grid) Distances(inside []bool, want bool) []float32 {
	d := make([]float32, len(inside))
	for i, in := range inside {
		if in == want {
			d[i] = farAway
		}
	}
	line := newEnvelope(max(g.NX, g.NY, g.NZ))
	plane := g.NX * g.NY
	for z := range g.NZ {
		for y := range g.NY {
			line.apply(d, g.Index(0, y, z), 1, g.NX, g.Size[0])
		}
		for x := range g.NX {
			line.apply(d, g.Index(x, 0, z), g.NX, g.NY, g.Size[1])
		}
	}
	for i := range plane {
		line.apply(d, i, plane, g.NZ, g.Size[2])
	}
	return d
}

// farAway stands for a distance to nothing, larger than any in a body and small
// enough to calculate with.
const farAway = 1e8

// envelope has the working memory of one line.
type envelope struct {
	in, bounds []float64
	parabolas  []int
}

func newEnvelope(size int) *envelope {
	return &envelope{in: make([]float64, size), bounds: make([]float64, size+1), parabolas: make([]int, size)}
}

// apply replaces the count values from start on, stride apart, by the smallest
// value plus squared distance along the line.
func (e *envelope) apply(d []float32, start, stride, count int, spacing float64) {
	square := spacing * spacing
	uniform := true
	for i := range count {
		uniform = uniform && d[start+i*stride] == d[start]
		e.in[i] = float64(d[start+i*stride])
	}
	if uniform {
		return // as most lines are; every value stays
	}
	last := 0
	e.parabolas[0], e.bounds[0], e.bounds[1] = 0, math.Inf(-1), math.Inf(1)
	for q := 1; q < count; q++ {
		cross := e.crossing(q, e.parabolas[last], square)
		for cross <= e.bounds[last] {
			last--
			cross = e.crossing(q, e.parabolas[last], square)
		}
		last++
		e.parabolas[last], e.bounds[last], e.bounds[last+1] = q, cross, math.Inf(1)
	}
	for q, k := 0, 0; q < count; q++ {
		for e.bounds[k+1] < float64(q) {
			k++
		}
		step := float64(q - e.parabolas[k])
		d[start+q*stride] = float32(step*step*square + e.in[e.parabolas[k]])
	}
}

// crossing is where the parabolas over p and q meet.
func (e *envelope) crossing(q, p int, square float64) float64 {
	return ((e.in[q]/square + float64(q*q)) - (e.in[p]/square + float64(p*p))) / float64(2*(q-p))
}

// Near are the cells within mm of a cell of set, set included.
func (g *Grid) Near(set []bool, mm float64) []bool {
	near := make([]bool, len(set))
	for i, d := range g.Distances(set, false) {
		near[i] = float64(d) <= mm*mm
	}
	return near
}

// Close fills the gaps and notches of set that a ball with the radius mm does
// not fit into, and its holes. Leave a margin of twice mm around the set: beyond
// the grid nothing is known.
func (g *Grid) Close(set []bool, mm float64) []bool {
	closed := make([]bool, len(set))
	for i, d := range g.Distances(g.Near(set, mm), true) {
		closed[i] = set[i] || float64(d) > mm*mm
	}
	g.FillHoles(closed)
	return closed
}
