package bodyphantom

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"mddb/internal/segment"
	"mddb/internal/spine"
)

// Lying are the directions of rising columns, rows and slices.
type Lying [3]Vec

// Ways to lie in the scanner, and a stack of coronal slices.
var (
	Supine    = Lying{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	Prone     = Lying{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	LeftDown  = Lying{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}}
	RightDown = Lying{{0, 1, 0}, {-1, 0, 0}, {0, 0, -1}}
	Coronal   = Lying{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}}
)

// Scanner says how a body is scanned.
type Scanner struct {
	Lying   Lying
	Spacing segment.Spacing
	// From and To are the corners of the scanned part; the zero values show all of
	// the body, its arms and the table.
	From, To Vec
	// Parts is into how many a voxel is divided along each side. The value of a
	// voxel is the mean over them.
	Parts int
	// Round is the radius of the scanned field around the middle, 0 without. The
	// rest of the picture is filled with Filling.
	Round   float64
	Filling int16
}

// Memory is a series in memory.
type Memory struct {
	Dims   segment.Dims
	Values []int16
	// FailAt is the slice whose reading fails, -1 for none.
	FailAt int
}

// ErrRead is what a slice that cannot be read gives.
var ErrRead = errors.New("the slice cannot be read")

// ReadSlice delivers one slice.
func (m *Memory) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if index == m.FailAt {
		return ErrRead
	}
	size := m.Dims.Rows * m.Dims.Columns
	copy(dst, m.Values[index*size:(index+1)*size])
	return ctx.Err()
}

// stepsOf are the numbers of columns, rows and slices that fill the scanned part, and
// the ways from one to the next.
func (how *Scanner) stepsOf() (n [3]int, steps [3]Vec) {
	sides := [3]float64{how.Spacing.Column, how.Spacing.Row, how.Spacing.Slice}
	for axis, d := range how.Lying {
		length := 0.0
		for i := range 3 {
			length += math.Abs(d[i]) * (how.To[i] - how.From[i])
			steps[axis][i] = d[i] * sides[axis]
		}
		n[axis] = int(length/sides[axis] + 1e-9)
	}
	return n, steps
}

// originOf is the middle of the first voxel.
func (how *Scanner) originOf(steps *[3]Vec) Vec {
	origin := how.From
	for i := range 3 {
		for axis := range 3 {
			if how.Lying[axis][i] < -0.5 { // the axis that mainly runs along i
				origin[i] = how.To[i]
			}
		}
		for axis := range 3 {
			origin[i] += steps[axis][i] / 2
		}
	}
	return origin
}

// raster places the voxels of a scan.
type raster struct {
	origin Vec
	steps  [3]Vec
}

// place is that of a voxel, moved by a part of its sides.
func (r *raster) place(at, off [3]float64) Vec {
	p := r.origin
	for axis := range 3 {
		for j := range 3 {
			p[j] += (at[axis] + off[axis]) * r.steps[axis][j]
		}
	}
	return p
}

// sum adds up the values of a body at the parts of a voxel.
func (r *raster) sum(b *Body, at [3]float64, parts int) float64 {
	sum := 0.0
	for part := range parts * parts * parts {
		off := func(k int) float64 { return (float64(k%parts)+0.5)/float64(parts) - 0.5 }
		sum += b.value(r.place(at, [3]float64{off(part), off(part / parts), off(part / parts / parts)}))
	}
	return sum
}

// Scan draws the body.
func (b *Body) Scan(how Scanner) spine.Series {
	if how.From == how.To {
		how.From, how.To = Vec{-240, -130, b.Low}, Vec{240, 170, b.High}
	}
	parts := max(1, how.Parts)
	n, steps := how.stepsOf()
	s := spine.Series{
		Modality: "CT", Spacing: how.Spacing, SliceThicknessMm: how.Spacing.Slice, Origin: how.originOf(&steps),
		RowDirection: how.Lying[0], ColumnDirection: how.Lying[1], SliceDirection: how.Lying[2],
		Dims: segment.Dims{Slices: n[2], Rows: n[1], Columns: n[0]},
	}
	m := &Memory{Dims: s.Dims, FailAt: -1, Values: make([]int16, n[0]*n[1]*n[2])}
	middle := Vec{(how.From[0] + how.To[0]) / 2, (how.From[1] + how.To[1]) / 2}
	random := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- noise of a drawn picture that is always the same
	voxels := &raster{origin: s.Origin, steps: steps}
	for i := range m.Values {
		at := [3]float64{float64(i % n[0]), float64(i / n[0] % n[1]), float64(i / (n[0] * n[1]))}
		if p := voxels.place(at, [3]float64{}); how.Round > 0 && math.Hypot(p[0]-middle[0], p[1]-middle[1]) > how.Round {
			m.Values[i] = how.Filling
			continue
		}
		m.Values[i] = int16(math.Round(voxels.sum(b, at, parts)/float64(parts*parts*parts) + b.Noise*random.NormFloat64()))
	}
	s.Reader = m
	return s
}

// MaskOf marks the voxels of a series whose middle lies in what holds.
func MaskOf(s spine.Series, holds func(Vec) bool) *segment.Mask {
	mask, err := segment.NewMask(s.Dims)
	if err != nil {
		panic(err)
	}
	for slice := range s.Dims.Slices {
		for row := range s.Dims.Rows {
			for column := range s.Dims.Columns {
				p := s.Origin
				for i := range p {
					p[i] += float64(slice)*s.Spacing.Slice*s.SliceDirection[i] + float64(row)*s.Spacing.Row*s.ColumnDirection[i] +
						float64(column)*s.Spacing.Column*s.RowDirection[i]
				}
				if holds(p) {
					mask.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
				}
			}
		}
	}
	return mask
}

// Countdown is a context that ends after Left looks at it, to stop a function at
// each place where it can be stopped.
type Countdown struct {
	Left atomic.Int64
}

// Deadline says that the countdown has none.
func (*Countdown) Deadline() (time.Time, bool) { return time.Time{}, false }

// Done is nil: the countdown ends through Err alone.
func (*Countdown) Done() <-chan struct{} { return nil }

// Value finds nothing, as the countdown carries no values.
func (*Countdown) Value(any) any { return nil }

// Err is context.Canceled once the looks are used up.
func (c *Countdown) Err() error {
	if c.Left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}
