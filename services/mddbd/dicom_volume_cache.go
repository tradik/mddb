package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Decoded volumes in memory. An image in another plane than the stored one
// needs a line of every slice, so scrolling would decode a whole series for
// each image. A series is decoded once instead and kept while it is looked at.
//
// The memory is part of dicomMaskMemory. Whoever needs that memory gets it: a
// volume that no request is reading is dropped at once (takeDicomMemory). A
// volume is found by the digests of its slices, so one of replaced slices is
// never used, and it is dropped when its pixels are replaced or deleted, here,
// on the leader or by a restore. Its slices were checked against their digests
// when they were read (dicom_volume_load.go).

// dicomVolumeRetrySeconds is when a request may be tried again that was refused
// for the number of series being decoded.
const dicomVolumeRetrySeconds = 2

// dicomVolumeIdle is how long a volume stays that nobody looks at: long enough
// to study one image and scroll on. A variable only so a test need not wait.
var dicomVolumeIdle = 2 * time.Minute

// dicomVolumeLoads bounds the series being decoded at the same time: one takes
// several processors for about a second. A viewer with two series side by side
// asks for two.
var dicomVolumeLoads = callerLimit{
	total: 4, perCaller: 2,
	full: &dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomVolumeRetrySeconds,
		message: "the server is reading as many series as it can: try again shortly"},
	callerFull: &dicomError{status: http.StatusTooManyRequests, retryAfter: dicomVolumeRetrySeconds,
		message: "you are opening as many series as one user may at the same time: try again shortly"},
}

// dicomVolumes holds the volumes of the server.
var dicomVolumes dicomVolumeCache

// dicomVolumeKey names a volume by the start of its keys in the store and the
// digest of its content.
type dicomVolumeKey struct{ stored, digest string }

type dicomVolumeCache struct {
	mu   sync.Mutex
	kept map[dicomVolumeKey]*dicomVolume
	// wanted counts the requests waiting for memory: a volume is dropped as
	// soon as nobody reads it while there are any.
	wanted int
}

// dicomVolume is a decoded series, or one being decoded until ready is closed.
type dicomVolume struct {
	ready chan struct{}
	// values are the stored values of all slices; err is why there are none.
	values []uint16
	err    error
	// free gives the memory back; nil when there is none.
	free func()
	// users are the requests reading it, and the goroutine that decodes it.
	users    int
	lastUsed time.Time
	idle     *time.Timer
}

// use returns the volume of key, decoding it with load when it is not there.
// Requests for the same volume wait for one decoding, which goes on when they
// leave: a viewer that scrolls gives up on requests and asks for the next. The
// values are valid until release is called.
func (c *dicomVolumeCache) use(ctx context.Context, key dicomVolumeKey, load dicomVolumeLoad) (values []uint16, release func(), err error) {
	v, err := c.enter(ctx, key, load)
	if err != nil {
		return nil, nil, err
	}
	release = func() { c.leave(key, v) }
	select {
	case <-v.ready:
		err = v.err
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		release()
		return nil, nil, err
	}
	return v.values, release, nil
}

// enter finds the volume, or starts decoding it, and counts the caller as user.
func (c *dicomVolumeCache) enter(ctx context.Context, key dicomVolumeKey, load dicomVolumeLoad) (*dicomVolume, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.kept[key]
	if v == nil {
		done, err := dicomVolumeLoads.take(ctx)
		if err != nil {
			return nil, err
		}
		if c.kept == nil {
			c.kept = map[dicomVolumeKey]*dicomVolume{}
		}
		v = &dicomVolume{ready: make(chan struct{}), users: 1}
		c.kept[key] = v
		go func() {
			defer done()
			c.fill(key, v, load)
		}()
	}
	v.users++
	if v.idle != nil {
		v.idle.Stop()
	}
	return v, nil
}

// fill decodes the volume. One that failed is not kept.
func (c *dicomVolumeCache) fill(key dicomVolumeKey, v *dicomVolume, load dicomVolumeLoad) {
	ctx, cancel := context.WithTimeout(context.Background(), dicomVolumeLoadTime)
	defer cancel()
	values, free, err := load(ctx)
	c.mu.Lock()
	v.values, v.free, v.err = values, free, err
	if err != nil {
		c.drop(key, v)
	}
	c.mu.Unlock()
	close(v.ready)
	c.leave(key, v)
}

// leave ends a use. The last one starts the time after which the volume goes.
func (c *dicomVolumeCache) leave(key dicomVolumeKey, v *dicomVolume) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v.users--
	if v.users > 0 {
		return
	}
	if c.kept[key] != v || c.wanted > 0 {
		c.drop(key, v)
		return
	}
	v.lastUsed = time.Now()
	v.idle = time.AfterFunc(dicomVolumeIdle, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if v.users == 0 {
			c.drop(key, v)
		}
	})
}

// drop forgets a volume and gives back its memory, or leaves that to its last
// user. The caller holds mu.
func (c *dicomVolumeCache) drop(key dicomVolumeKey, v *dicomVolume) {
	if c.kept[key] == v {
		delete(c.kept, key)
	}
	if v.users > 0 {
		return
	}
	if v.idle != nil {
		v.idle.Stop()
	}
	if v.free != nil {
		v.free()
	}
	v.values, v.free = nil, nil
}

// forget drops the volumes whose keys in the store start with prefix, all of
// them for an empty one. It is called after the change to the store is
// committed: a volume being decoded meanwhile is not kept either.
func (c *dicomVolumeCache) forget(prefix string) {
	dicomAnalyses.forget(prefix) // results measured in the same pixels
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, v := range c.kept {
		if strings.HasPrefix(key.stored, prefix) {
			c.drop(key, v)
		}
	}
}

// dropIdle drops the volume that has not been used for longest and says whether
// there was one.
func (c *dicomVolumeCache) dropIdle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	var oldest dicomVolumeKey
	var found *dicomVolume
	for key, v := range c.kept {
		if v.users == 0 && (found == nil || v.lastUsed.Before(found.lastUsed)) {
			oldest, found = key, v
		}
	}
	if found == nil {
		return false
	}
	c.drop(oldest, found)
	return true
}

// want changes the number of requests waiting for memory.
func (c *dicomVolumeCache) want(change int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wanted += change
}
