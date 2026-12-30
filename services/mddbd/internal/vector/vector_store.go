package vector

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"strconv"
	"strings"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

// ChunkEmbedding holds a single chunk's embedding vector.
type ChunkEmbedding struct {
	ChunkIndex int
	Vector     []float32
	// ChunkHash identifies this chunk's text (RAG-003). Stored so a reindex
	// can reuse the vector of a chunk whose content did not change — editing
	// one paragraph of a fifty-chunk document used to re-embed all fifty,
	// because the document hash changed.
	ChunkHash string
}

// EmbeddingRecord stores a document's embedding vector alongside metadata.
type EmbeddingRecord struct {
	DocID       string    `json:"docId"`
	Vector      []float32 `json:"vector"`
	Model       string    `json:"model"`
	Dimensions  int       `json:"dimensions"`
	CreatedAt   int64     `json:"createdAt"`
	ContentHash string    `json:"contentHash"`
	// ChunkHash is this chunk's own content hash (RAG-003), as opposed to
	// ContentHash which covers the whole document. Empty on records written
	// before v2.12.0, which simply means no per-chunk reuse for them.
	ChunkHash string `json:"chunkHash,omitempty"`
}

// VectorStore handles persistence of embedding vectors in BoltDB.
type VectorStore struct {
	db         *bolt.DB
	router     boltx.RouterSlot // #336: which file holds a collection; nil means db
	bucketName []byte
	binlog     *binlog.Binlog

	// prov caches the per-collection embedding provenance so that recording it
	// on every write costs a map lookup rather than a BoltDB transaction.
	provMu sync.RWMutex
	prov   map[string]Provenance
}

// SetRouter makes it read and write each collection in the file the router
// names (#336). Without one, everything goes to the db it was built on.
func (vs *VectorStore) SetRouter(r boltx.Router) { vs.router.Set(r) }

func (vs *VectorStore) rt() boltx.Router { return vs.router.Get(vs.db) }

// NewVectorStore creates a new vector store backed by BoltDB.
func NewVectorStore(db *bolt.DB) *VectorStore {
	return &VectorStore{
		db:         db,
		bucketName: []byte("vectors"),
		prov:       make(map[string]Provenance),
	}
}

// SetBinlog sets the binlog for replication logging.
func (vs *VectorStore) SetBinlog(bl *binlog.Binlog) {
	vs.binlog = bl
}

// EnsureBucket creates the vectors bucket if it doesn't exist.
func (vs *VectorStore) EnsureBucket() error {
	return boltx.EnsureBuckets(vs.db, vs.bucketName)
}

// PutQuantized stores a single embedding record with optional quantization.
func (vs *VectorStore) PutQuantized(collection, docID string, vector []float32, model string, contentHash string, qt QuantizationType) error {
	if qt == QuantNone || qt == "" {
		return vs.Put(collection, docID, vector, model, contentHash)
	}
	key := buildVecKey(collection, docID)
	rec := &EmbeddingRecord{
		DocID:       docID,
		Vector:      vector,
		Model:       model,
		Dimensions:  len(vector),
		CreatedAt:   time.Now().Unix(),
		ContentHash: contentHash,
	}
	return vs.putRecord(collection, key, marshalEmbeddingRecordQuantized(rec, qt))
}

// errNoVectorsBucket is a write before EnsureBucket.
var errNoVectorsBucket = errors.New("vectors bucket not found")

// update runs a write transaction on collection's file and records what fn
// collects in the binlog as the transaction's last step, so the log holds
// the vectors in the order the database committed them (GO-051). On a node
// that does not lead the log refuses the entries and the write fails with
// them: nothing commits that the log does not hold.
func (vs *VectorStore) update(collection string, fn func(*bolt.Tx, *binlog.BinlogOps) error) error {
	route := func(f func(*bolt.Tx) error) error { return boltx.Update(vs.rt(), collection, f) }
	return binlog.Logged(route, vs.binlog, fn)
}

