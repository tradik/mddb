package spine

import (
	"context"
)

// The column is searched from cross-section to cross-section, stepMm apart, from
// the head to the feet.
const stepMm = 2

// boneSums puts into sums, for every corner of a cell of a cross-section, how many
// cells of bone lie before it in both directions.
func (s *survey) boneSums(sums []float32, z int) {
	nx, ny := s.n[0], s.n[1]
	for y := range ny {
		var line float32
		for x := range nx {
			if float64(s.values[s.index(x, y, z)]) >= s.bone {
				line++
			}
			sums[(y+1)*(nx+1)+x+1] = sums[y*(nx+1)+x+1] + line
		}
	}
}

// boxPath follows the place with the most bone through the cross-sections. No
// other structure of the trunk has as much bone near one line.
func (s *survey) boxPath() []Vec {
	const side, back = 35, 45 // half of the box in mm
	nx, ny := s.n[0], s.n[1]
	rx, ry := int(side/s.cell[0]), int(back/s.cell[1])
	scores := make([][]float32, s.n[2])
	sums := make([]float32, (nx+1)*(ny+1))
	for z := range scores {
		s.boneSums(sums, z)
		layer := make([]float32, nx*ny)
		for y := range ny {
			for x := range nx {
				x0, x1, y0, y1 := max(0, x-rx), min(nx, x+rx+1), max(0, y-ry), min(ny, y+ry+1)
				layer[y*nx+x] = sums[y1*(nx+1)+x1] - sums[y0*(nx+1)+x1] - sums[y1*(nx+1)+x0] + sums[y0*(nx+1)+x0]
			}
		}
		scores[len(scores)-1-z] = layer
	}
	path := bestPath(scores, gridMoves(ny, nx, 2))
	out := make([]Vec, len(path))
	for i, state := range path {
		out[i] = s.origin.plus(Vec{float64(state%nx) * s.cell[0], float64(state/nx) * s.cell[1], float64(len(path)-1-i) * s.cell[2]})
	}
	return out
}

const (
	canalRays   = 16
	canalMin    = 4  // mm from the middle of the canal to bone
	canalMax    = 16 // the same, at most
	canalCell   = 2  // mm between the places tried
	canalSide   = 36 // how far from the middle of the box they lie
	canalFront  = 40
	canalBack   = 40
	canalWide   = 2*canalSide/canalCell + 1
	canalDeep   = (canalFront+canalBack)/canalCell + 1
	canalLowest = -60 // HU: fat fills a part of the canal
)

// canalScore says how much a place looks like the middle of the spinal canal: low
// density with bone in all directions at the distance the wall of a canal has.
func canalScore(p *patch, x, y, soft, bone float64) float32 {
	var mean float64
	for _, d := range [5][2]float64{{0, 0}, {3, 0}, {-3, 0}, {0, 3}, {0, -3}} {
		mean += p.at(x+d[0], y+d[1]) / 5
	}
	if mean < canalLowest || mean > (soft+bone)/2 {
		return 0
	}
	hits := 0
	for i := range canalRays {
		if i == canalRays/4 && hits == 0 {
			return 0 // nothing in four directions at right angles: most places
		}
		if p.canalWall(x, y, i%4*canalRays/4+i/4, bone) {
			hits++
		}
	}
	return float32(hits) / canalRays
}

// canalWall reports whether the first bone in a direction from a place lies where
// the wall of a canal does.
func (p *patch) canalWall(x, y float64, ray int, bone float64) bool {
	dx, dy := direction(ray * rays / canalRays)
	for r := 1.0; r <= canalMax; r++ {
		if p.at(x+r*dx, y+r*dy) >= bone {
			return r >= canalMin
		}
	}
	return false
}

// canal is the middle of the spinal canal in the cross-sections that show it,
// from the head to the feet.
func (f *field) canal(ctx context.Context, path []Vec, soft, bone float64) ([]Vec, error) {
	top, bottom := path[0][2], path[len(path)-1][2]
	n := int((top-bottom)/stepMm) + 1
	middles, scores := make([]Vec, n), make([][]float32, n)
	for i := range n {
		middles[i] = along(path, top-float64(i)*stepMm)
	}
	err := parallel(ctx, n, func(i int) {
		var p patch
		f.patchAt(&p, middles[i])
		scores[i] = make([]float32, canalDeep*canalWide)
		for state := range scores[i] {
			x, y := canalPlace(state)
			scores[i][state] = canalScore(&p, x, y, soft, bone)
		}
	})
	if err != nil {
		return nil, err
	}
	states := bestPath(scores, gridMoves(canalDeep, canalWide, 0.03))
	found, line := make([]float64, n), make([]Vec, n)
	for i, state := range states {
		x, y := canalPlace(state)
		found[i], line[i] = float64(scores[i][state]), middles[i].plus(Vec{x, y, 0})
	}
	first, last := longestAbove(smoothed(found, canalSmooth/stepMm), canalEnough, canalGap/stepMm)
	return line[first:last], nil
}

const (
	// canalSmooth is about the distance from vertebra to vertebra in mm: at the
	// discs and the foramina the canal is open.
	canalSmooth = 15
	canalEnough = 0.55
	// canalGap is the length in mm without an arch, for example after an
	// operation, over which the canal is followed.
	canalGap = 80
)

func canalPlace(state int) (x, y float64) {
	return float64(state%canalWide*canalCell - canalSide), float64(state/canalWide*canalCell - canalFront)
}

// longestAbove is the longest stretch of values that reach limit, together with
// gaps in it of at most gap values.
func longestAbove(values []float64, limit float64, gap int) (first, end int) {
	start, last := -1, -1
	for i, v := range values {
		if v < limit {
			continue
		}
		if start < 0 || i-last > gap+1 {
			start = i
		}
		if last = i; last+1-start > end-first {
			first, end = start, last+1
		}
	}
	return first, end
}

// along is the point of a line, sorted from the head to the feet, at height z.
func along(line []Vec, z float64) Vec {
	for i := 1; i < len(line); i++ {
		if a, b := line[i-1], line[i]; z >= b[2] {
			t := clamped((a[2]-z)/(a[2]-b[2]), 0, 1)
			p := a.plus(b.minus(a).times(t))
			p[2] = z
			return p
		}
	}
	p := line[len(line)-1]
	p[2] = z
	return p
}
