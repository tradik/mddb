package aorta

import (
	"context"
	"math"
)

// surveyCellMm is about the side of a cell of the survey.
const surveyCellMm = 2.5

// survey is the whole series in cells along the axes of the patient. The
// vertebral column and the vessel are looked for in it.
type survey struct {
	n      [3]int
	cell   [3]float64
	origin vec // the middle of the first cell
	values []int16
	// soft is the most frequent value of soft tissue, bone the value from which
	// a cell counts as bone.
	soft, bone float64
}

// plane is the cells of one height.
func (s *survey) plane(z int) []int16 { return s.values[z*s.n[0]*s.n[1] : (z+1)*s.n[0]*s.n[1]] }

// at is the value at a place of a height, linear between the 4 cells around it.
func (s *survey) at(plane []int16, x, y float64) float64 {
	x, y = (x-s.origin[0])/s.cell[0], (y-s.origin[1])/s.cell[1]
	if !(x >= 0 && y >= 0 && x < float64(s.n[0]-1) && y < float64(s.n[1]-1)) {
		return airValue
	}
	ix, iy := int(x), int(y)
	x, y = x-float64(ix), y-float64(iy)
	i := iy*s.n[0] + ix
	near := float64(plane[i]) + x*(float64(plane[i+1])-float64(plane[i]))
	i += s.n[0]
	far := float64(plane[i]) + x*(float64(plane[i+1])-float64(plane[i]))
	return near + y*(far-near)
}

// band is a range of values in HU.
type band struct{ low, high float64 }

// ray is the distance in mm from a place, up to reach, where the values leave the
// blood, NaN when they do not. hu is the value it starts with.
func (s *survey) ray(plane []int16, x, y float64, d [2]float64, hu float64, blood band, reach float64) float64 {
	x, y = (x-s.origin[0])/s.cell[0], (y-s.origin[1])/s.cell[1]
	dx, dy := d[0]/s.cell[0], d[1]/s.cell[1]
	// Outside the scan there is air, so a ray ends there at the latest.
	inside := min(stepsInside(x, dx, float64(s.n[0]-1)), stepsInside(y, dy, float64(s.n[1]-1)))
	n := s.n[0]
	for r := 1.0; r <= min(reach, inside); r++ {
		px, py := x+r*dx, y+r*dy
		ix, iy := int(px), int(py)
		px, py = px-float64(ix), py-float64(iy)
		i := iy*n + ix
		v := (float64(plane[i])*(1-px)+float64(plane[i+1])*px)*(1-py) + (float64(plane[i+n])*(1-px)+float64(plane[i+n+1])*px)*py
		before := hu
		if hu = v; v < blood.low || v > blood.high {
			return r - 1 + clamped((max(blood.low, min(blood.high, v))-before)/(v-before), 0, 1)
		}
	}
	if inside < reach {
		return math.Floor(inside)
	}
	return math.NaN()
}

// stepsInside is how many steps lead from a place to the border of 0 to size, short of
// it so that there is a cell behind.
func stepsInside(from, step, size float64) float64 {
	switch {
	case from < 0 || from >= size:
		return 0
	case step > 0:
		return math.Nextafter((size-from)/step, 0) - 1e-6
	case step < 0:
		return -from / step
	}
	return math.Inf(1)
}

// height is z of a plane in mm.
func (s *survey) height(z int) float64 { return s.origin[2] + float64(z)*s.cell[2] }

// layout sizes the cells so that every one of them gets voxels.
func (s *survey) layout(series Series, a affine) {
	low, high := a.origin, a.origin
	for corner := range 8 {
		p := a.place(
			float64(corner&1*(series.Dims.Slices-1)), float64(corner>>1&1*(series.Dims.Rows-1)), float64(corner>>2*(series.Dims.Columns-1)))
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
		}
	}
	for axis := range s.n {
		s.cell[axis] = surveyCellMm
		for _, step := range a.steps {
			s.cell[axis] = max(s.cell[axis], math.Abs(step[axis]))
		}
		s.n[axis] = int((high[axis]-low[axis])/s.cell[axis]) + 1
	}
	s.origin = low
}

func newSurvey(ctx context.Context, series Series, a affine) (*survey, error) {
	s := &survey{}
	s.layout(series, a)
	count := s.n[0] * s.n[1] * s.n[2]
	s.values = make([]int16, count)
	sums, counts := make([]int32, count), make([]int32, count)
	raw := make([]int16, series.Dims.Rows*series.Dims.Columns)
	for slice := range series.Dims.Slices {
		if err := readSlice(ctx, series, slice, raw); err != nil {
			return nil, err
		}
		s.addSlice(series, a, slice, raw, sums, counts)
	}
	for i, n := range counts {
		s.values[i] = airValue
		if n > 0 {
			s.values[i] = int16(sums[i] / n) // #nosec G115 -- a mean of int16 values
		}
	}
	s.thresholds()
	return s, nil
}

// addSlice adds the values of a slice to the sums of the cells they lie in, and
// counts them.
func (s *survey) addSlice(series Series, a affine, slice int, raw []int16, sums, counts []int32) {
	// Of voxels much smaller than a cell a part is enough.
	stride := func(spacing float64) int { return max(1, int(surveyCellMm/2/spacing)) }
	rows, columns := stride(series.Spacing.Row), stride(series.Spacing.Column)
	for row := 0; row < series.Dims.Rows; row += rows {
		start := a.place(float64(slice), float64(row), 0).minus(s.origin)
		for column := 0; column < series.Dims.Columns; column += columns {
			p := start.plus(a.steps[2].times(float64(column)))
			x, y, z := int(p[0]/s.cell[0]+0.5), int(p[1]/s.cell[1]+0.5), int(p[2]/s.cell[2]+0.5)
			if x >= s.n[0] || y >= s.n[1] || z >= s.n[2] {
				continue
			}
			i := (z*s.n[1]+y)*s.n[0] + x
			sums[i] += int32(raw[row*series.Dims.Columns+column])
			counts[i]++
		}
	}
}

const (
	// softLow and softHigh enclose muscle and organs in every CT, with contrast
	// agent or without.
	softLow, softHigh = 10, 120
	// boneAboveSoft leads from soft tissue to bone.
	boneAboveSoft = 130
	fatValue      = -100
	lungValue     = -600
)

// thresholds takes the values of this scan from its own soft tissue, since
// tube voltage and contrast agent move them.
func (s *survey) thresholds() {
	var histogram [softHigh - softLow + 1]int
	for _, v := range s.values {
		if v >= softLow && v <= softHigh {
			histogram[v-softLow]++
		}
	}
	best := 0
	for i, n := range histogram {
		if n > histogram[best] {
			best = i
		}
	}
	s.soft = float64(best + softLow)
	s.bone = s.soft + boneAboveSoft
}