// putRecord stores one encoded record under key.
func (vs *VectorStore) putRecord(collection string, key, data []byte) error {
	return vs.update(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return errNoVectorsBucket
		}
		bo.Put("vectors", key, data)
		return b.Put(key, data)
	})
}

// putChunkRecords stores each chunk's record, encoded by encode, in one
// transaction.
func (vs *VectorStore) putChunkRecords(collection, docID string, chunks []ChunkEmbedding, encode func(ChunkEmbedding) []byte) error {
	return vs.update(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return errNoVectorsBucket
		}
		for _, chunk := range chunks {
			chunkKey := buildChunkKey(collection, docID, chunk.ChunkIndex)
			data := encode(chunk)
			if err := b.Put(chunkKey, data); err != nil {
				return err
			}
			bo.Put("vectors", chunkKey, data)
		}
		return nil
	})
}

// PutChunksQuantized stores multiple chunk embeddings with optional quantization.
func (vs *VectorStore) PutChunksQuantized(collection, docID string, chunks []ChunkEmbedding, model string, contentHash string, qt QuantizationType) error {
	if qt == QuantNone || qt == "" {
		return vs.PutChunks(collection, docID, chunks, model, contentHash)
	}
	now := time.Now().Unix()
	return vs.putChunkRecords(collection, docID, chunks, func(chunk ChunkEmbedding) []byte {
		return marshalEmbeddingRecordQuantized(&EmbeddingRecord{
			DocID:       docID,
			Vector:      chunk.Vector,
			Model:       model,
			Dimensions:  len(chunk.Vector),
			CreatedAt:   now,
			ContentHash: contentHash,
			ChunkHash:   chunk.ChunkHash,
		}, qt)
	})
}

// StoredForm is the vector a later read returns for one stored with qt:
// itself at full precision, otherwise what the rounding of int8 or int4
// leaves of it. An index filled with it holds the store's vectors, which is
// what its checkpoint is matched against at the next start (SRCH-023).
func StoredForm(vector []float32, qt QuantizationType) []float32 {
	qv := QuantizeFloat32(vector, qt)
	if qv == nil {
		return vector
	}
	return DequantizeToFloat32(qv)
}

// Put stores a single embedding record for a document (backward-compatible).
func (vs *VectorStore) Put(collection, docID string, vector []float32, model string, contentHash string) error {
	key := buildVecKey(collection, docID)
	data := MarshalEmbeddingRecord(&EmbeddingRecord{
		DocID:       docID,
		Vector:      vector,
		Model:       model,
		Dimensions:  len(vector),
		CreatedAt:   time.Now().Unix(),
		ContentHash: contentHash,
	})
	return vs.putRecord(collection, key, data)
}

// PutChunks stores multiple chunk embeddings for a document.
// Keys: vec|collection|docID#0, vec|collection|docID#1, etc.
func (vs *VectorStore) PutChunks(collection, docID string, chunks []ChunkEmbedding, model string, contentHash string) error {
	now := time.Now().Unix()
	return vs.putChunkRecords(collection, docID, chunks, func(chunk ChunkEmbedding) []byte {
		return MarshalEmbeddingRecord(&EmbeddingRecord{
			DocID:       docID,
			Vector:      chunk.Vector,
			Model:       model,
			Dimensions:  len(chunk.Vector),
			CreatedAt:   now,
			ContentHash: contentHash,
			ChunkHash:   chunk.ChunkHash,
		})
	})
}

// CleanStaleChunks removes chunk keys beyond the current chunk count from BoltDB and the in-memory index.
// ChunkRemover is anything that can drop a chunk from an in-memory index.
//
// It used to be *VectorIndex, which is the flat index alone: a document that
// shrank lost its surplus chunks from the flat index and kept them in HNSW,
// IVF, PQ, OPQ, SQ, SQ4 and BQ, which went on returning passages of text the
// document no longer contained. Taking an interface lets the caller pass every
// index it keeps.
type ChunkRemover interface {
	Remove(collection, docID string)
}

