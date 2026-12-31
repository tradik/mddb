package main

import (
	"context"
	"sync"
)

// callerLimit bounds how many requests of one kind run at the same time, on the
// server and for one caller. It does not wait: a request that waits would hold
// what the limit is there to save.
type callerLimit struct {
	total, perCaller int
	// full and callerFull are the refusals.
	full, callerFull error

	mu    sync.Mutex
	inUse int
	held  map[string]int
}

// take returns full or callerFull when there is no place left. A release that
// is called again does nothing.
func (l *callerLimit) take(ctx context.Context) (release func(), err error) {
	caller := ""
	if claims, ok := GetClaimsFromContext(ctx); ok {
		caller = claims.Username // all API keys of a user count as the user
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case caller != "" && l.held[caller] >= l.perCaller:
		return nil, l.callerFull
	case l.inUse >= l.total:
		return nil, l.full
	}
	if l.held == nil {
		l.held = map[string]int{}
	}
	l.inUse++
	l.held[caller]++
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.inUse--
		if l.held[caller]--; l.held[caller] == 0 {
			delete(l.held, caller)
		}
	}), nil
}
