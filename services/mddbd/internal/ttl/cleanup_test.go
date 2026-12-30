package ttl

import (
	"encoding/json"
	"errors"
	"fmt"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"mddb/internal/storage"
	"os"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

// dbReaper is a functional Reaper backed by the test's BoltDB: it deserializes
// docs as plain JSON and deletes them from the docs bucket, so cleanup() can be
// exercised end-to-end without the Server god-object.
type dbReaper struct {
	db     *bolt.DB
	delErr error // when set, DeleteDocument fails (to test the error branch)
}

func (r *dbReaper) LoadDoc(v []byte) (*storage.Doc, error) {
	var d storage.Doc
	if err := json.Unmarshal(v, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *dbReaper) DeleteDocument(collection string, doc *storage.Doc) error {
	if r.delErr != nil {
		return r.delErr
	}
	return r.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("docs")).Delete(storage.DocKey(collection, doc.ID)); err != nil {
			return err
		}
		return SetTx(tx, &binlog.BinlogOps{}, collection, doc.ID, 0)
	})
}

func newReapTTL(t *testing.T) (*TTLManager, *dbReaper, func()) {
	t.Helper()
	f, err := os.CreateTemp("", "ttl_reap_*.db")
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	db, err := bolt.Open(f.Name(), 0600, nil)
	if err != nil {
		_ = os.Remove(f.Name())
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte("docs"))
		return err
	}); err != nil {
		_ = db.Close()
		_ = os.Remove(f.Name())
		t.Fatal(err)
	}
	r := &dbReaper{db: db}
	mgr := NewTTLManager(db, r)
	if err := mgr.EnsureBuckets(); err != nil {
		_ = db.Close()
		_ = os.Remove(f.Name())
		t.Fatal(err)
	}
	cleanup := func() {
		_ = db.Close()
		_ = os.Remove(f.Name())
	}
	return mgr, r, cleanup
}

// putDoc stores a JSON document, with an expiry of its own when expiresAt is
// set, and returns the docID used as its key.
func putDoc(t *testing.T, db *bolt.DB, collection, key string, expiresAt int64) string {
	t.Helper()
	docID := collection + "|" + key + "|en"
	putRaw(t, db, "docs", storage.DocKey(collection, docID),
		storage.Doc{ID: docID, Key: key, Lang: "en", ContentMD: "body", ExpiresAt: expiresAt})
	return docID
}

// putRaw stores a document's JSON under key.
func putRaw(t *testing.T, db *bolt.DB, bucket string, key []byte, doc storage.Doc) {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists([]byte(bucket))
		if err != nil {
			return err
		}
		return b.Put(key, data)
	}); err != nil {
		t.Fatal(err)
	}
}

// indexed is the time the index holds for a document; 0 for none.
func indexed(db *bolt.DB, collection, docID string) (at int64) {
	_ = db.View(func(tx *bolt.Tx) error {
		at = indexedExpiry(tx.Bucket(bucketTTLRev), ttlRevKey(collection, docID))
		return nil
	})
	return at
}

func docExists(db *bolt.DB, collection, docID string) bool {
	exists := false
	_ = db.View(func(tx *bolt.Tx) error {
		exists = tx.Bucket([]byte("docs")).Get(storage.DocKey(collection, docID)) != nil
		return nil
	})
	return exists
}

func TestCleanup_DeletesExpired(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()

	docID := putDoc(t, mgr.db, "blog", "expired", 0)
	if err := mgr.Set("blog", docID, time.Now().Unix()-100); err != nil {
		t.Fatal(err)
	}

	mgr.Cleanup(time.Now().Unix())

	if docExists(mgr.db, "blog", docID) {
		t.Error("expired document should have been deleted by cleanup")
	}
	// TTL reverse entry must be gone too.
	_ = mgr.db.View(func(tx *bolt.Tx) error {
		if tx.Bucket(bucketTTLRev).Get(ttlRevKey("blog", docID)) != nil {
			t.Error("expired TTL reverse entry should be removed")
		}
		return nil
	})
}

func TestCleanup_KeepsNotExpired(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()

	docID := putDoc(t, mgr.db, "blog", "alive", 0)
	if err := mgr.Set("blog", docID, time.Now().Unix()+3600); err != nil {
		t.Fatal(err)
	}

	mgr.Cleanup(time.Now().Unix())

	if !docExists(mgr.db, "blog", docID) {
		t.Error("non-expired document must survive cleanup")
	}
}

