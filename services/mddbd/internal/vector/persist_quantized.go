package vector

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// The quantized index in a checkpoint (SRCH-023).
//
// QuantizedVectorIndex trains nothing: its payloads are the index. Filling it
// at a start still quantizes every stored vector again. Its section keeps
// each payload and the fingerprint of the float32 vector it was made from,
// so a start hashes the stored vector instead of quantizing it.
//
// Layout, after the section kind and name:
//
//	u64     entries, in ascending key order
//	per entry:
//	  str    document key
//	  u64    fingerprint of the stored float32 vector
//	  u8     quantization type (1 int8, 2 int4, as MarshalQuantizedVector)
//	  u32    min, u32 max (float32 bits: the vector's own calibration)
//	  u32    dims, u32 data length, data bytes
//
// An entry is used when the store holds a vector with its fingerprint and the
// collection is still configured for its quantization type. Quantization is a
// pure function of the vector, so that payload is the one Add would compute.
// The caller adds every other stored vector.

// quantizedEntry is one document's place in a quantized section.
type quantizedEntry struct {
	id   string
	item *storedQuantized
}

// quantizedSnapshot is a quantized collection captured under the read lock.
// It shares the items with the index, which replaces an item and never
// changes one, so they can be read after the lock is released.
type quantizedSnapshot struct {
	entries []quantizedEntry
}

// encode implements snapshotEncoder. The entries are sorted here, with no
// lock held, so the same index always writes the same section.
func (s *quantizedSnapshot) encode(e *persistEncoder) {
	slices.SortFunc(s.entries, func(a, b quantizedEntry) int { return strings.Compare(a.id, b.id) })
	e.u64(uint64(len(s.entries)))
	for _, en := range s.entries {
		e.str(en.id)
		e.u64(en.item.fingerprint)
		e.u8(quantTypeCode(en.item.Type))
		e.u32(math.Float32bits(en.item.Min))
		e.u32(math.Float32bits(en.item.Max))
		e.u32(uint32(en.item.Dims))      // #nosec G115 -- a vector length
		e.u32(uint32(len(en.item.Data))) // #nosec G115 -- at most one byte per dimension
		e.bytes(en.item.Data)
	}
}

// quantTypeCode is the type byte a section writes.
func quantTypeCode(qt QuantizationType) byte {
	if qt == QuantInt4 {
		return 2
	}
	return 1
}

// usableCalibration reports whether a query can be quantized against
// lo..hi: both finite and in order. A vector holding NaN or infinity gives a
// range that is not, and one such range would spoil the calibration of the
// whole collection, so it is neither written nor accepted.
func usableCalibration(lo, hi float32) bool {
	width := hi - lo
	return width >= 0 && width <= math.MaxFloat32
}

// match returns the items that are what Add would make of the vectors the
// store holds now, for a collection configured for qt. Each entry stands on
// its own, so there is no share of the store a section has to cover; but
// when most of its entries are unusable it is refused, because the used ones
// would keep the blocks of the others in memory.
func (s *quantizedSection) match(vectors map[string][]float32, qt QuantizationType) (map[string]*storedQuantized, error) {
	usable := make([]bool, len(s.entries))
	eachRange(len(s.entries), func(from, to int) {
		for i := from; i < to; i++ {
			en := s.entries[i]
			if en.item.Type != qt {
				continue
			}
			v, stored := vectors[en.id]
			usable[i] = stored && len(v) == en.item.Dims && vectorFingerprint(v) == en.item.fingerprint
		}
	})
	matched := 0
	for _, ok := range usable {
		if ok {
			matched++
		}
	}
	if matched == 0 || 2*matched < len(s.entries) {
		return nil, fmt.Errorf("%w: %d of %d entries are %s forms of a stored vector", ErrCheckpointStale, matched, len(s.entries), qt)
	}
	items := make(map[string]*storedQuantized, matched)
	for i, en := range s.entries {
		if usable[i] {
			items[en.id] = en.item
		}
	}
	return items, nil
}

// eachRange runs do over 0..n cut into ranges, on as many goroutines as a
// search over n vectors would use.
func eachRange(n int, do func(from, to int)) {
	perWorker := parallelSearchConfig.MinSize()
	workers := max(1, min(parallelSearchConfig.Workers(), (n+perWorker-1)/perWorker))
	step := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for from := 0; from < n; from += step {
		wg.Go(func() { do(from, min(from+step, n)) })
	}
	wg.Wait()
}

// PersistStamp implements Persistable.
func (qi *QuantizedVectorIndex) PersistStamp(collection string) uint64 {
	qi.mu.RLock()
	defer qi.mu.RUnlock()
	if coll, ok := qi.collections[collection]; ok {
		return coll.stamp
	}
	return 0
}

func (qi *QuantizedVectorIndex) persistKind() byte { return persistKindQuantized }

// persistSnapshot implements Persistable. Only what a restore would use is
// captured: vectors in the quantization type the collection has now.
func (qi *QuantizedVectorIndex) persistSnapshot(collection string) snapshotEncoder {
	qt := qi.resolveQuantType(collection)
	qi.mu.RLock()
	defer qi.mu.RUnlock()
	coll, ok := qi.collections[collection]
	if !ok {
		return nil
	}
	s := &quantizedSnapshot{entries: make([]quantizedEntry, 0, len(coll.vectors))}
	for id, item := range coll.vectors {
		if item.Type == qt && usableCalibration(item.Min, item.Max) {
			s.entries = append(s.entries, quantizedEntry{id: id, item: item})
		}
	}
	if len(s.entries) == 0 {
		return nil
	}
	return s
}

// persistRestore implements Persistable. It has the effect of adding every
// matched vector: one written to the index while the checkpoint was being
// read, and so missing from vectors, stays.
func (qi *QuantizedVectorIndex) persistRestore(collection string, section any, vectors map[string][]float32) ([]string, error) {
	s, ok := section.(*quantizedSection)
	if !ok {
		return nil, corruptf("the quantized section is not a quantized one")
	}
	qt := qi.resolveQuantType(collection)
	if qt == QuantNone {
		return nil, fmt.Errorf("%w: the collection is not quantized any more", ErrCheckpointStale)
	}
	items, err := s.match(vectors, qt)
	if err != nil {
		return nil, err
	}
	missing := missingFrom(vectors, items)

	qi.mu.Lock()
	defer qi.mu.Unlock()
	coll := &quantizedCollection{vectors: items, stamp: 1} // counts as built
	if live := qi.collections[collection]; live != nil {
		coll.stamp += live.stamp
		for id, item := range live.vectors {
			if _, restored := items[id]; !restored {
				items[id] = item
			}
		}
	}
	qi.collections[collection] = coll
	return missing, nil
}
