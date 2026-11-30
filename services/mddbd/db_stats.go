package main

import (
	"bytes"
	"log/slog"
	"sort"
	"sync"
	"time"

	"mddb/internal/envconf"
)

// Database statistics without the wait (#349).
//
// GET /v1/stats walked the docs, revision and metadata-index buckets on every
// call and then read every document again for a checksum. On a database of a
// few million documents that never finished: the metadata index alone holds
// tens of millions of keys, and the checksum read all of the documents' bytes.
// gRPC Stats, MCP stats and the Prometheus scrape each had their own copy of
// the walk.
//
// They now share one snapshot, computed one walk at a time in a single pass
// that counts and checksums together, and stamped with the database's commit
// counter:
//
//   - no commit since the walk: the snapshot is exact and returned at once;
//   - commits since, and the last walk was cheap (under a second, which is
//     most databases): walk again and wait, so counts stay current as before;
//   - commits since, and walks are expensive: return the snapshot with its
//     age, and refresh it in the background at most every MDDB_STATS_TTL.
//
// A caller with no snapshot at all waits at most MDDB_STATS_WAIT and is told
// the counts are pending if the walk takes longer.
//
// No write invalidates the snapshot: on an expensive database it can be the
// TTL plus one walk old, which on a large and busy one is hours. Which
// collections exist is therefore read live on every stats call
// (db_stats_live.go, #466); only the counts are cached.

// collectionCounts is one collection's line in a snapshot.
type collectionCounts struct {
	Documents   int
	Revisions   int
	MetaIndices int
	Embeddings  int
	Chunks      int
	Checksum    string
	checksum    docSetSum
}

// dbStatsSnapshot is one walk's result.
type dbStatsSnapshot struct {
	Collections map[string]*collectionCounts
	ComputedAt  time.Time
	Took        time.Duration
}

// cheapWalk is how long a walk may take for callers to wait for a fresh one.
const cheapWalk = time.Second

// slowWalk is the walk time worth a line in the log.
var slowWalk = 10 * time.Second

