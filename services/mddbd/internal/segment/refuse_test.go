package segment

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
)

func TestGrowSeedErrors(t *testing.T) {
	dims := Dims{Slices: 10, Rows: 10, Columns: 10}
	s := newScene(dims, paint(ball(Voxel{5, 5, 5}, 3)))
	for _, seed := range []Voxel{{-1, 5, 5}, {10, 5, 5}, {5, -1, 5}, {5, 10, 5}, {5, 5, -1}, {5, 5, 10}} {
		_, _, err := Grow(t.Context(), dims, s, tissueFrom(Voxel{5, 5, 5}, seed))
		wantError(t, err, ErrSeedOutside)
	}
	opts := tissueFrom(Voxel{5, 5, 5})
	opts.Box.Rows = Range{0, 5}
	_, _, err := Grow(t.Context(), dims, s, opts)
	wantError(t, err, ErrSeedOutside)
	_, report, err := Grow(t.Context(), dims, s, tissueFrom(Voxel{5, 5, 5}, Voxel{0, 0, 0}))
	wantError(t, err, ErrSeedOutOfRange)
	if report.Min != 50 || report.Max != 150 {
		t.Errorf("report %+v has no range", report)
	}
}

func TestGrowRefusesInvalidOptions(t *testing.T) {
	valid := Dims{Slices: 4, Rows: 4, Columns: 4}
	for name, test := range map[string]struct {
		dims   Dims
		change func(*Options)
	}{
		"no slices":             {Dims{0, 4, 4}, func(*Options) {}},
		"too many columns":      {Dims{4, 4, MaxDimension + 1}, func(*Options) {}},
		"no seed":               {valid, func(o *Options) { o.Seeds = nil }},
		"negative tolerance":    {valid, func(o *Options) { o.Tolerance = -1 }},
		"empty range":           {valid, func(o *Options) { o.Min = o.Max + 1 }},
		"negative radius":       {valid, func(o *Options) { o.OpeningRadius = -1 }},
		"large radius":          {valid, func(o *Options) { o.OpeningRadius = MaxOpeningRadius + 1 }},
		"negative limit":        {valid, func(o *Options) { o.MaxVoxels = -1 }},
		"negative fraction":     {valid, func(o *Options) { o.MaxBorderFraction = -0.1 }},
		"negative work":         {valid, func(o *Options) { o.MaxWork = -1 }},
		"negative memory":       {valid, func(o *Options) { o.MaxBytes = -1 }},
		"fraction above 1":      {valid, func(o *Options) { o.MaxBorderFraction = 1.1 }},
		"fraction not a number": {valid, func(o *Options) { o.MaxBorderFraction = math.NaN() }},
		"box before volume":     {valid, func(o *Options) { o.Box.Slices = Range{-1, 3} }},
		"box beyond volume":     {valid, func(o *Options) { o.Box.Rows = Range{0, 5} }},
		"box without columns":   {valid, func(o *Options) { o.Box.Columns = Range{2, 2} }},
	} {
		opts := tissueFrom(Voxel{1, 1, 1})
		test.change(&opts)
		_, _, err := Grow(t.Context(), test.dims, newScene(test.dims, nil), opts)
		if !errors.Is(err, ErrOptions) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

// Every slice read can fail or find the context cancelled, whatever step asks
// for it.
func TestGrowStopsOnReadErrorsAndCancellation(t *testing.T) {
	dims := Dims{Slices: 16, Rows: 24, Columns: 60}
	left, right := Voxel{7, 12, 12}, Voxel{7, 12, 36}
	bridge := block(Box{Range{7, 8}, Range{12, 13}, Range{12, 37}})
	value := paint(union(ball(left, 5), ball(right, 7), bridge))
	broken := errors.New("broken")
	for _, tolerance := range []int{0, 20} {
		opts := tissueFrom(left)
		opts.Tolerance, opts.OpeningRadius = tolerance, 1
		complete := newScene(dims, value)
		mustGrow(t, complete, opts)
		total := 0
		for _, times := range complete.reads {
			total += times
		}
		for failing := range total {
			t.Run(fmt.Sprintf("tolerance %d read %d", tolerance, failing), func(t *testing.T) {
				reads := 0
				s := newScene(dims, value)
				s.before = func(int) error {
					if reads++; reads > failing {
						return broken
					}
					return nil
				}
				mask, _, err := Grow(t.Context(), dims, s, opts)
				if wantError(t, err, broken); mask != nil {
					t.Error("mask returned with an error")
				}

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				reads = 0
				s.before = func(int) error {
					if reads++; reads > failing {
						cancel()
					}
					return nil
				}
				mask, _, err = Grow(ctx, dims, s, opts)
				if err == nil && failing < total-1 || err != nil && !errors.Is(err, context.Canceled) {
					t.Errorf("mask %v, error %v", mask, err)
				}
			})
		}
	}
}

// expiring is a context that ends after a number of looks at it.
type expiring struct {
	context.Context

	left int
}

func (e *expiring) Err() error {
	if e.left--; e.left < 0 {
		return context.DeadlineExceeded
	}
	return nil
}

// Whichever check notices the end of the context, Grow reports it.
func TestGrowReportsEveryExpiry(t *testing.T) {
	dims, left, _, all := twoBlobs()
	opts := tissueFrom(left)
	opts.OpeningRadius = 2
	for looks := 0; ; looks++ {
		mask, _, err := Grow(&expiring{t.Context(), looks}, dims, newScene(dims, paint(all)), opts)
		if err == nil {
			if looks < 3*dims.Slices {
				t.Errorf("only %d looks at the context", looks)
			}
			return
		}
		if wantError(t, err, context.DeadlineExceeded); mask != nil {
			t.Fatal("mask returned with an error")
		}
	}
}
