package wall

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// memory is a series in memory.
type memory struct {
	dims   segment.Dims
	values []int16
	failAt int // the slice whose reading fails, -1 for none
}

var errRead = errors.New("the slice cannot be read")

func (m *memory) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if index == m.failAt {
		return errRead
	}
	size := m.dims.Rows * m.dims.Columns
	copy(dst, m.values[index*size:(index+1)*size])
	return ctx.Err()
}

// drawn holds the values of phantoms drawn before. Drawing takes a good part of
// the time of the tests.
var drawn sync.Map

// scan draws the phantom as a series, inside a field of the given half width.
func (p *phantom) scan(directions [3]Vec, spacing segment.Spacing, field float64) Series {
	low, high := Vec{-field, -124, p.low}, Vec{field, 124, p.high}
	s := Series{Spacing: spacing, RowDirection: directions[0], ColumnDirection: directions[1], SliceDirection: directions[2], Modality: "CT"}
	extent := func(d Vec, step float64) int {
		return int(math.Abs(d[0]*(high[0]-low[0])+d[1]*(high[1]-low[1])+d[2]*(high[2]-low[2])) / step)
	}
	s.Dims = segment.Dims{Slices: extent(directions[2], spacing.Slice), Rows: extent(directions[1], spacing.Row), Columns: extent(directions[0], spacing.Column)}
	for axis := range 3 {
		s.Origin[axis] = low[axis]
		if directions[0][axis]+directions[1][axis]+directions[2][axis] < 0 {
			s.Origin[axis] = high[axis]
		}
	}
	key := fmt.Sprintf("%+v %v %v %v", *p, directions, spacing, field)
	if known, ok := drawn.Load(key); ok {
		s.Reader = &memory{dims: s.Dims, failAt: -1, values: slices.Clone(known.([]int16))}
		return s
	}
	m := &memory{dims: s.Dims, failAt: -1, values: make([]int16, s.Dims.Slices*s.Dims.Rows*s.Dims.Columns)}
	// A slice shows the mean over its thickness.
	parts := max(1, int(math.Round(spacing.Slice)))
	var group sync.WaitGroup
	for slice := range s.Dims.Slices {
		group.Go(func() {
			// A copy for each slice: under the race detector, reads of shared memory
			// slow each other down.
			own := *p
			own.holes = slices.Clone(p.holes)
			random := rand.New(rand.NewPCG(1, uint64(slice))) //nolint:gosec // G404: noise of a test picture
			out := m.values[slice*s.Dims.Rows*s.Dims.Columns:]
			for row := range s.Dims.Rows {
				for column := range s.Dims.Columns {
					var sum float64
					for part := range parts {
						off := (float64(part)+0.5)/float64(parts) - 0.5
						var at Vec
						for axis := range at {
							at[axis] = s.Origin[axis] + (float64(slice)+off)*spacing.Slice*directions[2][axis] +
								float64(row)*spacing.Row*directions[1][axis] + float64(column)*spacing.Column*directions[0][axis]
						}
						sum += own.value(at)
					}
					out[row*s.Dims.Columns+column] = int16(math.Round(max(-1000, sum/float64(parts)+p.noise*random.NormFloat64())))
				}
			}
		})
	}
	group.Wait()
	drawn.Store(key, slices.Clone(m.values))
	s.Reader = m
	return s
}

// column is a vertebral column with the drawn places.
func (p *phantom) column() *spine.Spine {
	s := &spine.Spine{LabelsCertain: true}
	for i, name := range []string{"L5", "L4", "L3", "L2", "L1", "T12", "T11", "T10", "T9"} {
		s.Vertebrae = append(s.Vertebrae, spine.Vertebra{Label: name, DepthMm: 34, Centre: Place{Mm: Vec{0, 52, 60 + 35*float64(i)}}})
	}
	return s
}

const wide = 170.0

// results holds what analysed gave before, by phantom.
var results sync.Map

// analysed is the result for a person on the back. Tests share it and do not
// change it.
func analysed(t *testing.T, p *phantom) *Wall {
	t.Helper()
	key := fmt.Sprintf("%+v", *p)
	if known, ok := results.Load(key); ok {
		return known.(*Wall)
	}
	w, err := Analyse(t.Context(), p.scan(supine, usual, wide), Options{Spine: p.column()})
	if err != nil {
		t.Fatal(err)
	}
	results.Store(key, w)
	return w
}

// at is the suggestion on a side, "" for the midline.
func at(t *testing.T, w *Wall, side string) *PlaceToReview {
	t.Helper()
	for i := range w.PlacesToReview {
		if w.PlacesToReview[i].Side == side {
			return &w.PlacesToReview[i]
		}
	}
	t.Fatalf("nothing is suggested at the side %q: %+v", side, w.PlacesToReview)
	return nil
}

// holdsTruth checks that a value is close to the truth and that its error covers
// the difference.
func holdsTruth(t *testing.T, name string, v Value, truth, tolerance float64) {
	t.Helper()
	off := math.Abs(v.Value - truth)
	if off > tolerance {
		t.Errorf("%s is %.2f, want %.2f ± %.2f", name, v.Value, truth, tolerance)
	}
	if v.Uncertainty == nil || off > v.Uncertainty.PlusMinus {
		t.Errorf("%s is %.2f with the error %+v, which does not hold %.2f", name, v.Value, v.Uncertainty, truth)
	}
}

// prepared holds the analyses that ready made, by phantom.
var prepared sync.Map

// ready is an analysis with its landmarks and the layer, before measuring. Every
// call gives a copy that the test may change.
func ready(t *testing.T, p *phantom) *analysis {
	t.Helper()
	key := fmt.Sprintf("%+v", *p)
	known, ok := prepared.Load(key)
	if !ok {
		known = prepareNew(t, p)
		prepared.Store(key, known)
	}
	a := *known.(*analysis)
	base, sheet := *a.base, *a.sheet
	base.valid = slices.Clone(base.valid)
	sheet.baseline = &base
	sheet.hu, sheet.seen, sheet.skipped = slices.Clone(sheet.hu), slices.Clone(sheet.seen), slices.Clone(sheet.skipped)
	sheet.edge, sheet.top, sheet.radius = slices.Clone(sheet.edge), slices.Clone(sheet.top), slices.Clone(sheet.radius)
	sheet.middle = slices.Clone(sheet.middle)
	a.base, a.sheet, a.wall = &base, &sheet, &Wall{}
	return &a
}

func prepareNew(t *testing.T, p *phantom) *analysis {
	t.Helper()
	s := p.scan(supine, usual, wide)
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	opts, err := Options{}.resolve()
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{opts: opts, sliceMm: usual.Slice, voxelMm: usual.Row}
	if a.Planes, err = trunk.NewPlanes(t.Context(), s, g, trunk.Everything); err != nil {
		t.Fatal(err)
	}
	if err := a.prepare(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	return a
}