// sortedNames is the snapshot's collection names, sorted.
func (d *dbStatsSnapshot) sortedNames() []string {
	out := make([]string, 0, len(d.Collections))
	for c := range d.Collections {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// walkCache holds the results of expensive whole-database walks (#349):
// /v1/stats, /v1/vector-stats and /v1/storage share it, each under a key.
type walkCache struct {
	mu      sync.Mutex
	entries map[string]*walkEntry
}

type walkEntry struct {
	val        any
	computedAt time.Time
	took       time.Duration
	commits    uint64        // the commit counter when the walk began
	running    chan struct{} // closed when the walk in progress ends
}

// reset forgets every result: after a restore or a replication snapshot the
// database is another one, and a snapshot of the old one described it for
// up to the TTL. A walk in progress finishes into its orphaned entry.
func (c *walkCache) reset() {
	c.mu.Lock()
	c.entries = nil
	c.mu.Unlock()
}

func statsTTL() time.Duration {
	return time.Duration(envconf.Int("MDDB_STATS_TTL", 300)) * time.Second
}

func statsWait() time.Duration {
	return time.Duration(envconf.Int("MDDB_STATS_WAIT", 2)) * time.Second
}

// cachedWalk returns key's newest result, its time, and whether there is
// none yet. Exact when nothing was committed since the walk; walked again and
// waited for (up to wait) when the last walk was cheap; otherwise returned
// as it is while a background walk refreshes it at most every TTL. A failed
// walk keeps the previous result.
func (s *Server) cachedWalk(key string, wait time.Duration, compute func() (any, error)) (any, time.Time, bool) {
	commits := (&serverMetricsStats{s: s}).DBWriteTransactions()
	c := &s.walks
	c.mu.Lock()
	e := c.entry(key)
	if e.val != nil && e.commits == commits {
		val, at := e.val, e.computedAt
		c.mu.Unlock()
		return val, at, false
	}
	cheap := e.val == nil || e.took < cheapWalk
	if cheap || time.Since(e.computedAt) >= statsTTL() {
		s.startWalk(e, commits, compute)
	}
	running, val, at := e.running, e.val, e.computedAt
	c.mu.Unlock()

	if cheap && running != nil && wait > 0 {
		select {
		case <-running:
		case <-time.After(wait):
		}
		c.mu.Lock()
		val, at = e.val, e.computedAt
		c.mu.Unlock()
	}
	return val, at, val == nil
}

// refreshWalk starts a walk of key now unless one is running, whatever the
// TTL: for a change the commit counter cannot tell from any other write, such
// as a collection created or deleted (#466).
func (s *Server) refreshWalk(key string, compute func() (any, error)) {
	commits := (&serverMetricsStats{s: s}).DBWriteTransactions()
	s.walks.mu.Lock()
	s.startWalk(s.walks.entry(key), commits, compute)
	s.walks.mu.Unlock()
}

// entry is key's entry, created on first use. The caller holds c.mu.
func (c *walkCache) entry(key string) *walkEntry {
	if c.entries == nil {
		c.entries = map[string]*walkEntry{}
	}
	e := c.entries[key]
	if e == nil {
		e = &walkEntry{}
		c.entries[key] = e
	}
	return e
}

// startWalk runs compute into e in the background unless a walk of e is
// running already: one walk per key at a time. The caller holds s.walks.mu.
func (s *Server) startWalk(e *walkEntry, commits uint64, compute func() (any, error)) {
	if e.running == nil {
		e.running = make(chan struct{})
		go s.runWalk(e, commits, compute)
	}
}

func (s *Server) runWalk(e *walkEntry, commits uint64, compute func() (any, error)) {
	start := time.Now()
	val, err := compute()
	took := time.Since(start)
	if err != nil {
		slog.Warn("computing database statistics failed", "err", err)
	} else if took > slowWalk {
		slog.Info("database statistics computed", "took", took.Round(time.Second), "nextAfter", statsTTL())
	}
	s.walks.mu.Lock()
	if err == nil {
		e.val, e.computedAt, e.took, e.commits = val, time.Now(), took, commits
	}
	done := e.running
	e.running = nil
	s.walks.mu.Unlock()
	close(done)
}

// statsKey is the counts snapshot's key in the walk cache.
const statsKey = "stats"

// dbStats is the shared counts snapshot, or nil while the first walk runs.
// The stats answers list collections through dbStatsView, which adds the
// ones created since (#466).
func (s *Server) dbStats(wait time.Duration) *dbStatsSnapshot {
	val, _, _ := s.cachedWalk(statsKey, wait, s.computeStats)
	snap, _ := val.(*dbStatsSnapshot)
	return snap
}

// computeStats is walkStats as the walk cache runs it.
func (s *Server) computeStats() (any, error) { return s.walkStats() }

// walkStats counts every collection in one pass.
func (s *Server) walkStats() (*dbStatsSnapshot, error) {
	start := time.Now()
	snap := &dbStatsSnapshot{Collections: map[string]*collectionCounts{}}
	get := func(name []byte) *collectionCounts {
		cc := snap.Collections[string(name)]
		if cc == nil {
			cc = &collectionCounts{}
			snap.Collections[string(name)] = cc
		}
		return cc
	}
	// Each bucket in short read transactions (#350).
	err := s.DBScanAll(s.BucketNames.Docs, nil, func(k, v []byte) bool {
		if name, ok := statsCollection(k); ok {
			cc := get(name)
			cc.Documents++
			// The same checksum as /v1/checksum (doc_checksum.go).
			cc.checksum.add(k, v)
		}
		return true
	})
	count := func(bucket []byte, add func(*collectionCounts)) error {
		return s.DBScanAll(bucket, nil, func(k, _ []byte) bool {
			if name, ok := statsCollection(k); ok {
				add(get(name))
			}
			return true
		})
	}
	if err == nil {
		err = count(s.BucketNames.Rev, func(cc *collectionCounts) { cc.Revisions++ })
	}
	if err == nil {
		err = count(s.BucketNames.IdxMeta, func(cc *collectionCounts) { cc.MetaIndices++ })
	}
	if err != nil {
		return nil, err
	}
	s.addVectorCounts(get)
	for _, cc := range snap.Collections {
		cc.Checksum = cc.checksum.String()
	}
	snap.ComputedAt, snap.Took = time.Now(), time.Since(start)
	return snap, nil
}

// addVectorCounts adds every collection's embeddings and chunks through get.
func (s *Server) addVectorCounts(get func([]byte) *collectionCounts) {
	if s.VectorStore == nil {
		return
	}
	if counts, err := s.VectorStore.CountByCollection(); err == nil {
		for name, n := range counts {
			get([]byte(name)).Embeddings = n
		}
	}
	if counts, err := s.VectorStore.CountChunksByCollection(); err == nil {
		for name, n := range counts {
			get([]byte(name)).Chunks = n
		}
	}
}

// statsCollection is the collection segment of "<tag>|<collection>|...",
// without allocating.
func statsCollection(key []byte) ([]byte, bool) {
	i := bytes.IndexByte(key, '|')
	if i < 0 {
		return nil, false
	}
	rest := key[i+1:]
	j := bytes.IndexByte(rest, '|')
	if j <= 0 {
		return nil, false
	}
	return rest[:j], true
}
