package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	vec "mddb/internal/vector"
)

// SRCH-023 for quantized collections: their int8 or int4 vectors are read
// back at start, for a disk-only collection as the only index it has.

// configureQuantized sets a collection's quantization.
func configureQuantized(t *testing.T, s *Server, quantization string, diskOnly bool) {
	t.Helper()
	if err := s.CollectionManager.Set("docs", &CollectionConfig{
		Type: "default", Quantization: quantization, DiskOnlyVectors: diskOnly,
	}); err != nil {
		t.Fatal(err)
	}
}

// quantizedServer is a server whose collection "docs" holds 200 vectors and
// is quantized as given, loaded once and stopped cleanly.
func quantizedServer(t *testing.T, quantization string, diskOnly bool) *Server {
	t.Helper()
	s := persistServer(t, map[string]int{"docs": 200})
	configureQuantized(t, s, quantization, diskOnly)
	loadAndTrain(t, s)
	restart(t, s, true)
	return s
}

// checkpointSections are the indexes in the collection's file.
func checkpointSections(t *testing.T, s *Server) (sections []string, vectors uint64) {
	t.Helper()
	cp, err := vec.ReadCheckpoint(s.annIndexPath("docs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hnsw", "ivf", "opq", "pq", "quantized", "sq", "sq4"} {
		if cp.Has(name) {
			sections = append(sections, name)
		}
	}
	return sections, cp.Meta.Vectors
}

func TestVectorPersistDiskOnlyReadsItsCheckpoint(t *testing.T) {
	for _, quantization := range []string{"int8", "int4"} {
		t.Run(quantization, func(t *testing.T) {
			s := persistServer(t, map[string]int{"docs": 200})
			configureQuantized(t, s, quantization, true)
			loadAndTrain(t, s)
			if st := s.vectorLoad.persist.status("docs"); st == nil || st.Source != annRebuilt || len(st.Indexes) != 1 {
				t.Fatalf("first load: %+v", st)
			}
			before := s.QuantizedVecIndex.Search("docs", persistQuery, 10, -1, nil)
			restart(t, s, true)
			if sections, vectors := checkpointSections(t, s); !reflect.DeepEqual(sections, []string{"quantized"}) || vectors != 200 {
				t.Fatalf("written: %v of %d vectors", sections, vectors)
			}

			loadAndTrain(t, s)
			st := s.vectorLoad.persist.status("docs")
			if st.Source != annFromDisk || st.CaughtUp != 0 || !reflect.DeepEqual(st.Indexes, map[string]string{"quantized": annFromDisk}) {
				t.Fatalf("second load: %+v", st)
			}
			if h := s.annHealth(); h["fromDisk"] != 1 || h["rebuilt"] != 0 {
				t.Fatalf("health: %v", h)
			}
			if n := s.VectorIndex.CollectionSize("docs"); n != 0 {
				t.Fatalf("a disk-only collection holds %d float32 vectors", n)
			}
			if after := s.QuantizedVecIndex.Search("docs", persistQuery, 10, -1, nil); !reflect.DeepEqual(before, after) {
				t.Fatalf("answers changed:\n%v\n%v", before, after)
			}
			// The file is still current: the next stop writes nothing.
			s.checkpointDue(true)
			if got := s.vectorLoad.persist.status("docs"); got.Checkpoint != nil {
				t.Fatalf("written again: %+v", got.Checkpoint)
			}
			// It stays while the collection has vectors and goes with it.
			s.sweepCheckpoints(map[string]int{"docs": 200})
			if _, err := os.Stat(s.annIndexPath("docs")); err != nil {
				t.Fatal(err)
			}
			s.QuantizedVecIndex.DropCollection("docs")
			s.checkpointDue(true)
			if _, err := os.Stat(s.annIndexPath("docs")); !os.IsNotExist(err) {
				t.Fatalf("a dropped collection kept its checkpoint: %v", err)
			}
		})
	}
}

func TestVectorPersistDiskOnlyCatchesUp(t *testing.T) {
	s := quantizedServer(t, "int8", true)
	putPersistVectors(t, s, "docs", 200, 210, 2)
	loadAndTrain(t, s)
	st := s.vectorLoad.persist.status("docs")
	if st.Source != annFromDisk || st.CaughtUp != 10 || s.QuantizedVecIndex.CollectionSize("docs") != 210 {
		t.Fatalf("%+v, holds %d", st, s.QuantizedVecIndex.CollectionSize("docs"))
	}
	s.checkpointDue(false)
	if _, vectors := checkpointSections(t, s); vectors != 210 {
		t.Fatalf("written again with %d vectors", vectors)
	}
}

func TestVectorPersistDiskOnlyStats(t *testing.T) {
	// The single layout's stats snapshot lists the collection at once.
	t.Setenv("MDDB_STORAGE_LAYOUT", "single")
	s := quantizedServer(t, "int8", true)
	loadAndTrain(t, s)
	rec := httptest.NewRecorder()
	s.handleVectorStats(rec, httptest.NewRequest(http.MethodGet, "/v1/vector-stats", nil))
	var stats struct {
		Collections map[string]struct {
			DiskOnly         bool           `json:"diskOnlyVectors"`
			IndexPersistence *annCollection `json:"indexPersistence"`
		} `json:"collections"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	c := stats.Collections["docs"]
	if !c.DiskOnly || c.IndexPersistence == nil || c.IndexPersistence.Source != annFromDisk ||
		c.IndexPersistence.Indexes["quantized"] != annFromDisk {
		t.Fatalf("%s", rec.Body.String())
	}
}

// A collection that is quantized but keeps its float32 vectors has every
// index in the file.
func TestVectorPersistQuantizedCollectionReadsEveryIndex(t *testing.T) {
	s := quantizedServer(t, "int8", false)
	loadAndTrain(t, s)
	st := s.vectorLoad.persist.status("docs")
	if st.Source != annFromDisk || st.CaughtUp != 0 || len(st.Indexes) != 7 || !st.current {
		t.Fatalf("%+v", st)
	}
	// One write counts once towards MDDB_VECTOR_INDEX_CHECKPOINT_CHANGES,
	// though both HNSW and the quantized index count it.
	before := s.indexStamp("docs")
	for range 5 {
		if err := s.indexChunk("docs", "k1", persistQuery, false); err != nil {
			t.Fatal(err)
		}
	}
	after := s.indexStamp("docs")
	if hnsw := s.VectorSearchers["hnsw"].(vec.Persistable).PersistStamp("docs"); after.sum <= before.sum || after.writes != hnsw {
		t.Fatalf("%+v then %+v, hnsw %d", before, after, hnsw)
	}
}

// What the configuration was changed to while the server was down decides
// which parts of the checkpoint are used; the file is then written again
// without what no longer applies.
func TestVectorPersistAfterAConfigurationChange(t *testing.T) {
	all := []string{"hnsw", "ivf", "opq", "pq", "sq", "sq4"}
	cases := map[string]struct {
		was, now         string
		wasDisk, nowDisk bool
		source, reason   string
		quantized        int
		sections         []string
	}{
		"quantization off":  {was: "int8", source: annFromDisk, sections: all},
		"disk-only off":     {was: "int8", wasDisk: true, source: annRebuilt, reason: "hnsw", sections: all},
		"int8 to int4":      {was: "int8", now: "int4", wasDisk: true, nowDisk: true, source: annRebuilt, reason: "int4", quantized: 200, sections: []string{"quantized"}},
		"becomes disk-only": {was: "int8", now: "int8", nowDisk: true, source: annFromDisk, quantized: 200, sections: []string{"quantized"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := quantizedServer(t, c.was, c.wasDisk)
			configureQuantized(t, s, c.now, c.nowDisk)
			loadAndTrain(t, s)
			st := s.vectorLoad.persist.status("docs")
			if st.Source != c.source || !strings.Contains(st.Reason, c.reason) {
				t.Fatalf("%+v", st)
			}
			if got := s.QuantizedVecIndex.CollectionSize("docs"); got != c.quantized || s.QuantizedVecIndex.HasCollection("docs") != (c.quantized > 0) {
				t.Fatalf("the quantized index holds %d", got)
			}
			if _, ran, err := s.readySearcher("docs", "flat"); err != nil || ran != "flat" {
				t.Fatalf("%v %s", err, ran)
			}
			s.checkpointDue(false)
			if sections, _ := checkpointSections(t, s); !reflect.DeepEqual(sections, c.sections) {
				t.Fatalf("written again with %v", sections)
			}
		})
	}
}

func TestVectorPersistCountsWithoutAQuantizedIndex(t *testing.T) {
	s := persistServer(t, map[string]int{"docs": 5})
	loadAndTrain(t, s)
	s.QuantizedVecIndex = nil
	if got := s.indexedVectors("docs"); got != 5 {
		t.Fatalf("%d vectors", got)
	}
}
