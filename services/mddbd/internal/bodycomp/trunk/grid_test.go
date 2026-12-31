package trunk

import "mddb/internal/cells"

func grid(x, y, z int) cells.Grid {
	return cells.Grid{NX: x, NY: y, NZ: z, Size: [3]float64{1.5, 1.5, 5}}
}
