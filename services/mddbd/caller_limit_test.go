package main

import (
	"errors"
	"sync"
	"testing"
)

func TestCallerLimit(t *testing.T) {
	full, callerFull := errors.New("full"), errors.New("caller full")
	l := &callerLimit{total: 3, perCaller: 2, full: full, callerFull: callerFull}
	take := func(name string, want error) func() {
		t.Helper()
		ctx := t.Context()
		if name != "" {
			ctx = asContext(&JWTClaims{Username: name})
		}
		release, err := l.take(ctx)
		if !errors.Is(err, want) {
			t.Fatalf("%q: %v, want %v", name, err, want)
		}
		return release
	}
	first := take("a", nil)
	take("a", nil)
	take("a", callerFull)
	take("b", nil)
	take("b", full)
	first()
	first() // counts once
	last := take("b", nil)
	take("c", full)
	last()
	// Without authentication there are no callers to tell apart.
	l = &callerLimit{total: 3, perCaller: 1, full: full, callerFull: callerFull}
	releases := []func(){take("", nil), take("", nil), take("", nil)}
	take("", full)
	for _, release := range releases {
		release()
	}
	if l.inUse != 0 || len(l.held) != 0 {
		t.Errorf("left: %d, %v", l.inUse, l.held)
	}

	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			if release, err := l.take(t.Context()); err == nil {
				release()
			}
		})
	}
	all.Wait()
	if l.inUse != 0 {
		t.Errorf("left: %d", l.inUse)
	}
}
