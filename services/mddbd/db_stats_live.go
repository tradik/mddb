package main

import (
	"bytes"
	"sort"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Which collections stats lists, read live (#466).
//
// The counts come from the snapshot in db_stats.go. On a database where a
// walk is expensive that snapshot is refreshed at most every MDDB_STATS_TTL,
// and only after the walk before it has finished, so it can be hours old; a
// collection created since was missing from /v1/stats although search on it
// already worked. The list of collections is cheap to read (one seek per
// collection, whatever its size), so it is read on every call; the counts
// stay cached, and a collection the snapshot has not counted yet is listed
// with countsPending.

// statsLine is one collection as the stats answers list it.
type statsLine struct {
	Name    string
	Counts  collectionCounts // as of the snapshot
	Pending bool             // holds documents the snapshot did not count
}

// statsView is what the stats answers of every transport share.
type statsView struct {
	Collections []statsLine // sorted by name
	ComputedAt  time.Time   // when the counts were taken
	Pending     bool        // no snapshot yet: no counts at all
}

// dbStatsView lists every collection that holds a document now, read live,
// with the snapshot's counts, plus the snapshot's collections that hold only
// revisions, metadata or vectors. A collection the snapshot counted documents
// for but that holds none now was deleted since and is left out. When the
// live list and the snapshot disagree, a walk starts at once instead of after
// MDDB_STATS_TTL, so the counts follow a created or deleted collection after
// one walk, whichever write path made the change.
func (s *Server) dbStatsView(wait time.Duration) statsView {
	snap := s.dbStats(wait)
	live, err := s.liveCollectionNames()
	if err != nil {
		live = nil // unknown: list what the snapshot has, as before #466
	}
	view := statsView{Pending: snap == nil}
	counted := map[string]*collectionCounts{}
	if snap != nil {
		view.ComputedAt, counted = snap.ComputedAt, snap.Collections
	}
	changed := false
	for name, cc := range counted {
		if live != nil && cc.Documents > 0 && !live[name] {
			changed = true // deleted since the walk
			continue
		}
		pending := live[name] && cc.Documents == 0 // filled since the walk
		changed = changed || pending
		view.Collections = append(view.Collections, statsLine{Name: name, Counts: *cc, Pending: pending})
	}
	for name := range live {
		if counted[name] == nil {
			changed = true // created since the walk
			view.Collections = append(view.Collections, statsLine{Name: name, Pending: true})
		}
	}
	sort.Slice(view.Collections, func(i, j int) bool { return view.Collections[i].Name < view.Collections[j].Name })
	if changed && snap != nil {
		s.refreshWalk(statsKey, s.computeStats)
	}
	return view
}

// liveCollectionNames is every collection holding at least one document, in
// both storage layouts. It reads the documents bucket by seeking from one
// collection to the next: one seek per collection, however many documents
// each holds, and no document is read.
func (s *Server) liveCollectionNames() (map[string]bool, error) {
	names := map[string]bool{}
	err := s.DBViewAll(func(tx *bolt.Tx) error {
		b := tx.Bucket(s.BucketNames.Docs)
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, _ := c.First(); k != nil; {
			name, ok := statsCollection(k)
			if !ok {
				k, _ = c.Next()
				continue
			}
			names[string(name)] = true
			k, _ = c.Seek(pastCollection(k, name))
		}
		return nil
	})
	return names, err
}

// pastCollection is the smallest key after every "<tag>|<name>|..." key:
// "<tag>|<name>}", as '}' is the byte after '|'. name is a slice of key.
func pastCollection(key, name []byte) []byte {
	end := bytes.IndexByte(key, '|') + 1 + len(name)
	return append(append(make([]byte, 0, end+1), key[:end]...), '|'+1)
}
