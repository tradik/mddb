package ttl

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"mddb/internal/storage"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketTTL    = []byte("ttl")
	bucketTTLRev = []byte("ttlrev")

	bucketDocs      = []byte("docs")
	bucketRevisions = []byte("rev")
)

// Reaper is the document surface the cleanup loop needs (dependency inversion,
// GO-015): the manager owns the interface and the daemon implements it over its
// *Server, so TTL no longer holds a back-reference to the Server god-object.
type Reaper interface {
	// LoadDoc deserializes a stored document value (encryption/compression
	// aware).
	LoadDoc(v []byte) (*storage.Doc, error)
	// DeleteDocument removes an expired document across all indexes, its
	// TTL entry included, unless it has changed from the version given: a
	// write that landed after the scan may have renewed it.
	DeleteDocument(collection string, doc *storage.Doc) error
}

// TTLManager handles document time-to-live expiry.
type TTLManager struct {
	db     *bolt.DB
	router boltx.RouterSlot // #336: which file holds a collection; nil means db
	reaper Reaper
	stopCh chan struct{}
	binlog *binlog.Binlog
}

// SetRouter makes it read and write each collection in the file the router
// names (#336). Without one, everything goes to the db it was built on.
func (t *TTLManager) SetRouter(r boltx.Router) { t.router.Set(r) }

func (t *TTLManager) rt() boltx.Router { return t.router.Get(t.db) }

// SetBinlog sets the binlog for replication logging.
func (t *TTLManager) SetBinlog(bl *binlog.Binlog) {
	t.binlog = bl
}

// NewTTLManager creates a new TTL manager.
func NewTTLManager(db *bolt.DB, reaper Reaper) *TTLManager {
	return &TTLManager{db: db, reaper: reaper, stopCh: make(chan struct{})}
}

// EnsureBuckets creates the TTL buckets if they don't exist.
func (t *TTLManager) EnsureBuckets() error {
	return boltx.EnsureBuckets(t.db, bucketTTL, bucketTTLRev)
}

// Set stores a TTL entry for a document, replacing any previous one; an
// expiresAt of 0 or less removes it.
func (t *TTLManager) Set(collection, docID string, expiresAt int64) error {
	var bo binlog.BinlogOps
	err := boltx.Update(t.rt(), collection, bo.InTx(t.binlog, func(tx *bolt.Tx) error {
		return SetTx(tx, &bo, collection, docID, expiresAt)
	}))
	return bo.Settle(t.binlog, err)
}

// Remove deletes TTL entries for a document.
func (t *TTLManager) Remove(collection, docID string) error {
	return t.Set(collection, docID, 0)
}

// SetTx is Set inside the caller's transaction. A write that stores or
// deletes a document calls it in the transaction of that write: a separate
// one could be lost in a crash, or land after a later write's, and leave an
// entry that names a live document for deletion.
//
// It does nothing in a file that has no TTL buckets.
func SetTx(tx *bolt.Tx, bo *binlog.BinlogOps, collection, docID string, expiresAt int64) error {
	bTTL, bRev := tx.Bucket(bucketTTL), tx.Bucket(bucketTTLRev)
	if bTTL == nil || bRev == nil {
		return nil
	}
	revKey := ttlRevKey(collection, docID)
	old := indexedExpiry(bRev, revKey)
	if expiresAt = max(expiresAt, 0); old == expiresAt {
		return nil
	}
	if old > 0 {
		oldKey := ttlKey(old, collection, docID)
		if err := bTTL.Delete(oldKey); err != nil {
			return err
		}
		bo.Delete("ttl", oldKey)
	}
	if expiresAt == 0 {
		bo.Delete("ttlrev", revKey)
		return bRev.Delete(revKey)
	}

	// Forward key: expiresAt|collection|docID -> empty
	fwdKey := ttlKey(expiresAt, collection, docID)
	if err := bTTL.Put(fwdKey, []byte{}); err != nil {
		return err
	}
	bo.Put("ttl", fwdKey, []byte{})

	// Reverse key: collection|docID -> expiresAt (8 bytes)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(expiresAt)) // #nosec G115 -- not negative here
	bo.Put("ttlrev", revKey, buf[:])
	return bRev.Put(revKey, buf[:])
}

// indexedExpiry is the time the index holds for a document; 0 for none.
func indexedExpiry(bRev *bolt.Bucket, revKey []byte) int64 {
	v := bRev.Get(revKey)
	if len(v) != 8 {
		return 0
	}
	return int64(binary.BigEndian.Uint64(v)) // #nosec G115 -- TTL timestamp within int64 range
}

// StartCleanup runs a background goroutine that reaps expired documents.
func (t *TTLManager) StartCleanup(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-t.stopCh:
				return
			case <-ticker.C:
				t.Cleanup(time.Now().Unix())
			}
		}
	}()
}

// Stop signals the cleanup goroutine to stop.
func (t *TTLManager) Stop() {
	close(t.stopCh)
}

