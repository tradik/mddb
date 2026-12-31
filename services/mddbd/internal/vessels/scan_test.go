package vessels

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"sync"
	"testing"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// TestMain keeps four processors busy: with the race detector and coverage more
// of them mostly wait for each other.
func TestMain(m *testing.M) {
	runtime.GOMAXPROCS(4)
	os.Exit(m.Run())
}

// Ways to lie in the scanner, as directions of columns, rows and slices.
var (
	supine = [3]Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	prone  = [3]Vec{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
)

func cubes(mm float64) segment.Spacing { return segment.Spacing{Slice: mm, Row: mm, Column: mm} }

// memory is a series in memory. Reading a slice fails from the read number
// failAfter on.
type memory struct {
	dims      segment.Dims
	values    []int16
	reads     int
	failAfter int
}

var errRead = errors.New("the slice cannot be read")

func (m *memory) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if m.reads++; m.failAfter > 0 && m.reads > m.failAfter {
		return errRead
	}
	size := m.dims.Rows * m.dims.Columns
	copy(dst, m.values[index*size:(index+1)*size])
	return ctx.Err()
}

// scan draws the phantom. A slice shows the mean over its thickness.
func (p *phantom) scan(directions [3]Vec, spacing segment.Spacing) Series {
	return drawn(p.value, p.noise, Vec{-106, -80, p.low}, Vec{106, 78, p.high}, directions, spacing)
}

func drawn(value func(Vec) float64, noise float64, low, high Vec, directions [3]Vec, spacing segment.Spacing) Series {
	s := Series{
		Spacing: spacing, RowDirection: directions[0], ColumnDirection: directions[1], SliceDirection: directions[2],
		Modality: "CT", SliceThicknessMm: spacing.Slice,
	}
	extent := func(d Vec, step float64) int { return int(math.Abs(trunk.Dot(d, trunk.Minus(high, low)))/step) + 1 }
	s.Dims = segment.Dims{
		Slices: extent(directions[2], spacing.Slice), Rows: extent(directions[1], spacing.Row), Columns: extent(directions[0], spacing.Column),
	}
	for axis := range 3 {
		s.Origin[axis] = low[axis]
		if directions[0][axis]+directions[1][axis]+directions[2][axis] < 0 {
			s.Origin[axis] = high[axis]
		}
	}
	m := &memory{dims: s.Dims, values: make([]int16, s.Dims.Slices*s.Dims.Rows*s.Dims.Columns)}
	g, err := trunk.NewGeometry(s)
	if err != nil {
		panic(err)
	}
	parts := max(1, int(math.Round(spacing.Slice/1.5)))
	var group sync.WaitGroup
	for slice := range s.Dims.Slices {
		group.Go(func() {
			random := rand.New(rand.NewPCG(1, uint64(slice))) //nolint:gosec // G404: noise of a test picture
			out := m.values[slice*s.Dims.Rows*s.Dims.Columns:]
			for i := range s.Dims.Rows * s.Dims.Columns {
				var sum float64
				for part := range parts {
					off := (float64(part)+0.5)/float64(parts) - 0.5
					sum += value(g.Place(float64(slice)+off, float64(i/s.Dims.Columns), float64(i%s.Dims.Columns)))
				}
				out[i] = int16(math.Round(sum/float64(parts) + noise*random.NormFloat64()))
			}
		})
	}
	group.Wait()
	s.Reader = m
	return s
}
