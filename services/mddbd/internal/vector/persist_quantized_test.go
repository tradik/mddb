package vector

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

// The quantized index through a checkpoint file: what is read back answers
// as what was written, and what does not belong to the stored vectors or to
// the collection's quantization is left for Add.

// persistQuantized is a fresh index that quantizes every collection as qt.
func persistQuantized(qt QuantizationType) *QuantizedVectorIndex {
	return NewQuantizedVectorIndex(func(string) QuantizationType { return qt })
}

// persistQuantizedFile checkpoints vecs quantized as qt and reads the file.
func persistQuantizedFile(t *testing.T, qt QuantizationType, vecs map[string][]float32) (*QuantizedVectorIndex, *Checkpoint) {
	t.Helper()
	idx := persistQuantized(qt)
	persistFill(t, map[string]VectorSearcher{"quantized": idx}, "c", vecs)
	cp, info, _ := persistWrite(t, map[string]VectorSearcher{"quantized": idx}, "c")
	if !reflect.DeepEqual(info.Sections, []string{"quantized"}) || cp.Sections() != 1 {
		t.Fatalf("sections %v", info.Sections)
	}
	return idx, cp
}

func TestPersistQuantizedRoundTrip(t *testing.T) {
	// More vectors than one goroutine matches, and more than a block of
	// items; an odd dimension packs int4's last byte half full. The widest
	// payload does not fit in a shared block.
	for _, size := range []struct{ n, dim int }{{5000, 13}, {3, quantArenaBytes / 4}} {
		vecs := persistVecs(size.n, size.dim, 11)
		for _, qt := range []QuantizationType{QuantInt8, QuantInt4} {
			orig, cp := persistQuantizedFile(t, qt, vecs)
			loaded := persistQuantized(qt)
			missing, err := cp.Restore("quantized", loaded, vecs)
			if err != nil || len(missing) != 0 {
				t.Fatalf("%s: %v, missing %d", qt, err, len(missing))
			}
			if !reflect.DeepEqual(loaded.collections["c"].vectors, orig.collections["c"].vectors) {
				t.Fatalf("%s: what was read is not what was written", qt)
			}
			// It counts as built, and the next write moves the stamp.
			before := loaded.PersistStamp("c")
			if err := loaded.Add("c", "new", vecs["d0"]); err != nil {
				t.Fatal(err)
			}
			if before == 0 || loaded.PersistStamp("c") <= before {
				t.Fatalf("%s: stamps %d, %d", qt, before, loaded.PersistStamp("c"))
			}
		}
	}
}

// A payload appended to must not run into the next one in its block.
func TestPersistQuantizedPayloadsAreSeparate(t *testing.T) {
	_, cp := persistQuantizedFile(t, QuantInt8, persistVecs(10, 8, 12))
	for _, en := range cp.sections["quantized"].(*quantizedSection).entries {
		if len(en.item.Data) != 8 || cap(en.item.Data) != 8 {
			t.Fatalf("%s: len %d cap %d", en.id, len(en.item.Data), cap(en.item.Data))
		}
	}
}

func TestPersistQuantizedReportsWhatItMissed(t *testing.T) {
	vecs := persistVecs(200, 8, 13)
	_, cp := persistQuantizedFile(t, QuantInt8, vecs)
	stored := map[string][]float32{"late": persistVecs(1, 8, 14)["d0"], "empty": {}}
	for id, v := range vecs {
		stored[id] = v
	}
	stored["d1"] = persistVecs(1, 8, 15)["d0"]
	delete(stored, "d2")
	loaded := persistQuantized(QuantInt8)
	missing, err := cp.Restore("quantized", loaded, stored)
	if err != nil || !reflect.DeepEqual(missing, []string{"d1", "empty", "late"}) {
		t.Fatalf("%v, missing %v", err, missing)
	}
	if loaded.CollectionSize("c") != len(vecs)-2 {
		t.Fatalf("holds %d", loaded.CollectionSize("c"))
	}
}

// Entries stand on their own: a collection that grew many times over since
// the checkpoint still uses all of them. A section most of whose entries are
// gone is refused.
func TestPersistQuantizedCoverage(t *testing.T) {
	vecs := persistVecs(100, 8, 16)
	_, cp := persistQuantizedFile(t, QuantInt8, vecs)
	grown := persistVecs(1000, 8, 17)
	for id, v := range vecs {
		grown["old-"+id], grown[id] = grown[id], v
	}
	loaded := persistQuantized(QuantInt8)
	if missing, err := cp.Restore("quantized", loaded, grown); err != nil || len(missing) != len(grown)-100 {
		t.Fatalf("grown: %v, missing %d", err, len(missing))
	}
	few := map[string][]float32{}
	for id, v := range vecs {
		if len(few) < 49 {
			few[id] = v
		}
	}
	loaded = persistQuantized(QuantInt8)
	if _, err := cp.Restore("quantized", loaded, few); !errors.Is(err, ErrCheckpointStale) || loaded.HasCollection("c") {
		t.Fatalf("mostly gone: %v", err)
	}
}

