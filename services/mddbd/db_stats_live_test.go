package main

import (
	"context"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"

	pb "mddb/proto"
)

// #466: /v1/stats listed only the collections of its snapshot, which on an
// expensive database is the TTL plus one walk old; a collection created since
// was missing although search on it already worked.

// expensiveStats warms the snapshot and makes it look expensive to walk again,
// with a TTL that will not pass during the test.
func expensiveStats(t *testing.T, s *Server) *dbStatsSnapshot {
	t.Helper()
	t.Setenv("MDDB_STATS_TTL", "3600")
	snap := s.dbStats(statsWait())
	if snap == nil {
		t.Fatal("no snapshot")
	}
	s.walks.mu.Lock()
	s.walks.entries[statsKey].took = 2 * cheapWalk
	s.walks.mu.Unlock()
	return snap
}

// waitForWalk waits until the stats snapshot is no longer old.
func waitForWalk(t *testing.T, s *Server, old *dbStatsSnapshot) *dbStatsSnapshot {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		s.walks.mu.Lock()
		cur, _ := s.walks.entries[statsKey].val.(*dbStatsSnapshot)
		s.walks.mu.Unlock()
		if cur != old {
			return cur
		}
	}
	t.Fatal("no walk refreshed the snapshot")
	return nil
}

// holdWalks marks a stats walk as running, or no longer running, so that no
// other one starts.
func holdWalks(s *Server, hold bool) {
	s.walks.mu.Lock()
	defer s.walks.mu.Unlock()
	if hold {
		s.walks.entry(statsKey).running = make(chan struct{})
	} else {
		s.walks.entry(statsKey).running = nil
	}
}

// statsLines is the collections of a /v1/stats answer by name.
func statsLines(t *testing.T, s *Server) (map[string]map[string]any, map[string]any) {
	t.Helper()
	body := statsBody(t, s)
	out := map[string]map[string]any{}
	for _, c := range body["collections"].([]any) {
		line := c.(map[string]any)
		out[line["name"].(string)] = line
	}
	return out, body
}

func TestStatsListACollectionCreatedAfterTheSnapshot(t *testing.T) {
	gs, s, cleanup := newTestGRPCServerFull(t)
	defer cleanup()
	addTestDoc(t, s, "blog", "a", "en", "one", nil)
	old := expensiveStats(t, s)
	holdWalks(s, true) // a long walk in progress: nothing refreshes the counts

	addTestDoc(t, s, "fresh", "a", "en", "indexed after the snapshot", nil)
	lines, body := statsLines(t, s)
	if lines["fresh"] == nil || lines["fresh"]["countsPending"] != true || lines["fresh"]["documentCount"].(float64) != 0 {
		t.Fatalf("a collection created after the snapshot: %v", body)
	}
	if lines["blog"]["countsPending"] != nil || lines["blog"]["documentCount"].(float64) != 1 || body["statsComputedAt"] == "" {
		t.Errorf("a counted collection: %v", body)
	}
	resp, err := gs.Stats(context.Background(), &pb.StatsRequest{})
	if err != nil || len(resp.GetCollections()) != 2 || resp.GetCollections()[1].GetName() != "fresh" {
		t.Errorf("gRPC stats: %v %v", resp, err)
	}
	m, err := NewDirectClient(s).Stats(context.Background())
	if err != nil || len(m.Collections) != 2 || !m.Collections[1].CountsPending || m.StatsComputedAt == "" {
		t.Errorf("MCP stats: %+v %v", m, err)
	}

	// Once no walk runs, the disagreement starts one at once, TTL or not, and
	// its counts follow.
	holdWalks(s, false)
	statsLines(t, s)
	waitForWalk(t, s, old)
	lines, body = statsLines(t, s)
	if lines["fresh"]["countsPending"] != nil || lines["fresh"]["documentCount"].(float64) != 1 {
		t.Errorf("after the walk: %v", body)
	}
}

