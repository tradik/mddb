package wall

import (
	"context"
	"errors"
	"testing"

	"mddb/internal/segment"
)

// lateCancel reports a cancellation after some looks at it.
type lateCancel struct {
	context.Context
	left chan struct{}
}

// looking is a context that is cancelled after n looks.
func looking(n int) *lateCancel {
	c := &lateCancel{Context: context.Background(), left: make(chan struct{}, n)}
	for range n {
		c.left <- struct{}{}
	}
	return c
}

func (c *lateCancel) Err() error {
	select {
	case <-c.left:
		return nil
	default:
		return context.Canceled
	}
}

func TestCancellationAtEveryStage(t *testing.T) {
	p := hips()
	p.high = 100
	p.holes = []hole{{angle: 40, z: 75, width: 24, length: 24, sacWidth: 40, sacLength: 40, height: 17}}
	s := p.scan(supine, segment.Spacing{Slice: 4, Row: 3, Column: 3}, wide)
	looks := func(n int) (used int) {
		ctx := looking(n)
		w, err := Analyse(ctx, s, Options{})
		if n < plenty && !errors.Is(err, context.Canceled) || n == plenty && err != nil || (err == nil) != (w != nil) {
			t.Fatalf("after %d looks: a result %v with the error %v", n, w != nil, err)
		}
		return n - len(ctx.left)
	}
	// Whatever the number of looks that find nothing, the next one ends it.
	const stops = 2
	enough := looks(plenty)
	for i := range stops {
		looks(i * enough / stops / 2)
	}
	looks(enough - 1)
}

// plenty is more looks at a context than any stage takes.
const plenty = 100000

func TestOpeningsAreCancelled(t *testing.T) {
	a := ready(t, with(fatHernia()))
	ctx := looking(plenty)
	if err := a.openings(ctx); err != nil || len(a.wall.PlacesToReview) != 1 {
		t.Fatalf("%v, suggested %+v", err, a.wall.PlacesToReview)
	}
	// The last look is before the only place is measured.
	for _, n := range []int{0, plenty - len(ctx.left) - 1} {
		a.wall = &Wall{}
		if err := a.openings(looking(n)); !errors.Is(err, context.Canceled) || len(a.wall.PlacesToReview) != 0 {
			t.Errorf("after %d looks: %v", n, err)
		}
	}
}

func TestGroinsAreCancelled(t *testing.T) {
	a := ready(t, hips())
	ctx := looking(plenty)
	a.wall = &Wall{}
	if err := a.openings(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.measure(looking(0)); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	// As many looks as the openings take, and none for the groins.
	for looks := plenty - len(ctx.left); len(ctx.left) > looks; {
		<-ctx.left
	}
	if err := a.measure(ctx); !errors.Is(err, context.Canceled) || a.wall.Groin.Left != nil {
		t.Errorf("got %v with the groin %+v", err, a.wall.Groin)
	}
}

func TestStagesAreCancelled(t *testing.T) {
	a := ready(t, plain())
	for name, stage := range map[string]func(context.Context) error{
		"expected course": func(ctx context.Context) error { _, err := newBaseline(ctx, a.Planes, a.tones); return err },
		"layer":           func(ctx context.Context) error { return a.sheet.findEdge(ctx, a.tones) },
	} {
		t.Run(name, func(t *testing.T) {
			stopped := 0
			for n := 0; ; n += 15 {
				err := stage(looking(n))
				if err == nil {
					break
				}
				if stopped++; !errors.Is(err, context.Canceled) {
					t.Fatalf("after %d looks: %v", n, err)
				}
			}
			if stopped < 2 {
				t.Errorf("stopped %d times", stopped)
			}
		})
	}
}

func TestPreparationIsCancelled(t *testing.T) {
	p := plain()
	a := ready(t, p)
	used := func(stage func(context.Context) error) int {
		ctx := looking(plenty)
		if err := stage(ctx); err != nil {
			t.Fatal(err)
		}
		return plenty - len(ctx.left)
	}
	prepare := func(ctx context.Context) error {
		again := *a
		return again.prepare(ctx, p.scan(supine, usual, wide))
	}
	all := used(prepare)
	edge := used(func(ctx context.Context) error { return a.sheet.findEdge(ctx, a.tones) })
	// The first stage finds the expected course, the last one the layer, and the one
	// before it reads the wall.
	for _, n := range []int{0, all - 1, all - edge - 1} {
		if err := prepare(looking(n)); !errors.Is(err, context.Canceled) {
			t.Errorf("after %d looks: %v", n, err)
		}
	}
}