// The collection's quantization changed while the server was down.
func TestPersistQuantizedAfterAConfigurationChange(t *testing.T) {
	vecs := persistVecs(100, 8, 18)
	for _, c := range []struct{ was, now QuantizationType }{
		{QuantInt8, QuantNone}, {QuantInt4, QuantNone}, {QuantInt8, QuantInt4}, {QuantInt4, QuantInt8},
	} {
		_, cp := persistQuantizedFile(t, c.was, vecs)
		loaded := persistQuantized(c.now)
		if _, err := cp.Restore("quantized", loaded, vecs); !errors.Is(err, ErrCheckpointStale) {
			t.Errorf("%s to %s: %v", c.was, c.now, err)
		}
		if len(loaded.Collections()) != 0 {
			t.Errorf("%s to %s: installed %v", c.was, c.now, loaded.Collections())
		}
	}
}

// A collection switched while the server ran holds both types. The ones in
// the old type are not written, so the next start quantizes them again.
func TestPersistQuantizedMixedTypes(t *testing.T) {
	qt := QuantInt8
	idx := NewQuantizedVectorIndex(func(string) QuantizationType { return qt })
	vecs := persistVecs(20, 8, 19)
	for id, v := range vecs {
		if id == "d3" {
			continue
		}
		if err := idx.Add("c", id, v); err != nil {
			t.Fatal(err)
		}
	}
	qt = QuantInt4
	if err := idx.Add("c", "d3", vecs["d3"]); err != nil {
		t.Fatal(err)
	}
	cp, _, _ := persistWrite(t, map[string]VectorSearcher{"quantized": idx}, "c")
	missing, err := cp.Restore("quantized", persistQuantized(QuantInt4), vecs)
	if err != nil || len(missing) != 19 {
		t.Fatalf("%v, missing %d", err, len(missing))
	}
	// An entry of the old type in a file is not covered either.
	section := cp.sections["quantized"].(*quantizedSection)
	old := &storedQuantized{QuantizedVector: *QuantizeFloat32(vecs["d4"], QuantInt8), fingerprint: vectorFingerprint(vecs["d4"])}
	section.entries = append(section.entries, quantizedEntry{id: "d4", item: old})
	loaded := persistQuantized(QuantInt4)
	missing, err = cp.Restore("quantized", loaded, vecs)
	if err != nil || len(missing) != 19 || loaded.CollectionSize("c") != 1 {
		t.Fatalf("%v, missing %d, holds %d", err, len(missing), loaded.CollectionSize("c"))
	}
	// Quantization turned off: nothing is worth writing.
	qt = QuantNone
	if idx.persistSnapshot("c") != nil {
		t.Fatal("a collection that is not quantized any more was captured")
	}
}

// The embedding worker may add a vector while the startup load reads the
// checkpoint. The load read the store before that and does not know it.
func TestPersistQuantizedRestoreKeepsLiveWrites(t *testing.T) {
	vecs := persistVecs(50, 8, 20)
	_, cp := persistQuantizedFile(t, QuantInt8, vecs)
	loaded := persistQuantized(QuantInt8)
	for _, id := range []string{"live", "d0"} {
		if err := loaded.Add("c", id, vecs["d7"]); err != nil {
			t.Fatal(err)
		}
	}
	before := loaded.PersistStamp("c")
	if missing, err := cp.Restore("quantized", loaded, vecs); err != nil || len(missing) != 0 {
		t.Fatalf("%v, missing %d", err, len(missing))
	}
	if loaded.CollectionSize("c") != 51 || loaded.PersistStamp("c") <= before {
		t.Fatalf("holds %d, stamp %d after %d", loaded.CollectionSize("c"), loaded.PersistStamp("c"), before)
	}
}

// A vector holding NaN or infinity has no usable calibration. It must not
// make the whole file unreadable.
func TestPersistQuantizedSkipsUnusableCalibration(t *testing.T) {
	vecs := persistVecs(20, 4, 21)
	vecs["nan"] = []float32{float32(math.NaN()), 1, 2, 3}
	vecs["inf"] = []float32{1, float32(math.Inf(1)), 2, 3}
	vecs["constant"] = []float32{2, 2, 2, 2}
	_, cp := persistQuantizedFile(t, QuantInt8, vecs)
	missing, err := cp.Restore("quantized", persistQuantized(QuantInt8), vecs)
	if err != nil || !reflect.DeepEqual(missing, []string{"inf", "nan"}) {
		t.Fatalf("%v, missing %v", err, missing)
	}
}

