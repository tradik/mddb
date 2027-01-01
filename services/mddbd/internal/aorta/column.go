package aorta

import "math"

const (
	// boxSide and boxBack are half the sides in mm of the box the vertebral
	// column is followed with.
	boxSide, boxBack = 35, 45
	// columnStride is the distance in cells of the places tried.
	columnStride = 2
	// columnMove is what a step to the next place costs, in cells of bone.
	columnMove = 12
	// columnBone is the least part of the box that is bone where the column
	// shows.
	columnBone = 0.02
)

// uneven is the difference in HU between neighbouring cells of bone. Vessels, bowel
// and kidneys with contrast agent can be as dense, and are even inside.
const uneven = 100

// bony reports whether a cell is bone and has a neighbour of another density.
func (s *survey) bony(plane []int16, x, y int) bool {
	i := y*s.n[0] + x
	if float64(plane[i]) < s.bone || x == 0 || y == 0 || x == s.n[0]-1 || y == s.n[1]-1 {
		return false
	}
	low, high := plane[i], plane[i]
	for _, d := range [4]int{-1, 1, -s.n[0], s.n[0]} {
		low, high = min(low, plane[i+d]), max(high, plane[i+d])
	}
	return high-low > uneven
}

// column follows the place with the most bone from height to height. No other
// structure of the trunk has as much bone near one line. It gives the x and y of
// the line for every height, and which part of the box is bone.
func (s *survey) column() (line []vec, share []float64) {
	nx, ny := s.n[0], s.n[1]
	rx, ry := int(boxSide/s.cell[0]), int(boxBack/s.cell[1])
	mx, my := (nx+columnStride-1)/columnStride, (ny+columnStride-1)/columnStride
	total, next := make([]float32, mx*my), make([]float32, mx*my)
	bones := make([][]float32, s.n[2])
	came := make([][]int32, s.n[2])
	sums := make([]float32, (nx+1)*(ny+1))
	for z := range s.n[2] {
		s.sumBone(z, sums)
		bones[z], came[z] = make([]float32, mx*my), make([]int32, mx*my)
		for state := range next {
			i, j := state%mx, state/mx
			x, y := i*columnStride, j*columnStride
			x0, x1, y0, y1 := max(0, x-rx), min(nx, x+rx+1), max(0, y-ry), min(ny, y+ry+1)
			bone := sums[y1*(nx+1)+x1] - sums[y0*(nx+1)+x1] - sums[y1*(nx+1)+x0] + sums[y0*(nx+1)+x0]
			best, from := stateBefore(total, i, j, mx, my)
			came[z][state] = from
			bones[z][state] = bone
			next[state] = best + bone
		}
		total, next = next, total
	}
	last := 0
	for state, v := range total {
		if v > total[last] {
			last = state
		}
	}
	line, share = make([]vec, s.n[2]), make([]float64, s.n[2])
	for z := s.n[2] - 1; z >= 0; z-- {
		line[z] = s.origin.plus(vec{float64(last%mx*columnStride) * s.cell[0], float64(last/mx*columnStride) * s.cell[1], float64(z) * s.cell[2]})
		share[z] = float64(bones[z][last]) / float64((2*rx+1)*(2*ry+1))
		last = int(came[z][last])
	}
	return line, share
}

// sumBone fills sums with the number of bony cells of a height above and to the
// left of every corner, so that a box takes four of them.
func (s *survey) sumBone(z int, sums []float32) {
	nx, plane := s.n[0], s.plane(z)
	for y := range s.n[1] {
		var row float32
		for x := range nx {
			if s.bony(plane, x, y) {
				row++
			}
			sums[(y+1)*(nx+1)+x+1] = sums[y*(nx+1)+x+1] + row
		}
	}
}

// stateBefore is the best of the places around i and j of the height before, less
// what the move costs, and its number.
func stateBefore(total []float32, i, j, mx, my int) (best float32, from int32) {
	best = float32(math.Inf(-1))
	for b := max(0, j-1); b <= min(my-1, j+1); b++ {
		for a := max(0, i-1); a <= min(mx-1, i+1); a++ {
			move := columnMove * float32((a-i)*(a-i)+(b-j)*(b-j))
			if v := total[b*mx+a] - move; v > best {
				best, from = v, int32(b*mx+a) // #nosec G115 -- a few thousand states
			}
		}
	}
	return best, from
}