func (vs *VectorStore) CleanStaleChunks(collection, docID string, currentChunkCount int, index ChunkRemover) {
	stale := vs.staleChunks(collection, docID, currentChunkCount)
	if len(stale) == 0 {
		return
	}
	keys := make([][]byte, len(stale))
	for i, s := range stale {
		keys[i] = s.key
	}
	if err := vs.deleteKeys(collection, keys); err != nil || index == nil {
		return
	}
	for _, s := range stale {
		index.Remove(collection, s.index)
	}
}

// deleteKeys removes keys from the vectors bucket of collection's file, in
// one logged transaction.
func (vs *VectorStore) deleteKeys(collection string, keys [][]byte) error {
	return vs.update(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		for _, k := range keys {
			if err := b.Delete(k); err != nil {
				return err
			}
			bo.Delete("vectors", k)
		}
		return nil
	})
}

// staleKey is a stored chunk record a document no longer has.
type staleKey struct {
	key   []byte
	index string // the key the in-memory indexes know it by
}

// staleChunks finds what is stale in a read transaction. Every embedded
// document passes through CleanStaleChunks and almost none shrank, so
// committing unconditionally cost two empty write transactions — two
// fsyncs — per document (#306).
func (vs *VectorStore) staleChunks(collection, docID string, currentChunkCount int) []staleKey {
	prefix := []byte("vec|" + collection + "|" + docID + "#")
	var stale []staleKey
	_ = boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
			idx, err := strconv.Atoi(string(k[len(prefix):]))
			if err != nil || idx < currentChunkCount {
				continue
			}
			stale = append(stale, staleKey{bytes.Clone(k), fmt.Sprintf("%s#%d", docID, idx)})
		}
		// A document embedded before chunking kept one non-chunked key. It
		// is stale when the document now has several chunks, or none: its
		// content was emptied (GO-048).
		if oldKey := buildVecKey(collection, docID); currentChunkCount != 1 && b.Get(oldKey) != nil {
			stale = append(stale, staleKey{oldKey, docID})
		}
		return nil
	})
	return stale
}

// Get retrieves the first embedding record for a document (chunk 0 or legacy single record).
func (vs *VectorStore) Get(collection, docID string) (*EmbeddingRecord, error) {
	chunkKey := buildChunkKey(collection, docID, 0)
	var rec *EmbeddingRecord

	err := boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		v := b.Get(chunkKey)
		if v == nil {
			// Fallback to legacy non-chunked key
			v = b.Get(buildVecKey(collection, docID))
		}
		if v == nil {
			return nil
		}
		var err error
		if isQuantizedRecord(v) {
			rec, _, err = unmarshalEmbeddingRecordQuantized(v)
		} else {
			rec, err = UnmarshalEmbeddingRecord(v)
		}
		return err
	})

	return rec, err
}

// Delete removes all embedding records for a document (all chunks + legacy key).
func (vs *VectorStore) Delete(collection, docID string) error {
	legacyKey := buildVecKey(collection, docID)
	prefix := []byte("vec|" + collection + "|" + docID + "#")

	return vs.update(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		if b.Get(legacyKey) != nil {
			_ = b.Delete(legacyKey)
			bo.Delete("vectors", legacyKey)
		}

		c := b.Cursor()
		for k, _ := c.Seek(prefix); k != nil && len(k) >= len(prefix) && string(k[:len(prefix)]) == string(prefix); k, _ = c.Next() {
			if err := b.Delete(k); err != nil {
				return err
			}
			bo.Delete("vectors", k)
		}
		return nil
	})
}

