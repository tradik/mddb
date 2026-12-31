package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"

	"mddb/internal/encryption"
	"mddb/internal/storage"
)

// rotateKeys seals with key 1 what seed writes to the encrypted collections,
// runs a rotation of only to key 2 and leaves the server with key 2 alone.
func rotateKeys(t *testing.T, s *Server, only string, seed func(), collections ...string) *RotationJob {
	t.Helper()
	k1, k2 := envBase64Key(t), envBase64Key(t)
	use := func(e *encryption.Encryptor) {
		for _, c := range collections {
			e.SetCollectionEnabled(c, true)
		}
		SetGlobalEncryptor(e)
		s.Encryptor = e
	}
	t.Cleanup(func() { SetGlobalEncryptor(nil) })
	use(withKey(t, k1, "1", ""))
	seed()

	prev, err := json.Marshal([]prevKeyEntry{{ID: 1, Key: k1}})
	if err != nil {
		t.Fatal(err)
	}
	both := withKey(t, k2, "2", string(prev))
	use(both)
	rm := NewRotationManager(s, both)
	job := &RotationJob{ID: "rot-test"}
	rm.jobs[job.ID] = job
	rm.run(context.Background(), job, only)
	use(withKey(t, k2, "2", ""))
	return rm.Get(job.ID)
}

// An image's bytes are sealed like its document: a rotation re-seals both, so
// the old key can be removed.
func TestRotationCoversImageBytes(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	png := solidPNG(20, 20, fixtureRed)
	id := genID("vault", "a", "en")
	job := rotateKeys(t, s, "", func() {
		addTestDoc(t, s, "vault", "a", "en", "alt", nil)
		if err := s.putImageBytes("vault", id, png); err != nil {
			t.Fatal(err)
		}
	}, "vault")
	if job.Status != RotationCompleted || job.Errors != 0 {
		t.Fatalf("rotation: %+v", job)
	}
	if !bytes.Equal(s.imageBytes("vault", id), png) {
		t.Fatal("the image cannot be read once the old key is gone")
	}
	if err := assertDocsReadable(t, s, "vault", 1); err != nil {
		t.Fatal(err)
	}
}