func TestStatsLeaveOutACollectionDeletedAfterTheSnapshot(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "blog", "a", "en", "one", nil)
	addTestDoc(t, s, "gone", "a", "en", "deleted soon", nil)
	old := expensiveStats(t, s)
	if _, err := s.deleteCollection("gone"); err != nil {
		t.Fatal(err)
	}
	lines, body := statsLines(t, s)
	if lines["gone"] != nil || lines["blog"] == nil || body["totalDocuments"].(float64) != 1 {
		t.Errorf("a deleted collection is still listed: %v", body)
	}
	if snap := waitForWalk(t, s, old); snap.Collections["gone"] != nil {
		t.Errorf("the walk after the delete: %+v", snap.Collections)
	}
}

func TestStatsMarkACollectionFilledAfterTheSnapshot(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	// A revision only: the snapshot lists it with no documents.
	db, err := s.collectionDBForWrite("vec")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(s.BucketNames.Rev).Put([]byte("rev|vec|a|1"), []byte("{}"))
	}); err != nil {
		t.Fatal(err)
	}
	addTestDoc(t, s, "blog", "a", "en", "one", nil)
	if snap := expensiveStats(t, s); snap.Collections["vec"] == nil || snap.Collections["vec"].Documents != 0 {
		t.Fatalf("snapshot: %+v", snap.Collections)
	}
	unchanged, _ := statsLines(t, s)
	if unchanged["vec"] == nil || unchanged["vec"]["countsPending"] != nil {
		t.Errorf("an empty collection the snapshot knows: %v", unchanged["vec"])
	}
	addTestDoc(t, s, "vec", "a", "en", "now with a document", nil)
	lines, body := statsLines(t, s)
	if lines["vec"] == nil || lines["vec"]["countsPending"] != true {
		t.Errorf("a collection filled after the snapshot: %v", body)
	}
}

func TestStatsListLiveCollectionsBeforeTheFirstSnapshot(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "blog", "a", "en", "one", nil)
	t.Setenv("MDDB_STATS_WAIT", "0")
	holdWalks(s, true) // a first walk that never ends
	lines, body := statsLines(t, s)
	if body["statsPending"] != true || lines["blog"] == nil || lines["blog"]["countsPending"] != true || body["statsComputedAt"] != nil {
		t.Errorf("before the first snapshot: %v", body)
	}
	if _, err := NewDirectClient(s).Stats(context.Background()); err == nil {
		t.Error("MCP stats should still report a pending snapshot")
	}
}

func TestLiveCollectionNames(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "a", "1", "en", "one", nil)
	addTestDoc(t, s, "a", "2", "en", "two", nil)
	addTestDoc(t, s, "a2", "1", "en", "a prefix of another name", nil)
	addTestDoc(t, s, "a}", "1", "en", "the seek byte in a name", nil)
	addTestDoc(t, s, "b", "1", "en", "three", nil)
	// A key without a collection segment is skipped, as the walk skips it.
	db, err := s.collectionDBForWrite("b")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error { return tx.Bucket(s.BucketNames.Docs).Put([]byte("nobar"), []byte("x")) }); err != nil {
		t.Fatal(err)
	}
	names, err := s.liveCollectionNames()
	if err != nil || len(names) != 4 || !names["a"] || !names["a2"] || !names["a}"] || !names["b"] {
		t.Errorf("live names: %v %v", names, err)
	}
	if got := string(pastCollection([]byte("doc|a|1"), []byte("a"))); got != "doc|a}" {
		t.Errorf("pastCollection = %q", got)
	}

	// No documents bucket: no names.
	if err := db.Update(func(tx *bolt.Tx) error { return tx.DeleteBucket(s.BucketNames.Docs) }); err != nil {
		t.Fatal(err)
	}
	if names, err := s.liveCollectionNames(); err != nil || names["b"] {
		t.Errorf("without a documents bucket: %v %v", names, err)
	}
}

// A database that cannot be read lists what the snapshot has, as before.
func TestStatsViewWithoutALiveList(t *testing.T) {
	t.Setenv("MDDB_STORAGE_LAYOUT", "single")
	s, cleanup := newHandlerTestServer(t)
	addTestDoc(t, s, "blog", "a", "en", "one", nil)
	if s.dbStats(statsWait()) == nil {
		t.Fatal("no snapshot")
	}
	cleanup()
	view := s.dbStatsView(0)
	if view.Pending || len(view.Collections) != 1 || view.Collections[0].Name != "blog" || view.Collections[0].Pending {
		t.Errorf("view of a closed database: %+v", view)
	}
}
