package spine

import (
	"math"
	"mddb/internal/segment"
)

// Margins in mm around the path of the box, to the sides, front and back.
const (
	cropSide  = 70
	cropFront = 85
	cropBack  = 60
)

// cropAround is the part of the series around the path.
func cropAround(a affine, dims segment.Dims, path []Vec) segment.Box {
	low, high := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range path {
		for corner := range 8 {
			d := Vec{cropSide, cropBack, surveyCellMm}
			if corner&1 == 0 {
				d[0] = -cropSide
			}
			if corner&2 == 0 {
				d[1] = -cropFront
			}
			if corner&4 == 0 {
				d[2] = -surveyCellMm
			}
			v := a.voxel(p.plus(d))
			for axis, at := range [3]float64{v.Slice, v.Row, v.Column} {
				low[axis], high[axis] = min(low[axis], at), max(high[axis], at)
			}
		}
	}
	limit := func(axis, n int) segment.Range {
		return segment.Range{Start: max(0, int(low[axis])), End: min(n, int(high[axis])+2)}
	}
	return segment.Box{Slices: limit(0, dims.Slices), Rows: limit(1, dims.Rows), Columns: limit(2, dims.Columns)}
}

// patch is a cross-section of 1 mm pixels around a place.
type patch struct {
	values []float32
}

// Sizes of a patch in mm: half of its width, and how far it reaches to the front
// and to the back of the place.
const (
	patchSide  = 60
	patchFront = 80
	patchBack  = 55
	patchWidth = 2*patchSide + 1
	patchDepth = patchFront + patchBack + 1
)

func (f *field) patchAt(p *patch, middle Vec) {
	if p.values == nil {
		p.values = make([]float32, patchWidth*patchDepth)
	}
	for y := range patchDepth {
		for x := range patchWidth {
			p.values[y*patchWidth+x] = float32(f.at(middle.plus(Vec{float64(x - patchSide), float64(y - patchFront), 0})))
		}
	}
}

// at is the value x to the left and y to the back of the middle.
func (p *patch) at(x, y float64) float64 {
	i, j := int(math.Round(x))+patchSide, int(math.Round(y))+patchFront
	if i < 0 || i >= patchWidth || j < 0 || j >= patchDepth {
		return airValue
	}
	return float64(p.values[j*patchWidth+i])
}
