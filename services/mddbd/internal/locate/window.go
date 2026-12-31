package locate

import (
	"math"

	"mddb/internal/cells"
)

// window is the part of the grid where an organ may lie.
type window struct {
	*grid
	// whole is the grid the window was cut out of.
	whole *grid
	marks *landmarks
	frame *frame
	spec  spec
	// rival is the organ next to the wanted one.
	rival Organ
	// x0, y0 and z0 are the place of the window in the whole grid.
	x0, y0, z0 int
	// soft are the cells that can belong to an organ, start those a search may
	// begin in.
	soft, start []bool
	// filled are the cells of gas that got the value of what lies around them, nil
	// when the search does not do that.
	filled []bool
	// liver is the square of the distance to the liver in mm, in the search for
	// the gallbladder; otherwise nil.
	liver []float32
}

// position is the place of a cell in the terms of spec.
func (w *window) position(x, y, z float64) (side, front, height float64) {
	at := min(max(int(z)+w.z0, 0), len(w.frame.x)-1)
	side = (x + float64(w.x0) - w.frame.x[at]) * w.Size[0]
	if !w.spec.left {
		side = -side
	}
	front = (w.frame.y[at] - y - float64(w.y0)) * w.Size[1]
	return side, front, (z + float64(w.z0) - w.frame.base) * w.Size[2]
}

func within(v float64, r [2]float64) bool { return v >= r[0] && v <= r[1] }

// newWindow cuts the window for an organ out of the grid, nil when the scan
// does not reach it.
func newWindow(g *grid, l *landmarks, f *frame, organ Organ) *window {
	s := specs[organ]
	w := &window{grid: g, whole: g, marks: l, frame: f, spec: s, rival: rivals[organ]}
	lowest, highest := [3]int{g.NX, g.NY, g.NZ}, [3]int{-1, -1, -1}
	start := make([]bool, len(g.values))
	for i, in := range l.body {
		x, y, z := g.Place(i)
		if !in || !s.pelvic && z <= l.pelvisTop {
			continue
		}
		side, front, height := w.position(float64(x), float64(y), float64(z))
		if !within(side, s.side) || !within(front, s.front) || !within(height, s.height) {
			continue
		}
		start[i] = true
		for axis, at := range [3]int{x, y, z} {
			lowest[axis], highest[axis] = min(lowest[axis], at), max(highest[axis], at)
		}
	}
	if highest[0] < 0 {
		return nil
	}
	size := [3]int{g.NX, g.NY, g.NZ}
	for axis := range 3 {
		around := cellsOf(s.around, g.Size[axis])
		lowest[axis] = max(0, lowest[axis]-around)
		size[axis] = min(size[axis]-1, highest[axis]+around) - lowest[axis] + 1
	}
	w.grid = &grid{Grid: cells.Grid{NX: size[0], NY: size[1], NZ: size[2], Size: g.Size}, source: g.source}
	w.x0, w.y0, w.z0 = lowest[0], lowest[1], lowest[2]
	cells := size[0] * size[1] * size[2]
	w.values, w.soft, w.start = make([]int16, cells), make([]bool, cells), make([]bool, cells)
	for i := range w.values {
		x, y, z := w.Place(i)
		at := g.Index(x+w.x0, y+w.y0, z+w.z0)
		w.values[i] = g.values[at]
		w.soft[i] = l.body[at] && g.values[at] >= softMin && g.values[at] <= softMax
		w.start[i] = start[at] && w.soft[i]
	}
	return w
}

// meanAround is the mean of the soft cells within a few mm of a soft one.
func (w *window) meanAround(cell int) float64 {
	var sum, n float64
	w.around(cell, meanMm, func(i int) {
		if w.soft[i] {
			sum, n = sum+float64(w.values[i]), n+1
		}
	})
	return sum / n
}

const meanMm = 5

// around calls visit with the cells of a cube, mm to each side of a cell.
func (w *window) around(cell int, mm float64, visit func(int)) {
	x0, y0, z0 := w.Place(cell)
	x1, y1, z1 := max(1, cellsOf(mm, w.Size[0])), max(1, cellsOf(mm, w.Size[1])), max(1, cellsOf(mm, w.Size[2]))
	for z := max(0, z0-z1); z <= min(w.NZ-1, z0+z1); z++ {
		for y := max(0, y0-y1); y <= min(w.NY-1, y0+y1); y++ {
			for x := max(0, x0-x1); x <= min(w.NX-1, x0+x1); x++ {
				visit(w.Index(x, y, z))
			}
		}
	}
}

// band are the soft cells with a value near middle.
func (w *window) band(middle, tolerance float64) []bool {
	band := make([]bool, len(w.soft))
	for i, in := range w.soft {
		band[i] = in && math.Abs(float64(w.values[i])-middle) <= tolerance
	}
	return band
}