func TestCleanup_EmptyBucketNoPanic(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()
	mgr.Cleanup(time.Now().Unix()) // nothing to reap
}

func TestCleanup_MalformedKeySkipped(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()

	// A forward key with only two parts must be skipped, not crash.
	malformed := []byte(fmt.Sprintf("%020d|blogonly", time.Now().Unix()-100))
	if err := mgr.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketTTL).Put(malformed, []byte{})
	}); err != nil {
		t.Fatal(err)
	}
	mgr.Cleanup(time.Now().Unix())
}

func TestCleanup_DeleteErrorKeepsEntry(t *testing.T) {
	mgr, r, done := newReapTTL(t)
	defer done()

	docID := putDoc(t, mgr.db, "blog", "stuck", 0)
	if err := mgr.Set("blog", docID, time.Now().Unix()-100); err != nil {
		t.Fatal(err)
	}
	r.delErr = errors.New("delete failed")

	mgr.Cleanup(time.Now().Unix())

	// Delete failed, so the doc and its TTL entry are intentionally kept.
	if !docExists(mgr.db, "blog", docID) {
		t.Error("document should remain when DeleteDocument fails")
	}
	_ = mgr.db.View(func(tx *bolt.Tx) error {
		if tx.Bucket(bucketTTLRev).Get(ttlRevKey("blog", docID)) == nil {
			t.Error("TTL entry should remain when delete fails")
		}
		return nil
	})
}

// The document decides, not the entry that led to it.
func TestCleanup_TheDocumentDecides(t *testing.T) {
	const now, due, later = 1000, 900, 5000
	for name, c := range map[string]struct {
		docExpires, revExpires int64
		wantKept               bool
		wantIndexed            int64
	}{
		"expired by its own time":                       {docExpires: due},
		"renewed: the entry moves to the document":      {docExpires: later, wantKept: true, wantIndexed: later},
		"TTL in the index alone, as ingest wrote it":    {},
		"the same with a history that never had it":     {revExpires: later},
		"written again without the TTL of its revision": {revExpires: due, wantKept: true},
	} {
		t.Run(name, func(t *testing.T) {
			mgr, _, done := newReapTTL(t)
			defer done()
			docID := putDoc(t, mgr.db, "blog", "d", c.docExpires)
			if c.revExpires > 0 {
				putRaw(t, mgr.db, "rev", append(storage.RevPrefix("blog", docID), '1'), storage.Doc{ExpiresAt: c.revExpires})
			}
			if err := mgr.Set("blog", docID, due); err != nil {
				t.Fatal(err)
			}

			mgr.Cleanup(now)

			if got := docExists(mgr.db, "blog", docID); got != c.wantKept {
				t.Errorf("document kept = %v, want %v", got, c.wantKept)
			}
			if got := indexed(mgr.db, "blog", docID); got != c.wantIndexed {
				t.Errorf("index holds %d, want %d", got, c.wantIndexed)
			}
		})
	}
}

// An entry whose document is gone is removed; one whose document cannot be
// read is left, and so is the document.
func TestCleanup_GoneAndUnreadableDocuments(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()
	if err := mgr.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("docs")).Put(storage.DocKey("blog", "broken"), []byte("{"))
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"gone", "broken"} {
		if err := mgr.Set("blog", id, 900); err != nil {
			t.Fatal(err)
		}
	}

	mgr.Cleanup(1000)

	if indexed(mgr.db, "blog", "gone") != 0 {
		t.Error("the entry of a deleted document was kept")
	}
	if indexed(mgr.db, "blog", "broken") != 900 || !docExists(mgr.db, "blog", "broken") {
		t.Error("a document that cannot be read was deleted or forgotten")
	}
	if err := mgr.resync("blog", "broken"); err == nil {
		t.Error("an unreadable document was taken for one without an expiry")
	}
}

// A stale entry that cannot be written stays for the next pass.
func TestCleanup_RefusedCorrectionKeepsTheEntry(t *testing.T) {
	mgr, _, done := newReapTTL(t)
	defer done()
	if err := mgr.Set("blog", "gone", 900); err != nil {
		t.Fatal(err)
	}
	mgr.SetRouter(readOnlyRouter{boltx.Single{DB: mgr.db}})

	mgr.Cleanup(1000)

	if indexed(mgr.db, "blog", "gone") != 900 {
		t.Error("the entry went without a write")
	}
}

// readOnlyRouter refuses every write.
type readOnlyRouter struct{ boltx.Single }

func (readOnlyRouter) ForWrite(string) (*bolt.DB, error) { return nil, errors.New("read only") }