// LoadCollection loads all embedding records for a collection.
// Returns records keyed by their full suffix (docID or docID#N).
// Supports both v1 (float32) and v2 (quantized) storage formats.
func (vs *VectorStore) LoadCollection(collection string) (map[string]*EmbeddingRecord, error) {
	prefix := []byte("vec|" + collection + "|")
	records := make(map[string]*EmbeddingRecord)

	err := boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.Seek(prefix); k != nil && len(k) >= len(prefix) && string(k[:len(prefix)]) == string(prefix); k, v = c.Next() {
			var rec *EmbeddingRecord
			var err error
			if isQuantizedRecord(v) {
				rec, _, err = unmarshalEmbeddingRecordQuantized(v)
			} else {
				rec, err = UnmarshalEmbeddingRecord(v)
			}
			if err != nil {
				continue
			}
			suffix := string(k[len(prefix):])
			records[suffix] = rec
		}
		return nil
	})

	return records, err
}

// LoadCollectionQuantized loads all embedding records and their quantized vectors.
// Returns both the EmbeddingRecords (with dequantized float32 vectors) and the raw QuantizedVectors.
func (vs *VectorStore) LoadCollectionQuantized(collection string) (map[string]*EmbeddingRecord, map[string]*QuantizedVector, error) {
	prefix := []byte("vec|" + collection + "|")
	records := make(map[string]*EmbeddingRecord)
	quantized := make(map[string]*QuantizedVector)

	err := boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.Seek(prefix); k != nil && len(k) >= len(prefix) && string(k[:len(prefix)]) == string(prefix); k, v = c.Next() {
			suffix := string(k[len(prefix):])
			if isQuantizedRecord(v) {
				rec, qv, err := unmarshalEmbeddingRecordQuantized(v)
				if err != nil {
					continue
				}
				records[suffix] = rec
				quantized[suffix] = qv
			} else {
				rec, err := UnmarshalEmbeddingRecord(v)
				if err != nil {
					continue
				}
				records[suffix] = rec
			}
		}
		return nil
	})

	return records, quantized, err
}

// GetVectors fetches the stored vectors for specific index keys (docID or
// docID#N suffixes) in a single read transaction. Used by disk-only
// collections to rescore quantized candidates against the full-precision
// vectors kept on disk. Missing keys are simply absent from the result.
func (vs *VectorStore) GetVectors(collection string, ids []string) map[string][]float32 {
	out := make(map[string][]float32, len(ids))
	_ = boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		for _, id := range ids {
			v := b.Get([]byte("vec|" + collection + "|" + id))
			if v == nil {
				continue
			}
			var rec *EmbeddingRecord
			var err error
			if isQuantizedRecord(v) {
				rec, _, err = unmarshalEmbeddingRecordQuantized(v)
			} else {
				rec, err = UnmarshalEmbeddingRecord(v)
			}
			if err != nil || rec == nil {
				continue
			}
			out[id] = rec.Vector
		}
		return nil
	})
	return out
}

// CountByCollection counts embeddings per collection (counting unique docIDs, not chunks).
// Handles keys like vec|coll|docID and vec|coll|docID#N where docID may contain | characters.
func (vs *VectorStore) CountByCollection() (map[string]int, error) {
	counts := make(map[string]int)
	seen := make(map[string]bool)

	// #350: in short read transactions, so a write that grows the file is
	// not held up behind a walk of every vector.
	err := boltx.ScanAll(vs.rt(), vs.bucketName, []byte("vec|"), func(k, _ []byte) bool {
		// Key format: vec|collection|docID or vec|collection|docID#N
		rest := string(k[4:]) // "collection|..."
		pipeIdx := strings.IndexByte(rest, '|')
		if pipeIdx < 0 {
			return true
		}
		coll := rest[:pipeIdx]
		docIDPart := rest[pipeIdx+1:]
		// Strip chunk suffix (#N) - keys are always built with buildChunkKey
		// which appends #chunkIndex. Only strip the very last #N where N >= 0.
		if hashIdx := strings.LastIndexByte(docIDPart, '#'); hashIdx >= 0 {
			suffix := docIDPart[hashIdx+1:]
			if n, err := strconv.Atoi(suffix); err == nil && n >= 0 {
				docIDPart = docIDPart[:hashIdx]
			}
		}
		dedupKey := coll + "\x00" + docIDPart
		if !seen[dedupKey] {
			seen[dedupKey] = true
			counts[coll]++
		}
		return true
	})
	return counts, err
}

