package wall

import "mddb/internal/cells"

// window is a part of the sheet around a place, with all its depths.
type window struct {
	*sheet
	grid         cells.Grid
	fromX, fromZ int
}

// window is the part of the sheet within mm of some places.
func (s *sheet) window(places []int32, mm float64) *window {
	lowX, highX, lowZ, highZ := across, -1, s.grid.NZ, -1
	for _, i := range places {
		x, z := int(i)%across, int(i)/across
		lowX, highX, lowZ, highZ = min(lowX, x), max(highX, x), min(lowZ, z), max(highZ, z)
	}
	// The width of a cell is that at this place.
	size := s.grid.Size
	if len(places) > 0 {
		at := places[len(places)/2]
		size[0] = s.widthOf(int(at)%across, int(at)/across)
	}
	x, z := int(mm/size[0])+1, int(mm/s.grid.Size[2])+1
	w := &window{sheet: s, fromX: max(0, lowX-x), fromZ: max(0, lowZ-z), grid: s.grid}
	w.grid.Size = size
	w.grid.NX = min(across, highX+x+1) - w.fromX
	w.grid.NZ = min(s.grid.NZ, highZ+z+1) - w.fromZ
	return w
}

// locate gives the place of a cell of the window on the sheet.
func (w *window) locate(i int) (x int, depth float64, z int) {
	x, y, z := w.grid.Place(i)
	return x + w.fromX, float64(y - inwards), z + w.fromZ
}

// index is the inverse of locate, -1 beyond the window.
func (w *window) index(x, depth, z int) int {
	x, y, z := x-w.fromX, depth+inwards, z-w.fromZ
	if x < 0 || y < 0 || z < 0 || x >= w.grid.NX || y >= w.grid.NY || z >= w.grid.NZ {
		return -1
	}
	return w.grid.Index(x, y, z)
}

// over is the set of some places of the sheet.
func (w *window) over(places []int32) []bool {
	flat := w.flat()
	return flat.SetOf(places)
}

// value is that of a cell of the window.
func (w *window) value(i int) float64 {
	x, y, z := w.grid.Place(i)
	return float64(w.hu[w.sheet.grid.Index(x+w.fromX, y, z+w.fromZ)])
}

// atSide reports whether a cell lies at a side of the window to which the sheet
// goes on, or at the end of the sheet itself.
func (w *window) atSide(i int) bool {
	x, _, z := w.grid.Place(i)
	return x == 0 || z == 0 || x == w.grid.NX-1 || z == w.grid.NZ-1
}
