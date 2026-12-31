package spine

import (
	"context"
	"math"
)

// surveyCellMm is about the side of a cell of the survey.
const surveyCellMm = 2.5

// survey is the whole series in cells along the axes of the patient. The column
// is looked for in it, and the ribs, the lungs and the sacrum around it.
type survey struct {
	n      [3]int
	cell   [3]float64
	origin Vec // the middle of the first cell
	values []int16
	// soft is the most frequent value of soft tissue, bone the value from which
	// a voxel counts as bone.
	soft, bone float64
}

func (s *survey) index(x, y, z int) int { return (z*s.n[1]+y)*s.n[0] + x }

// at is the value of the cell at a place.
func (s *survey) at(p Vec) float64 {
	var i [3]int
	for axis := range i {
		i[axis] = int(math.Round((p[axis] - s.origin[axis]) / s.cell[axis]))
		if i[axis] < 0 || i[axis] >= s.n[axis] {
			return airValue
		}
	}
	return float64(s.values[s.index(i[0], i[1], i[2])])
}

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
	// Of voxels much smaller than a cell a part is enough.
	stride := func(spacing float64) int { return max(1, int(surveyCellMm/2/spacing)) }
	rows, columns := stride(series.Spacing.Row), stride(series.Spacing.Column)
	for slice := range series.Dims.Slices {
		if err := readSlice(ctx, series, slice, raw); err != nil {
			return nil, err
		}
		for row := 0; row < series.Dims.Rows; row += rows {
			start := a.place(float64(slice), float64(row), 0).minus(s.origin)
			for column := 0; column < series.Dims.Columns; column += columns {
				p := start.plus(a.steps[2].times(float64(column)))
				x, y, z := int(p[0]/s.cell[0]+0.5), int(p[1]/s.cell[1]+0.5), int(p[2]/s.cell[2]+0.5)
				if x >= s.n[0] || y >= s.n[1] || z >= s.n[2] {
					continue
				}
				i := s.index(x, y, z)
				sums[i] += int32(raw[row*series.Dims.Columns+column])
				counts[i]++
			}
		}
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

const (
	// softLow and softHigh enclose muscle and organs in every CT, with contrast
	// agent or without.
	softLow, softHigh = 10, 120
	// boneAboveSoft leads from soft tissue to bone.
	boneAboveSoft = 130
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