// CountChunksByCollection counts total chunk embeddings per collection (including multi-chunk docs).
func (vs *VectorStore) CountChunksByCollection() (map[string]int, error) {
	counts := make(map[string]int)
	err := boltx.ScanAll(vs.rt(), vs.bucketName, []byte("vec|"), func(k, _ []byte) bool {
		rest := k[4:]
		if i := bytes.IndexByte(rest, '|'); i >= 0 {
			counts[string(rest[:i])]++
		}
		return true
	})
	return counts, err
}

// buildVecKey builds key: vec|collection|docID (legacy, non-chunked)
func buildVecKey(collection, docID string) []byte {
	return []byte("vec|" + collection + "|" + docID)
}

// buildChunkKey builds key: vec|collection|docID#N
func buildChunkKey(collection, docID string, chunkIndex int) []byte {
	return []byte(fmt.Sprintf("vec|%s|%s#%d", collection, docID, chunkIndex))
}

// ContentHash computes SHA256 hash of content for staleness detection.
func ContentHash(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h[:8]) // first 8 bytes = 16 hex chars
}

// marshalEmbeddingRecordQuantized serializes an EmbeddingRecord with quantization.
// Format v2: [1B version=2][1B quantType][4B model_len][model][4B dims][quantized_vector_data][8B created_at][4B hash_len][hash][4B docid_len][docid]
func marshalEmbeddingRecordQuantized(rec *EmbeddingRecord, qt QuantizationType) []byte {
	qv := QuantizeFloat32(rec.Vector, qt)
	if qv == nil {
		// fallback to float32 if quantization fails
		return MarshalEmbeddingRecord(rec)
	}

	qvData := MarshalQuantizedVector(qv)
	modelBytes := []byte(rec.Model)
	hashBytes := []byte(rec.ContentHash)
	docIDBytes := []byte(rec.DocID)

	chunkHashBytes := []byte(rec.ChunkHash)

	size := 1 + 1 + // version + quantType
		4 + len(modelBytes) + // model
		4 + len(qvData) + // quantized vector data (length-prefixed)
		8 + // created_at
		4 + len(hashBytes) + // content hash
		4 + len(docIDBytes) + // docID
		4 + len(chunkHashBytes) // chunk hash (v2.12.0+, RAG-003)

	buf := make([]byte, size)
	offset := 0

	// version
	buf[offset] = 2
	offset++

	// quantization type; QuantizeFloat32 returned nil for any other type
	if qt == QuantInt4 {
		buf[offset] = 2
	} else {
		buf[offset] = 1
	}
	offset++

	// model
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(modelBytes))) // #nosec G115
	offset += 4
	copy(buf[offset:], modelBytes)
	offset += len(modelBytes)

	// quantized vector data (length-prefixed)
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(qvData))) // #nosec G115
	offset += 4
	copy(buf[offset:], qvData)
	offset += len(qvData)

	// created_at
	binary.LittleEndian.PutUint64(buf[offset:], uint64(rec.CreatedAt)) // #nosec G115
	offset += 8

	// content hash
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(hashBytes))) // #nosec G115
	offset += 4
	copy(buf[offset:], hashBytes)
	offset += len(hashBytes)

	// docID
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(docIDBytes))) // #nosec G115
	offset += 4
	copy(buf[offset:], docIDBytes)
	offset += len(docIDBytes)

	// chunk hash (RAG-003), appended past every field the v2 format had —
	// same forward/backward compatibility argument as the float32 record.
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(chunkHashBytes))) // #nosec G115
	offset += 4
	copy(buf[offset:], chunkHashBytes)

	return buf
}

