package vector

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// Round trips of the quantized index through a checkpoint file: the
// payloads read back answer exactly as the ones quantized at write, and
// the stored vectors the section does not cover are reported for Add.

// persistQuantized is a fresh int8-quantized index for coll.
func persistQuantized(t *testing.T, qt QuantizationType) *QuantizedVectorIndex {
	t.Helper()
	return NewQuantizedVectorIndex(func(string) QuantizationType { return qt })
}

func TestPersistQuantizedRoundTrip(t *testing.T) {
	const coll = "c"
	for _, qt := range []QuantizationType{QuantInt8, QuantInt4} {
		vecs := persistVecs(300, 12, 11)
		orig := persistQuantized(t, qt)
		for id, v := range vecs {
			if err := orig.Add(coll, id, v); err != nil {
				t.Fatalf("%s add %s: %v", qt, id, err)
			}
		}
		if orig.PersistStamp(coll) == 0 {
			t.Fatalf("%s: no stamp", qt)
		}
		path := filepath.Join(t.TempDir(), coll+".ann")
		info, err := WriteCheckpoint(path, CheckpointMeta{Collection: coll}, map[string]VectorSearcher{"quantized": orig})
		if err != nil || len(info.Sections) != 1 || info.Sections[0] != "quantized" {
			t.Fatalf("%s write: %+v %v", qt, info, err)
		}
		cp, err := ReadCheckpoint(path)
		if err != nil {
			t.Fatalf("%s read: %v", qt, err)
		}

		loaded := persistQuantized(t, qt)
		missing, err := cp.Restore("quantized", loaded, vecs)
		if err != nil || len(missing) != 0 {
			t.Fatalf("%s restore: %v missing %d", qt, err, len(missing))
		}
		if loaded.CollectionSize(coll) != len(vecs) {
			t.Fatalf("%s holds %d", qt, loaded.CollectionSize(coll))
		}
		for qid, q := range persistVecs(10, 12, 12) {
			a := orig.Search(coll, q, 10, -1, nil)
			b := loaded.Search(coll, q, 10, -1, nil)
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("%s query %s: %v != %v", qt, qid, a, b)
			}
		}
		// The restored collection counts as built, so the stamp is
		// nonzero and grows on the next write.
		if loaded.PersistStamp(coll) == 0 {
			t.Fatalf("%s: restored collection has no stamp", qt)
		}
		before := loaded.PersistStamp(coll)
		if err := loaded.Add(coll, "new", vecs["d0"]); err != nil {
			t.Fatal(err)
		}
		if loaded.PersistStamp(coll) <= before {
			t.Fatal("add did not move the stamp")
		}
	}
}

func TestPersistQuantizedRestoreReportsWhatItMissed(t *testing.T) {
	const coll = "c"
	vecs := persistVecs(200, 8, 13)
	orig := persistQuantized(t, QuantInt8)
	for id, v := range vecs {
		if err := orig.Add(coll, id, v); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), coll+".ann")
	if _, err := WriteCheckpoint(path, CheckpointMeta{Collection: coll}, map[string]VectorSearcher{"quantized": orig}); err != nil {
		t.Fatal(err)
	}
	cp, err := ReadCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}

	stored := map[string][]float32{}
	for id, v := range vecs {
		stored[id] = v
	}
	// A vector written after the checkpoint, and one replaced: both are
	// left for Add.
	stored["late"] = persistVecs(1, 8, 14)["d0"]
	stored["d1"] = persistVecs(1, 8, 15)["d0"]
	loaded := persistQuantized(t, QuantInt8)
	missing, err := cp.Restore("quantized", loaded, stored)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(missing, []string{"d1", "late"}) {
		t.Fatalf("missing %v", missing)
	}
	if loaded.CollectionSize(coll) != len(vecs)-1 {
		t.Fatalf("holds %d", loaded.CollectionSize(coll))
	}
}

func TestPersistQuantizedRestoreRefusesAnotherCorpus(t *testing.T) {
	const coll = "c"
	orig := persistQuantized(t, QuantInt8)
	for id, v := range persistVecs(100, 8, 16) {
		if err := orig.Add(coll, id, v); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), coll+".ann")
	if _, err := WriteCheckpoint(path, CheckpointMeta{Collection: coll}, map[string]VectorSearcher{"quantized": orig}); err != nil {
		t.Fatal(err)
	}
	cp, err := ReadCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cp.Restore("quantized", persistQuantized(t, QuantInt8), persistVecs(100, 8, 17)); !errors.Is(err, ErrCheckpointStale) {
		t.Fatalf("another corpus: %v", err)
	}
	if _, err := cp.Restore("quantized", persistQuantized(t, QuantInt4), persistVecs(100, 8, 16)); err != nil {
		t.Fatalf("int4 restore of an int8 section must still match: %v", err)
	}
}

func TestPersistQuantizedIgnoresUnquantizedCollections(t *testing.T) {
	const coll = "c"
	idx := persistQuantized(t, QuantNone)
	for id, v := range persistVecs(20, 8, 18) {
		if err := idx.Add(coll, id, v); err != nil {
			t.Fatal(err)
		}
	}
	if idx.PersistStamp(coll) != 0 || idx.HasCollection(coll) {
		t.Fatal("an unquantized collection left a stamp or entries")
	}
	path := filepath.Join(t.TempDir(), coll+".ann")
	info, err := WriteCheckpoint(path, CheckpointMeta{Collection: coll}, map[string]VectorSearcher{"quantized": idx})
	if err != nil || len(info.Sections) != 0 {
		t.Fatalf("%+v %v", info, err)
	}
}