// Cleanup deletes the documents whose time is now or earlier. The index only
// says where to look; the stored document decides (see expired). An entry
// that does not match its document is corrected instead of acted on.
func (t *TTLManager) Cleanup(now int64) {
	type dueDoc struct {
		collection, docID string
		doc               *storage.Doc // nil when it is gone
	}
	var reap, stale []dueDoc

	_ = boltx.ViewAll(t.rt(), func(tx *bolt.Tx) error {
		ForEachDue(tx, now, func(coll, docID string) {
			d := dueDoc{collection: coll, docID: docID}
			if v := tx.Bucket(bucketDocs).Get(storage.DocKey(coll, docID)); v != nil {
				var err error
				if d.doc, err = t.reaper.LoadDoc(v); err != nil {
					return // unreadable: neither deleted nor forgotten
				}
			}
			if d.doc != nil && t.expired(tx, coll, d.doc, docID, now) {
				reap = append(reap, d)
			} else {
				stale = append(stale, d)
			}
		})
		return nil
	})

	for _, d := range stale {
		if err := t.resync(d.collection, d.docID); err != nil {
			slog.Warn("TTL cleanup failed to correct a stale entry", "collection", d.collection, "docRef", storage.KeyRef(d.docID), "err", err)
		}
	}
	for _, d := range reap {
		if err := t.reaper.DeleteDocument(d.collection, d.doc); err != nil {
			slog.Warn("TTL cleanup failed to delete", "collection", d.collection, "keyRef", storage.KeyRef(d.doc.Key), "lang", d.doc.Lang, "err", err)
			continue
		}
		slog.Info("TTL cleanup expired", "collection", d.collection, "keyRef", storage.KeyRef(d.doc.Key), "lang", d.doc.Lang)
	}
}

// expired reports whether a document the index calls due is to be deleted.
//
// The document's own ExpiresAt decides when it is set. Without one, the entry
// comes from a release before 2.19.16, in one of two ways: /v1/ingest wrote
// the TTL to the index alone, and the document must still expire; or the
// document was written with a TTL and later without, which left the entry
// behind, and it must stay. In the second case the version that had the TTL
// is in the revision history with the very time the entry holds, which ingest
// never stored.
func (t *TTLManager) expired(tx *bolt.Tx, collection string, doc *storage.Doc, docID string, now int64) bool {
	if doc.ExpiresAt > 0 {
		return doc.ExpiresAt <= now
	}
	at := indexedExpiry(tx.Bucket(bucketTTLRev), ttlRevKey(collection, docID))
	return at > 0 && !t.hadExpiry(tx, collection, docID, at)
}

// hadExpiry reports whether a stored revision of the document expires at at.
func (t *TTLManager) hadExpiry(tx *bolt.Tx, collection, docID string, at int64) bool {
	bRev := tx.Bucket(bucketRevisions)
	if bRev == nil {
		return false
	}
	prefix := storage.RevPrefix(collection, docID)
	c := bRev.Cursor()
	for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
		if rev, err := t.reaper.LoadDoc(v); err == nil && rev.ExpiresAt == at {
			return true
		}
	}
	return false
}

// resync makes the entry of a document match the document. It is read again
// in the write transaction, because a write may have landed since the scan.
func (t *TTLManager) resync(collection, docID string) error {
	var bo binlog.BinlogOps
	err := boltx.Update(t.rt(), collection, bo.InTx(t.binlog, func(tx *bolt.Tx) error {
		var expiresAt int64
		if v := tx.Bucket(bucketDocs).Get(storage.DocKey(collection, docID)); v != nil {
			doc, err := t.reaper.LoadDoc(v)
			if err != nil {
				return err
			}
			expiresAt = doc.ExpiresAt
		}
		return SetTx(tx, &bo, collection, docID, expiresAt)
	}))
	return bo.Settle(t.binlog, err)
}

// ForEachDue calls fn for every entry of the expiry index in tx whose time is
// now or earlier: the documents the next cleanup looks at. The index is
// ordered by time, so the walk ends at the first entry still in the future
// and costs nothing for documents that are not due.
func ForEachDue(tx *bolt.Tx, now int64, fn func(collection, docID string)) {
	bTTL := tx.Bucket(bucketTTL)
	if bTTL == nil {
		return
	}
	threshold := string(ttlKey(now, "\xff", "\xff"))
	c := bTTL.Cursor()
	for k, _ := c.First(); k != nil && string(k) < threshold; k, _ = c.Next() {
		// Key format: %020d|collection|docID
		if parts := strings.SplitN(string(k), "|", 3); len(parts) == 3 {
			fn(parts[1], parts[2])
		}
	}
}

// ttlKey builds the forward TTL bucket key.
func ttlKey(expiresAt int64, collection, docID string) []byte {
	return []byte(fmt.Sprintf("%020d|%s|%s", expiresAt, collection, docID))
}

// ttlRevKey builds the reverse TTL lookup key.
func ttlRevKey(collection, docID string) []byte {
	return []byte(collection + "|" + docID)
}