// unmarshalEmbeddingRecordQuantized deserializes a v2 quantized embedding record.
// Returns the EmbeddingRecord (with dequantized float32 vector) and the raw QuantizedVector.
func unmarshalEmbeddingRecordQuantized(data []byte) (*EmbeddingRecord, *QuantizedVector, error) {
	// Bounds-checked like the float32 decoder (TEST-003): each length prefix
	// used to be read before checking that four bytes remained.
	r := newRecordReader(data)
	rec := &EmbeddingRecord{}

	r.skip(2) // version + quantType bytes
	rec.Model = r.lenPrefixedString("model")

	qvLen := int(r.uint32())
	qvData := r.bytes(qvLen)
	if r.err != nil {
		return nil, nil, r.err
	}

	qv, err := UnmarshalQuantizedVector(qvData)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to unmarshal quantized vector: %w", err)
	}

	rec.Dimensions = qv.Dims
	rec.Vector = DequantizeToFloat32(qv)
	if rec.Vector == nil {
		return nil, nil, fmt.Errorf("failed to dequantize vector: data length mismatch")
	}

	rec.CreatedAt = int64(r.uint64()) // #nosec G115 -- timestamp within int64 range
	rec.ContentHash = r.lenPrefixedString("content hash")
	rec.DocID = r.lenPrefixedString("docID")

	if r.err != nil {
		return nil, nil, r.err
	}

	// chunk hash (RAG-003), absent before v2.12.0.
	if r.remaining() >= 4 {
		rec.ChunkHash = r.lenPrefixedString("chunk hash")
		if r.err != nil {
			rec.ChunkHash = ""
		}
	}

	return rec, qv, nil
}

// isQuantizedRecord checks if a binary record uses the v2 quantized format.
// V2 records start with version byte = 2. A v1 record starts with its model
// name's length as a little-endian uint32, so a name 2 (or 258, …) bytes long
// also starts with 2 (#361); such a record still decodes as v1, which a v2
// record does not.
func isQuantizedRecord(data []byte) bool {
	if len(data) == 0 || data[0] != 2 {
		return false
	}
	_, err := UnmarshalEmbeddingRecord(data)
	return err != nil
}

// Binary serialization for embedding records (compact, no JSON overhead).
// Format v1: [4B model_len][model][4B dims][4B*dims float32s][8B created_at][4B hash_len][hash][4B docid_len][docid]
func MarshalEmbeddingRecord(rec *EmbeddingRecord) []byte {
	modelBytes := []byte(rec.Model)
	hashBytes := []byte(rec.ContentHash)
	docIDBytes := []byte(rec.DocID)

	chunkHashBytes := []byte(rec.ChunkHash)

	size := 4 + len(modelBytes) + // model
		4 + // dimensions
		4*len(rec.Vector) + // vectors
		8 + // created_at
		4 + len(hashBytes) + // content hash
		4 + len(docIDBytes) + // docID
		4 + len(chunkHashBytes) // chunk hash (v2.12.0+, RAG-003)

	buf := make([]byte, size)
	offset := 0

	// model
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(modelBytes))) // #nosec G115 -- model name length always small
	offset += 4
	copy(buf[offset:], modelBytes)
	offset += len(modelBytes)

	// dimensions
	binary.LittleEndian.PutUint32(buf[offset:], uint32(rec.Dimensions)) // #nosec G115 -- dimensions always positive and bounded
	offset += 4

	// vectors
	for _, v := range rec.Vector {
		binary.LittleEndian.PutUint32(buf[offset:], math.Float32bits(v))
		offset += 4
	}

	// created_at
	binary.LittleEndian.PutUint64(buf[offset:], uint64(rec.CreatedAt)) // #nosec G115 -- timestamp always non-negative
	offset += 8

	// content hash
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(hashBytes))) // #nosec G115 -- hash length always small
	offset += 4
	copy(buf[offset:], hashBytes)
	offset += len(hashBytes)

	// docID
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(docIDBytes))) // #nosec G115 -- docID length always small
	offset += 4
	copy(buf[offset:], docIDBytes)
	offset += len(docIDBytes)

	// chunk hash (RAG-003). Appended after every field the original format
	// had, and the reader stops at docID when nothing follows — so a new
	// reader handles an old record and an old reader ignores this trailing
	// field. That is what makes the change safe for a database in place and
	// for a replica still running the previous version.
	binary.LittleEndian.PutUint32(buf[offset:], uint32(len(chunkHashBytes))) // #nosec G115 -- hash length always small
	offset += 4
	copy(buf[offset:], chunkHashBytes)

	return buf
}