// A rotation of one collection leaves the images of the others as they are,
// and passes over a key that names no collection.
func TestRotationOfOneCollectionLeavesOtherImages(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	png := solidPNG(20, 20, fixtureRed)
	job := rotateKeys(t, s, "vault", func() {
		for _, c := range []string{"vault", "other"} {
			if err := s.putImageBytes(c, genID(c, "a", "en"), png); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.DBUpdateC("vault", func(tx *bolt.Tx) error {
			return tx.Bucket(bucketImages).Put([]byte("garbage"), []byte("x"))
		}); err != nil {
			t.Fatal(err)
		}
	}, "vault", "other")
	if job.Scanned != 1 || job.Reencrypted != 1 {
		t.Fatalf("rotation of one collection: %+v", job)
	}
	if s.imageBytes("vault", genID("vault", "a", "en")) == nil {
		t.Error("the rotated collection's image cannot be read")
	}
	if s.imageBytes("other", genID("other", "a", "en")) != nil {
		t.Error("another collection's image was rotated too")
	}
}

// Entries a rotation has nothing to do for, and one it re-seals from the
// format before key IDs.
func TestRotationOfSingleEntries(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	e := withKey(t, envBase64Key(t), "2", "")
	rm := NewRotationManager(s, e)
	current, err := e.EncryptAlways([]byte("now"))
	if err != nil {
		t.Fatal(err)
	}
	legacy := append(bytes.Clone(encryption.MagicV1), current[encryption.MagicLen+encryption.KeyIDLen:]...)
	for name, v := range map[string][]byte{"plain": []byte("text"), "current": current, "legacy": legacy} {
		if err := s.DBUpdateC("c", func(tx *bolt.Tx) error {
			return tx.Bucket(bucketImages).Put(imageBytesKey("c", name), v)
		}); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]bool{"plain": false, "current": false, "legacy": true, "missing": false} {
		if rewrote, err := rm.processOne(string(bucketImages), imageBytesKey("c", name)); err != nil || rewrote != want {
			t.Errorf("%s: rewrote %v (%v), want %v", name, rewrote, err, want)
		}
	}
	if rewrote, err := rm.processOne("docs", []byte("garbage")); err != nil || rewrote {
		t.Errorf("a key of no collection: %v %v", rewrote, err)
	}
	if rewrote, err := rm.processOne("volumes-of-later", imageBytesKey("c", "x")); err != nil || rewrote {
		t.Errorf("a bucket that does not exist: %v %v", rewrote, err)
	}
}

// A value written or deleted while the rotation was sealing the old one is
// not replaced by it.
func TestRotationKeepsAConcurrentWrite(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	rm := NewRotationManager(s, withKey(t, envBase64Key(t), "2", ""))
	id := genID("c", "a", "en")
	if err := s.putImageBytes("c", id, []byte("newer")); err != nil {
		t.Fatal(err)
	}
	for _, key := range [][]byte{imageBytesKey("c", id), imageBytesKey("c", "deleted")} {
		if replaced, err := rm.replaceSealed("c", string(bucketImages), key, []byte("older"), []byte("older, sealed")); err != nil || replaced {
			t.Errorf("%s: replaced %v (%v)", key, replaced, err)
		}
	}
	if got := s.imageBytes("c", id); string(got) != "newer" {
		t.Errorf("the newer value became %q", got)
	}
	if s.imageBytes("c", "deleted") != nil {
		t.Error("a deleted value came back")
	}
}

// A rotation that cannot run to its end says so.
func TestRotationReportsFailures(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	e := withKey(t, envBase64Key(t), "2", "")
	rm := NewRotationManager(s, e)
	unknown := append(bytes.Clone(encryption.MagicV2), 99)
	unknown = append(unknown, make([]byte, encryption.NonceLen+16)...)
	if err := s.DBUpdateC("c", func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("docs")).Put([]byte("garbage"), []byte("x")); err != nil {
			return err
		}
		return tx.Bucket(bucketImages).Put(imageBytesKey("c", "a"), unknown)
	}); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context) *RotationJob {
		job := &RotationJob{ID: newRotationID()}
		rm.jobs[job.ID] = job
		rm.run(ctx, job, "")
		return rm.Get(job.ID)
	}
	// A file from before the bucket existed has none.
	if err := s.DBUpdateC("c", func(tx *bolt.Tx) error { return tx.DeleteBucket([]byte("rev")) }); err != nil {
		t.Fatal(err)
	}
	if job := run(context.Background()); job.Status != RotationCompleted || job.Errors != 1 ||
		!strings.Contains(job.LastError, `bucket images of collection "c"`) || !strings.Contains(job.LastError, storage.KeyRef(string(imageBytesKey("c", "a")))) ||
		strings.Contains(job.LastError, string(imageBytesKey("c", "a"))) {
		t.Errorf("an entry sealed with an unknown key: %+v", job)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if job := run(cancelled); job.Status != RotationFailed {
		t.Errorf("a cancelled rotation: %+v", job)
	}
	rm.current = &RotationJob{ID: "running"}
	if st, err := rm.Status(); err != nil || st.CurrentJobID != "running" || len(st.Collections) != 0 {
		t.Errorf("status during a job: %+v %v", st, err)
	}
	closeStorage(t, s, "c")
	if job := run(context.Background()); job.Status != RotationFailed || job.LastError == "" {
		t.Errorf("a rotation of a closed database: %+v", job)
	}
	if _, err := rm.Status(); err == nil {
		t.Error("status of a closed database")
	}
	if _, err := rm.processOne("docs", storage.DocKey("c", "a")); err == nil {
		t.Error("an entry of a closed database was read")
	}
}
