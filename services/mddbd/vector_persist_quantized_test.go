package main

import (
	"os"
	"reflect"
	"testing"

	"mddb/internal/metrics"
	vec "mddb/internal/vector"
)

// SRCH-023 follow-up: a disk-only collection's quantized index is read
// back from its checkpoint at start instead of being quantized again.

// restartQuantized drops every in-memory index and what the server knew
// about its checkpoints, as a new process starts, after writing them as
// a clean stop does. The disk-only collection's only populated index is
// the quantized one.
func restartQuantized(t *testing.T, s *Server, stop bool) {
	t.Helper()
	if stop {
		s.stopCheckpoints()
	}
	s.VectorIndex = vec.NewVectorIndex()
	s.QuantizedVecIndex = vec.NewQuantizedVectorIndex(func(collection string) vec.QuantizationType {
		cfg, ok := s.CollectionManager.Get(collection)
		if !ok || cfg.Quantization == "" {
			return vec.QuantNone
		}
		return vec.ParseQuantization(cfg.Quantization)
	})
	s.QuantizedVecIndex.SetReady()
	s.VectorSearchers = newVectorSearchers(s.VectorIndex, s.QuantizedVecIndex, 10)
	s.vectorLoad.persist.mu.Lock()
	s.vectorLoad.persist.state = nil
	s.vectorLoad.persist.loop = nil
	s.vectorLoad.persist.mu.Unlock()
}

func TestVectorPersistDiskOnlyReadsQuantizedCheckpoint(t *testing.T) {
	t.Setenv("MDDB_VECTOR_INDEX_PERSIST", "true")
	s, cleanup := newHandlerTestServer(t)
	t.Cleanup(func() {
		s.stopCheckpoints()
		s.closeCollectionFiles()
		cleanup()
		_ = os.RemoveAll(s.Path + ".ann")
		_ = os.RemoveAll(collectionDir(s.Path))
	})
	s.Metrics = metrics.NewMetrics(true, nil)
	if err := s.CollectionManager.Set("docs", &CollectionConfig{
		Type: "default", Quantization: "int8", DiskOnlyVectors: true,
	}); err != nil {
		t.Fatal(err)
	}
	putPersistVectors(t, s, "docs", 0, 200, 3)

	loadAndTrain(t, s)
	if !s.QuantizedVecIndex.HasCollection("docs") {
		t.Fatal("the disk-only collection is not in the quantized index")
	}
	before := s.QuantizedVecIndex.Search("docs", persistQuery, 10, -1, nil)
	restartQuantized(t, s, true)

	if _, err := os.Stat(s.annIndexPath("docs")); err != nil {
		t.Fatalf("no checkpoint after a clean stop: %v", err)
	}
	loadAndTrain(t, s)

	st := s.vectorLoad.persist.status("docs")
	if st == nil || st.Source != annFromDisk || st.CaughtUp != 0 || st.Indexes["quantized"] != annFromDisk {
		t.Fatalf("second load: %+v", st)
	}
	if s.QuantizedVecIndex.CollectionSize("docs") != 200 {
		t.Fatalf("quantized index holds %d", s.QuantizedVecIndex.CollectionSize("docs"))
	}
	if n := s.VectorIndex.CollectionSize("docs"); n != 0 {
		t.Fatalf("a disk-only collection holds %d float32 vectors", n)
	}
	if after := s.QuantizedVecIndex.Search("docs", persistQuery, 10, -1, nil); !reflect.DeepEqual(before, after) {
		t.Fatalf("answers changed:\n%v\n%v", before, after)
	}
}
