package spine

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"mddb/internal/segment"
	"sync"
	"testing"
)

// Ways to lie in the scanner, as directions of columns, rows and slices.
var (
	supine    = [3]Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	prone     = [3]Vec{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	onTheSide = [3]Vec{{0, 1, 0}, {-1, 0, 0}, {0, 0, -1}}
	sagittal  = [3]Vec{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}}
)

// memory is a series in memory.
type memory struct {
	dims   segment.Dims
	values []int16
	// failAt is the slice whose reading fails, -1 for none.
	failAt int
}

func (m *memory) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if index == m.failAt {
		return errRead
	}
	size := m.dims.Rows * m.dims.Columns
	copy(dst, m.values[index*size:(index+1)*size])
	return ctx.Err()
}

var errRead = errors.New("the slice cannot be read")

// scan draws the phantom as a series.
func (p *phantom) scan(directions [3]Vec, spacing segment.Spacing) Series {
	low, high := p.build()
	return drawn(p.value, p.noise, Vec{-88, -64, low}, Vec{88, 86, high}, directions, spacing)
}

func drawn(value func(Vec) float64, noise float64, low, high Vec, directions [3]Vec, spacing segment.Spacing) Series {
	s := Series{
		Spacing: spacing, RowDirection: directions[0], ColumnDirection: directions[1], SliceDirection: directions[2], Modality: "CT",
	}
	extent := func(d Vec, step float64) int { return int(math.Abs(d.dot(high.minus(low))) / step) }
	s.Dims = segment.Dims{
		Slices: extent(directions[2], spacing.Slice), Rows: extent(directions[1], spacing.Row), Columns: extent(directions[0], spacing.Column),
	}
	for axis := range 3 {
		s.Origin[axis] = low[axis]
		if directions[0][axis]+directions[1][axis]+directions[2][axis] < 0 {
			s.Origin[axis] = high[axis]
		}
	}
	m := &memory{dims: s.Dims, failAt: -1, values: make([]int16, s.Dims.Slices*s.Dims.Rows*s.Dims.Columns)}
	a, err := newAffine(s)
	if err != nil {
		panic(err)
	}
	// A slice shows the mean over its thickness.
	parts := max(1, int(math.Round(spacing.Slice)))
	var group sync.WaitGroup
	for slice := range s.Dims.Slices {
		group.Go(func() {
			random := rand.New(rand.NewPCG(1, uint64(slice))) //nolint:gosec // G404: noise of a test picture
			out := m.values[slice*s.Dims.Rows*s.Dims.Columns:]
			for row := range s.Dims.Rows {
				start := a.place(float64(slice), float64(row), 0)
				for column := range s.Dims.Columns {
					var sum float64
					for part := range parts {
						at, off := start, (float64(part)+0.5)/float64(parts)-0.5
						for axis := range at {
							at[axis] += off*a.steps[0][axis] + float64(column)*a.steps[2][axis]
						}
						sum += value(at)
					}
					out[row*s.Dims.Columns+column] = int16(math.Round(sum/float64(parts) + noise*random.NormFloat64()))
				}
			}
		})
	}
	group.Wait()
	s.Reader = m
	return s
}

var millimetre = segment.Spacing{Slice: 1, Row: 1, Column: 1}

// analysed measures a phantom that has to be measured.
func analysed(t *testing.T, p *phantom, directions [3]Vec, spacing segment.Spacing) *Spine {
	t.Helper()
	s, err := Analyse(t.Context(), p.scan(directions, spacing), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
