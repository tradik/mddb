package main

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// volLoads is a load that counts its calls and hands out a memory that can be
// checked for being given back.
type volLoads struct {
	calls, held atomic.Int32
	err         error
	wait        chan struct{} // nil: do not wait
}

// want checks how often it was called and how much of it is held.
func (l *volLoads) want(t *testing.T, name string, calls, held int32) {
	t.Helper()
	if l.calls.Load() != calls || l.held.Load() != held {
		t.Errorf("%s: %d calls, %d held, want %d and %d", name, l.calls.Load(), l.held.Load(), calls, held)
	}
}

func (l *volLoads) load(ctx context.Context) ([]uint16, func(), error) {
	l.calls.Add(1)
	if l.wait != nil {
		select {
		case <-l.wait:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	if l.err != nil {
		return nil, nil, l.err
	}
	l.held.Add(1)
	return []uint16{7}, func() { l.held.Add(-1) }, nil
}

var volKey = dicomVolumeKey{"vol|docs|a|", "1"}

func volUse(t *testing.T, c *dicomVolumeCache, key dicomVolumeKey, l *volLoads) (release func()) {
	t.Helper()
	values, release, err := c.use(t.Context(), key, l.load)
	if err != nil || values[0] != 7 {
		t.Fatalf("%v, %v", values, err)
	}
	return release
}

// A volume is decoded once, stays while it is used and for a time after it.
func TestDicomVolumeStaysForATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, l := &dicomVolumeCache{}, &volLoads{}
		first, second := volUse(t, c, volKey, l), volUse(t, c, volKey, l)
		first()
		time.Sleep(2 * dicomVolumeIdle)
		second()
		time.Sleep(dicomVolumeIdle / 2)
		volUse(t, c, volKey, l)()
		time.Sleep(dicomVolumeIdle * 3 / 4)
		synctest.Wait()
		l.want(t, "used again in time", 1, 1)
		time.Sleep(dicomVolumeIdle)
		synctest.Wait()
		l.want(t, "unused", 1, 0)
		if len(c.kept) != 0 {
			t.Error("an unused volume is still kept")
		}
	})
}

// The decoding goes on when the one who asked for it leaves.
func TestDicomVolumeOfARequestThatLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, l := &dicomVolumeCache{}, &volLoads{wait: make(chan struct{})}
		ctx, cancel := context.WithCancel(t.Context())
		go cancel()
		if _, _, err := c.use(ctx, volKey, l.load); !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
		close(l.wait)
		volUse(t, c, volKey, l)()
		l.want(t, "after the first one left", 1, 1)
		c.forget("")
	})
}

func TestDicomVolumeThatFails(t *testing.T) {
	c, l := &dicomVolumeCache{}, &volLoads{err: errVolumeChanged}
	if _, _, err := c.use(t.Context(), volKey, l.load); !errors.Is(err, errVolumeChanged) || len(c.kept) != 0 {
		t.Errorf("%v, %d kept", err, len(c.kept))
	}
	l.err = nil
	volUse(t, c, volKey, l)()
	c.forget("")
	l.want(t, "forgotten", 2, 0)
}

// A volume that is forgotten while it is decoded or read goes with its last
// reader.
func TestDicomVolumeForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, l := &dicomVolumeCache{}, &volLoads{wait: make(chan struct{})}
		go func() {
			synctest.Wait()
			c.forget("vol|docs|a|")
			close(l.wait)
		}()
		release := volUse(t, c, volKey, l)
		l.want(t, "while it is read", 1, 1)
		if len(c.kept) != 0 {
			t.Error("a forgotten volume is found")
		}
		release()
		synctest.Wait()
		l.want(t, "after its last reader", 1, 0)
		volUse(t, c, volKey, l)()
		c.forget("vol|other|")
		if len(c.kept) != 1 {
			t.Error("a volume of another collection was forgotten")
		}
		c.forget("vol|docs|")
	})
}

// Who needs memory gets that of the volumes nobody reads, oldest first, and of
// the others as soon as they are read.
func TestDicomVolumeMakesRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, l := &dicomVolumeCache{}, &volLoads{}
		other := dicomVolumeKey{"vol|docs|b|", "1"}
		volUse(t, c, volKey, l)()
		synctest.Wait()
		time.Sleep(time.Second)
		volUse(t, c, other, l)()
		synctest.Wait()
		if !c.dropIdle() || c.kept[volKey] != nil || c.kept[other] == nil {
			t.Errorf("%v", c.kept)
		}
		release := volUse(t, c, other, l)
		if c.dropIdle() {
			t.Error("a volume that is being read was dropped")
		}
		c.want(1)
		release()
		synctest.Wait()
		l.want(t, "wanted by another", 2, 0)
	})
}

func TestDicomVolumeLoadsPerCaller(t *testing.T) {
	c, l := &dicomVolumeCache{}, &volLoads{}
	ctx := context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
	var releases []func()
	for range dicomVolumeLoads.perCaller {
		release, err := dicomVolumeLoads.take(ctx)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	if _, _, err := c.use(ctx, volKey, l.load); dicomErrorStatus(err) != http.StatusTooManyRequests {
		t.Errorf("%v", err)
	}
	l.want(t, "refused", 0, 0)
	for _, release := range releases {
		release()
	}
}