func TestPersistQuantizedCraftedSectionsAreRefused(t *testing.T) {
	type entry struct {
		id         string
		code       byte
		lo, hi     float32
		dims, size uint32
		data       int
	}
	good := entry{"b", 1, 0, 1, 4, 4, 4}
	with := func(change func(*entry)) []entry {
		e := good
		change(&e)
		return []entry{e}
	}
	nan := float32(math.NaN())
	cases := map[string]struct {
		count   uint64
		entries []entry
	}{
		"count":           {1 << 40, nil},
		"cut":             {2, []entry{good}},
		"type":            {1, with(func(e *entry) { e.code = 3 })},
		"no dimensions":   {1, with(func(e *entry) { e.dims, e.size, e.data = 0, 0, 0 })},
		"dimensions":      {1, with(func(e *entry) { e.dims, e.size = 1<<31, 1<<31 })},
		"payload size":    {1, with(func(e *entry) { e.size = 3 })},
		"int4 size":       {1, with(func(e *entry) { e.code = 2 })},
		"payload missing": {1, with(func(e *entry) { e.dims, e.size = 1<<20, 1<<20 })},
		"nan min":         {1, with(func(e *entry) { e.lo = nan })},
		"nan max":         {1, with(func(e *entry) { e.hi = nan })},
		"infinite":        {1, with(func(e *entry) { e.hi = float32(math.Inf(1)) })},
		"reversed":        {1, with(func(e *entry) { e.lo = 2 })},
		"duplicate":       {2, []entry{good, good}},
		"unsorted":        {2, append([]entry{good}, with(func(e *entry) { e.id = "a" })...)},
	}
	build := func(count uint64, entries []entry) error {
		_, err := persistDecode(persistFrame(PersistFormatVersion, persistPayload(func(e *persistEncoder) {
			persistHead(e)
			e.u8(persistKindQuantized)
			e.str("quantized")
			e.u64(count)
			for _, en := range entries {
				e.str(en.id)
				e.u64(7)
				e.u8(en.code)
				e.f32s([]float32{en.lo, en.hi})
				e.u32(en.dims)
				e.u32(en.size)
				e.bytes(make([]byte, en.data))
			}
			e.u8(persistKindEnd)
		})))
		return err
	}
	if err := build(1, []entry{good}); err != nil {
		t.Fatalf("a good section: %v", err)
	}
	for name, c := range cases {
		if err := build(c.count, c.entries); !errors.Is(err, ErrCheckpointCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A section with no entries is well formed and covers nothing.
	if _, err := persistQuantized(QuantInt8).persistRestore("c", &quantizedSection{}, persistVecs(2, 2, 1)); !errors.Is(err, ErrCheckpointStale) {
		t.Errorf("empty section: %v", err)
	}
}

func TestPersistQuantizedStamp(t *testing.T) {
	idx := persistQuantized(QuantInt8)
	if idx.persistSnapshot("c") != nil {
		t.Fatal("captured a collection it never saw")
	}
	if err := idx.Add("c", "a", []float32{1, 2}); err != nil {
		t.Fatal(err)
	}
	idx.Remove("c", "nope")
	idx.Remove("none", "a")
	if got := idx.PersistStamp("c"); got != 1 {
		t.Fatalf("stamp %d after one write", got)
	}
	idx.Remove("c", "a")
	if got := idx.PersistStamp("c"); got != 2 {
		t.Fatalf("stamp %d after a removal", got)
	}
	if idx.persistSnapshot("c") != nil {
		t.Fatal("captured an empty collection")
	}
}

// A checkpoint is encoded with no lock held while the index is written to.
func TestPersistQuantizedWritesDuringACheckpoint(t *testing.T) {
	vecs := persistVecs(300, 16, 22)
	idx := persistQuantized(QuantInt8)
	persistFill(t, map[string]VectorSearcher{"quantized": idx}, "c", vecs)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			for id, v := range vecs {
				select {
				case <-stop:
					return
				default:
				}
				idx.Remove("c", id)
				_ = idx.Add("c", id, v)
			}
		}
	}()
	for range 20 {
		cp, _, _ := persistWrite(t, map[string]VectorSearcher{"quantized": idx}, "c")
		if missing, err := cp.Restore("quantized", persistQuantized(QuantInt8), vecs); err != nil || len(missing) > 1 {
			t.Errorf("%v, missing %d", err, len(missing))
		}
		time.Sleep(time.Millisecond)
	}
	close(stop)
	<-done
}
