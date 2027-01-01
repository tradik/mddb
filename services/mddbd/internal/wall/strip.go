package wall

import (
	"math"
	"slices"
)

// frontOfColumn is the middle of the vertebral column and its front at a height.
func (a *analysis) frontOfColumn(z float64) (x, y float64, ok bool) {
	if a.opts.Spine == nil {
		return 0, 0, false
	}
	const reach = 60 // mm beyond the measured part
	best, depth := math.Inf(1), 0.0
	for i := range a.opts.Spine.Vertebrae {
		v := &a.opts.Spine.Vertebrae[i]
		if off := math.Abs(v.Centre.Mm[2] - z); off < best {
			best, x, y, depth = off, v.Centre.Mm[0], v.Centre.Mm[1], v.DepthMm
		}
	}
	return x, y - depth/2, best <= reach
}

// strip is what lies between the lungs in front of the column in a plane.
type strip struct {
	both  bool
	cells []int // of the plane, between the lungs
}

func (a *analysis) stripOf(z int, x, front float64) strip {
	lung := a.Grid.Layer(a.lung, z)
	nx := a.Grid.NX
	rows, good := 0, 0
	var out strip
	for row := range a.Grid.NY {
		_, y := a.Cell(row * nx)
		if y > front-stripFrom || y < front-stripTo {
			continue
		}
		rows++
		right, left := a.lungEdges(lung[row*nx:(row+1)*nx], x)
		if left == nx || right < 0 {
			continue
		}
		good++
		for i := right + 1; i < left; i++ {
			out.cells = append(out.cells, row*nx+i)
		}
	}
	out.both = rows > 0 && float64(good) >= bothSides*float64(rows)
	return out
}

// lungEdges are the cells of both lungs in a row that are closest to x, -1 and the
// length of the row where a lung does not show beside the column.
func (a *analysis) lungEdges(lung []bool, x float64) (right, left int) {
	right, left = -1, len(lung)
	for i, in := range lung {
		at, _ := a.Cell(i)
		if !in || math.Abs(at-x) > besideColumn {
			continue
		}
		if at < x {
			right = max(right, i)
		} else {
			left = min(left, i)
		}
	}
	return right, left
}

// content is what of the abdomen may lie in a strip.
type content struct {
	gasMm, fatCm2, widthMm float64
	cells                  []int
}

func (a *analysis) contentOf(z int, s strip) content {
	g := a.Layer()
	values := a.LayerOf(z)
	gas, fat := make([]bool, len(values)), make([]bool, len(values))
	for _, i := range s.cells {
		gas[i] = values[i] < gasHu
		fat[i] = !gas[i] && float64(values[i]) < a.tones.at(layerPart)
	}
	var c content
	radius := 0.0
	for i, d := range g.Distances(gas, true) {
		if gas[i] {
			radius = max(radius, float64(d))
		}
	}
	c.gasMm = 2 * math.Sqrt(radius)
	low, high := g.NX, -1
	most := g.Largest(slices.Clone(fat))
	c.fatCm2 = float64(len(most)) * g.Size[0] * g.Size[1] / 100
	if c.gasMm >= a.opts.MinHiatusGasMm {
		most = append(most, g.Largest(slices.Clone(gas))...)
	}
	for _, i := range most {
		x, _, _ := g.Place(int(i))
		low, high = min(low, x), max(high, x)
		c.cells = append(c.cells, z*len(values)+int(i))
	}
	if high >= low {
		c.widthMm = float64(high-low+1) * g.Size[0]
	}
	return c
}
