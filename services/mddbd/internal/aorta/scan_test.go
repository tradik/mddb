package aorta

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"sync"
	"testing"

	"mddb/internal/segment"
)

// TestMain keeps two processors busy: with the race detector and coverage all
// goroutines write the same counters, and more of them only wait for each other.
func TestMain(m *testing.M) {
	runtime.GOMAXPROCS(2)
	os.Exit(m.Run())
}

// Ways to lie in the scanner, as directions of columns, rows and slices.
var (
	supine    = [3]vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	prone     = [3]vec{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	feetFirst = [3]vec{{-1, 0, 0}, {0, 1, 0}, {0, 0, -1}}
	sagittal  = [3]vec{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}}
)

// usualSpacing keeps the drawn scans small enough for the race detector.
var usualSpacing = segment.Spacing{Slice: 2, Row: 1.2, Column: 1.2}

// memory is a series in memory.
type memory struct {
	dims   segment.Dims
	values []int16
	// failAt is the slice whose reading fails, -1 for none, and after how many
	// reads that begins.
	failAt, after int
	reads         int
}

var errRead = errors.New("the slice cannot be read")

func (m *memory) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if m.reads++; index == m.failAt && m.reads > m.after {
		return errRead
	}
	size := m.dims.Rows * m.dims.Columns
	copy(dst, m.values[index*size:(index+1)*size])
	return ctx.Err()
}

// drawn turns a density at every place into a series.
func drawn(value func(vec) float64, noise float64, low, high vec, directions [3]vec, spacing segment.Spacing) Series {
	s := Series{
		Spacing: spacing, RowDirection: Vec(directions[0]), ColumnDirection: Vec(directions[1]), SliceDirection: Vec(directions[2]),
		Modality: "CT", SliceThicknessMm: spacing.Slice,
	}
	extent := func(d vec, step float64) int { return int(math.Abs(d.dot(high.minus(low)))/step) + 1 }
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
	parts := max(1, int(math.Round(spacing.Slice/2)))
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

func analysed(t *testing.T, s Series, o Options) *Aorta {
	t.Helper()
	out, err := Analyse(t.Context(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// refused checks that a series is refused for a reason.
func refused(t *testing.T, s Series, o Options, reason string) {
	t.Helper()
	_, err := Analyse(t.Context(), s, o)
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Reason != reason || refusal.Error() == "" {
		t.Errorf("got %v, want a refusal for %s", err, reason)
	}
}

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tolerance) {
		t.Errorf("%s is %.2f, want %.2f ± %.2f", name, got, want, tolerance)
	}
}

// covers fails when the drawn value lies outside the measurement error.
func covers(t *testing.T, name string, got float64, u Uncertainty, drawn float64) {
	t.Helper()
	if !(math.Abs(got-drawn) <= u.PlusMinus) || len(u.Basis) == 0 {
		t.Errorf("%s is %.2f ± %.2f, which leaves out %.2f: %v", name, got, u.PlusMinus, drawn, u.Basis)
	}
}

// onlyKinds fails when anything but the given kinds is marked, or one is missing.
func onlyKinds(t *testing.T, a *Aorta, want ...string) map[string]Review {
	t.Helper()
	got := map[string]Review{}
	for _, r := range a.PlacesToReview {
		got[r.Kind] = r
	}
	expected := map[string]bool{}
	for _, w := range want {
		expected[w] = true
		if _, ok := got[w]; !ok {
			t.Errorf("%s is not marked", w)
		}
	}
	for kind, r := range got {
		if !expected[kind] {
			t.Errorf("%s is marked at stations %d to %d with %v against %v", kind, r.FromStation, r.ToStation, r.Value, r.Threshold)
		}
	}
	return got
}
