package vector

import (
	"fmt"
	"math"
	"sort"
)

// The quantized index in a checkpoint.
//
// QuantizedVectorIndex holds no trained structure — its payloads ARE the
// index — but rebuilding them still costs a quantization pass over every
// stored vector at every start, which on a bank pinned to
// MDDB_VECTOR_ALGORITHMS=flat,quantized is the whole index build. Its
// section keeps each vector's quantized form and the fingerprint of the
// float32 vector it was made from, so a start can match entries against
// the store the way the trained sections do and skip the quantize.
//
// Layout, after the section kind and name:
//
//	u64     entries
//	per entry:
//	  str    document key
//	  u64    fingerprint of the stored float32 vector
//	  u8     quantization type code (1 int8, 2 int4 — as MarshalQuantizedVector)
//	  u32    min, u32 max (float32 bits — the vector's own calibration)
//	  u32    dims, u32 data length, data bytes
//
// An entry is used only for a stored vector whose fingerprint still
// matches; quantization is a pure function of the vector, so the payload
// read back is the one a rebuild would have computed. Entries the store
// no longer holds, or holds changed, are covered by the caller adding the
// stored vectors the section did not take — the same catch-up the trained
// sections get.

// persistMaxQuantDims bounds a dimension count read from a section; it
// also bounds the payload length check below.
const persistMaxQuantDims = 1 << 20

// quantizedSnapshot is a quantized collection captured under the read
// lock. It shares the entries with the index: a QuantizedVector's Data is
// replaced, never rewritten, so the slice headers stay valid after the
// lock is released.
type quantizedSnapshot struct {
	entries []quantizedEntry
}

// quantizedEntry is one document's place in a quantized section.
type quantizedEntry struct {
	id string
	fp uint64
	qv *QuantizedVector
}

// encode implements snapshotEncoder.
func (s *quantizedSnapshot) encode(e *persistEncoder) {
	e.u64(uint64(len(s.entries))) // #nosec G115 -- a count of stored vectors
	for _, en := range s.entries {
		e.str(en.id)
		e.u64(en.fp)
		e.u8(quantTypeCode(en.qv.Type))
		e.u32(math.Float32bits(en.qv.Min))
		e.u32(math.Float32bits(en.qv.Max))
		e.u32(uint32(en.qv.Dims))      // #nosec G115 -- a vector length
		e.u32(uint32(len(en.qv.Data))) // #nosec G115 -- bounded by dims*1
		e.bytes(en.qv.Data)
	}
}

// quantTypeCode is the type byte a section writes; MarshalQuantizedVector's
// codes, so the two formats agree.
func quantTypeCode(qt QuantizationType) byte {
	if qt == QuantInt4 {
		return 2
	}
	return 1
}

// quantizedSection is a quantized section decoded from a checkpoint.
type quantizedSection struct {
	entries []quantizedEntry
}

// decodeQuantizedSection reads a quantized section. The payload length is
// checked against the type and dimensions before anything is allocated
// for it, the same way the trained sections bound their counts.
func decodeQuantizedSection(d *persistDecoder) *quantizedSection {
	s := &quantizedSection{}
	// An entry is at least a key length, a fingerprint and its fixed fields.
	n := d.count(d.u64(), 4+8+1+4+4+4+4)
	for i := 0; i < n && d.err == nil; i++ {
		en := quantizedEntry{id: d.str(), fp: d.u64()}
		code := d.u8()
		en.qv = &QuantizedVector{
			Min:  math.Float32frombits(d.u32()),
			Max:  math.Float32frombits(d.u32()),
			Dims: int(d.u32()), // #nosec G115 -- bounded below
		}
		dims, dataLen := en.qv.Dims, int(d.u32()) // #nosec G115 -- bounded below
		switch code {
		case 1:
			en.qv.Type = QuantInt8
		case 2:
			en.qv.Type = QuantInt4
		default:
			d.fail(corruptf("quantization type %d", code))
		}
		if d.err == nil {
			want := dims
			if en.qv.Type == QuantInt4 {
				want = (dims + 1) / 2
			}
			if dims < 1 || dims > persistMaxQuantDims || dataLen != want {
				d.fail(corruptf("a %s payload of %d bytes for %d dimensions", en.qv.Type, dataLen, dims))
			}
		}
		if d.err == nil {
			en.qv.Data = d.bytes(dataLen)
		}
		if d.err == nil {
			s.entries = append(s.entries, en)
		}
	}
	return s
}

// match reports, for every entry, whether the store still holds the vector
// it was written for — the same half-covered threshold the trained
// sections use.
func (s *quantizedSection) match(vectors map[string][]float32) ([]bool, error) {
	ok := make([]bool, len(s.entries))
	matched := 0
	for i, en := range s.entries {
		if v, has := vectors[en.id]; has && vectorFingerprint(v) == en.fp {
			ok[i] = true
			matched++
		}
	}
	if 2*matched < len(vectors) {
		return nil, fmt.Errorf("%w: it covers %d of %d", ErrCheckpointStale, matched, len(vectors))
	}
	return ok, nil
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

// persistSnapshot implements Persistable. Entries are written in key
// order so the same index always writes the same file.
func (qi *QuantizedVectorIndex) persistSnapshot(collection string) snapshotEncoder {
	qi.mu.RLock()
	defer qi.mu.RUnlock()
	coll, ok := qi.collections[collection]
	if !ok || len(coll.vectors) == 0 {
		return nil
	}
	ids := make([]string, 0, len(coll.vectors))
	for id := range coll.vectors {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	s := &quantizedSnapshot{entries: make([]quantizedEntry, 0, len(ids))}
	for _, id := range ids {
		qv := coll.vectors[id]
		if qv.Type != QuantInt8 && qv.Type != QuantInt4 {
			continue
		}
		s.entries = append(s.entries, quantizedEntry{id: id, fp: coll.fingerprints[id], qv: qv})
	}
	if len(s.entries) == 0 {
		return nil
	}
	return s
}

// persistRestore implements Persistable. Matched entries are installed
// whole — the payload a rebuild would have quantized is already here —
// and the stored vectors the section did not cover are returned for the
// caller to add.
func (qi *QuantizedVectorIndex) persistRestore(collection string, section any, vectors map[string][]float32) ([]string, error) {
	s, ok := section.(*quantizedSection)
	if !ok {
		return nil, corruptf("the quantized section is not a quantized one")
	}
	matched, err := s.match(vectors)
	if err != nil {
		return nil, err
	}
	coll := &quantizedCollection{
		quantType:    qi.resolveQuantType(collection),
		vectors:      make(map[string]*QuantizedVector, len(s.entries)),
		fingerprints: make(map[string]uint64, len(s.entries)),
		stamp:        1, // a restored collection counts as built
	}
	covered := make(map[string][]float32, len(s.entries))
	for i, en := range s.entries {
		if matched[i] {
			coll.vectors[en.id] = en.qv
			coll.fingerprints[en.id] = en.fp
			covered[en.id] = vectors[en.id]
		}
	}
	qi.mu.Lock()
	qi.collections[collection] = coll
	qi.mu.Unlock()
	return missingFrom(vectors, covered), nil
}