func UnmarshalEmbeddingRecord(data []byte) (*EmbeddingRecord, error) {
	// Every field is read through a bounds-checked reader (TEST-003). The
	// previous version read each length prefix before checking that four
	// bytes were there, which panicked on a truncated record — and these
	// bytes arrive from the replication binlog, so the panic was a follower
	// going down rather than an entry being rejected.
	r := newRecordReader(data)
	rec := &EmbeddingRecord{}

	rec.Model = r.lenPrefixedString("model")
	rec.Dimensions = int(r.uint32())
	rec.Vector = r.float32s(rec.Dimensions)
	rec.CreatedAt = int64(r.uint64()) // #nosec G115 -- timestamp within int64 range
	rec.ContentHash = r.lenPrefixedString("content hash")
	rec.DocID = r.lenPrefixedString("docID")

	if r.err != nil {
		return nil, r.err
	}

	// chunk hash (RAG-003), absent in records written before v2.12.0 — an
	// empty hash simply means this chunk cannot be reused on reindex.
	if r.remaining() >= 4 {
		rec.ChunkHash = r.lenPrefixedString("chunk hash")
		if r.err != nil {
			// A malformed trailing field must not condemn a record whose
			// vector decoded perfectly well.
			rec.ChunkHash = ""
		}
	}

	return rec, nil
}

// SplitKey splits a BoltDB key by '|' separator.
func SplitKey(key []byte) []string {
	var parts []string
	start := 0
	for i, b := range key {
		if b == '|' {
			parts = append(parts, string(key[start:i]))
			start = i + 1
		}
	}
	parts = append(parts, string(key[start:]))
	return parts
}

// ChunkVectorsByHash returns a document's stored chunk vectors keyed by their
// content hash (RAG-003).
//
// Keyed by hash rather than by index because a chunk that keeps its text but
// moves — anything inserted above it shifts every index below — is still the
// same chunk and its vector is still correct. Index-keyed reuse would miss
// exactly the common edit.
//
// Chunks written before v2.12.0 carry no hash and are skipped, so an old
// database degrades to today's behaviour rather than reusing the wrong vector.
func (vs *VectorStore) ChunkVectorsByHash(collection, docID string) map[string][]float32 {
	prefix := []byte("vec|" + collection + "|" + docID + "#")
	out := make(map[string][]float32)

	_ = boltx.View(vs.rt(), collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(vs.bucketName)
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
			var rec *EmbeddingRecord
			var err error
			if isQuantizedRecord(v) {
				// A quantized record's vector is dequantized on read, so
				// reusing it would silently replace a full-precision vector
				// with a lossy one. Not reusable.
				continue
			}
			rec, err = UnmarshalEmbeddingRecord(v)
			if err != nil || rec == nil || rec.ChunkHash == "" || len(rec.Vector) == 0 {
				continue
			}
			out[rec.ChunkHash] = rec.Vector
		}
		return nil
	})
	return out
}
