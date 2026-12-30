package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"mddb/internal/binlog"
	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
)

// Stored pixels go wherever their document and collection go: deletes, key
// rotation, a change of layout, corpus packs, placement and replication.

// Every kind of document delete removes the pixels of that document and of no
// other, also when one document ID is the start of another.
func TestDocumentDeleteRemovesVolume(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "ct", "a", "en", "series", nil)
	id := genID("ct", "a", "en")
	longer := id + "|en"
	for _, docID := range []string{id, longer} {
		storeVolume(t, s, "ct", docID, 4, 4, 0, 1)
	}
	if err := s.deleteDocumentInternal("ct", "a", "en"); err != nil {
		t.Fatal(err)
	}
	if n := volumeKeys(t, s, "ct", id); n != 0 {
		t.Errorf("%d keys left of the deleted document", n)
	}
	assertVolume(t, s, "ct", longer, 4, 4, 0, 1)
}

// An unfinished import leaves chunks without a manifest; a delete finds them.
// A document without pixels costs no write, and a delete that fails is
// logged.
func TestDeleteVolume(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	w, err := s.newVolumeWriter("ct", "partial", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(0), volumeValues(4, 4, 0)); err != nil {
		t.Fatal(err)
	}
	if err := w.flush(); err != nil || volumeKeys(t, s, "ct", "partial") != 1 {
		t.Fatalf("no chunk stored: %v", err)
	}
	s.deleteVolume("ct", "partial")
	if n := volumeKeys(t, s, "ct", "partial"); n != 0 {
		t.Errorf("%d chunks of an unfinished import left", n)
	}
	lastWrite := func() (id int) {
		_ = s.DBViewC("ct", func(tx *bolt.Tx) error { id = tx.ID(); return nil })
		return id
	}
	before := lastWrite()
	s.deleteVolume("ct", "partial")
	if lastWrite() != before {
		t.Error("a delete with nothing to remove wrote to the database")
	}
	nestBucket(t, s, "ct", string(bucketVolumes), volumeRef{"ct", "nested"}.key("m"))
	s.deleteVolume("ct", "nested")
	closeStorage(t, s, "ct")
	s.deleteVolume("ct", "partial")
}

// A collection delete takes the pixels of the collection and of no other,
// and fails as a whole when it cannot.
func TestCollectionDeleteRemovesVolumes(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for _, c := range []string{"ct", "ct2"} {
		addTestDoc(t, s, c, "a", "en", "series", nil)
		storeVolume(t, s, c, genID(c, "a", "en"), 4, 4, 0, 1)
	}
	if _, err := s.deleteCollection("ct"); err != nil {
		t.Fatal(err)
	}
	if n := volumeKeys(t, s, "ct", genID("ct", "a", "en")); n != 0 {
		t.Errorf("%d keys left of the deleted collection", n)
	}
	assertVolume(t, s, "ct2", genID("ct2", "a", "en"), 4, 4, 0, 1)
	nestBucket(t, s, "ct2", string(bucketVolumes), volumeRef{"ct2", "nested"}.key("m"))
	if _, err := s.deleteCollection("ct2"); err == nil {
		t.Error("a failed delete inside the transaction was reported as done")
	}
}

// After a key rotation the old key can go: manifest and chunks are readable
// with the new one alone.
func TestRotationCoversVolumes(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	job := rotateKeys(t, s, "", func() { storeVolume(t, s, "vault", "series", 4, 4, 0, 1) }, "vault")
	if job.Status != RotationCompleted || job.Errors != 0 || job.Reencrypted != 3 {
		t.Fatalf("rotation: %+v", job)
	}
	assertVolume(t, s, "vault", "series", 4, 4, 0, 1)
}

// Splitting a database into collection files and merging it back moves every
// value.
func TestSplitAndMergeCarryVolumes(t *testing.T) {
	t.Setenv("MDDB_STORAGE_LAYOUT", "single")
	s, cleanup := newHandlerTestServer(t)
	storeVolume(t, s, "ct", "series", 4, 4, 0, 1)
	before := bucketContent(t, s.DB, bucketVolumes)
	copied := filepath.Join(t.TempDir(), "copy.db")
	if err := s.DB.View(func(tx *bolt.Tx) error { return tx.CopyFile(copied, 0o600) }); err != nil {
		t.Fatal(err)
	}
	cleanup()

	assertMoved := func(path string) {
		t.Helper()
		db, err := bolt.Open(path, 0o600, &bolt.Options{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		got := bucketContent(t, db, bucketVolumes)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Fatalf("%d of 3 values", len(got))
		}
		for k, v := range before {
			if got[k] != v {
				t.Fatal("a value changed on the way")
			}
		}
	}
	if code := runSplitCollections(copied); code != 0 {
		t.Fatalf("split exit %d", code)
	}
	assertMoved(filepath.Join(collectionDir(copied), collectionFileName("ct")))
	if code := runMergeCollections(copied); code != 0 {
		t.Fatalf("merge exit %d", code)
	}
	assertMoved(copied)
}

// bucketContent is everything in one bucket, nil when db does not have it.
func bucketContent(t *testing.T, db *bolt.DB, name []byte) map[string]string {
	t.Helper()
	var out map[string]string
	if err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(name)
		if b == nil {
			return nil
		}
		out = map[string]string{}
		return b.ForEach(func(k, v []byte) error {
			out[string(k)] = string(v)
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// A corpus pack carries the pixels of its collection. One without pixels has
// no bucket for them, so a server that does not know the bucket installs it.
func TestCorpusPackCarriesVolumes(t *testing.T) {
	for _, layout := range corpusLayouts {
		t.Run(layout, func(t *testing.T) {
			t.Setenv("MDDB_STORAGE_LAYOUT", layout)
			src := corpusServer(t, 256)
			seedCorpus(t, src)
			packed := func() map[string]string {
				b, err := src.prepareCorpus(corpusBuildRequest{Collection: "docs", License: "MIT"})
				if err != nil {
					t.Fatal(err)
				}
				defer b.close()
				db, err := openBolt(filepath.Join(b.work, corpusMemberName(b.manifest.Format, 0)), &bolt.Options{Timeout: time.Second})
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = db.Close() }()
				return bucketContent(t, db, bucketVolumes)
			}
			if packed() != nil {
				t.Fatal("a pack without pixels has a bucket older servers refuse")
			}
			id := genID("docs", "tls", "en")
			storeVolume(t, src, "docs", id, 4, 4, 0, 1)
			if n := len(packed()); n != 3 {
				t.Fatalf("%d values in the pack, want 3", n)
			}
			dst := corpusServer(t, 256)
			assertPackInstalled(t, dst, buildPack(t, src, "docs"))
			assertVolume(t, dst, "docs", id, 4, 4, 0, 1)
		})
	}
}

func TestDropEmptyVolumesOfAnyFile(t *testing.T) {
	if err := dropEmptyVolumes(t.TempDir()); err == nil {
		t.Error("a directory was opened as a snapshot")
	}
	if err := dropEmptyVolumes(filepath.Join(t.TempDir(), "bare.db")); err != nil {
		t.Errorf("a file without the bucket: %v", err)
	}
}

// Moving a collection to another node copies its pixels.
func TestPlacementExportCarriesVolumes(t *testing.T) {
	tp := startTestPlacement(t, map[string]int{"meta": 1, "g2": 1}, "meta")
	src := tp.leader("g2")
	c := nameIn(t, src.s.placement, "g2")
	storeVolume(t, src.s, c, "series", 1024, 1024, 0, 1, 2) // 6 chunks of 1 MiB raw
	client, err := tp.leader("meta").s.placement.leaderClient("g2")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stream, err := client.ExportKeys(withReplicationSecret(ctx), &proto.ExportKeysRequest{Collection: c})
	if err != nil {
		t.Fatal(err)
	}
	for got := 0; ; {
		chunk, err := stream.Recv()
		if err != nil {
			t.Fatalf("after %d values: %v", got, err)
		}
		for _, e := range chunk.Entries {
			if e.BucketName == string(bucketVolumes) {
				got++
			}
		}
		if chunk.SnapshotDone {
			if got != 7 {
				t.Fatalf("%d values copied, want 7", got)
			}
			return
		}
	}
}

// A follower that replays the log has the pixels, and loses them with the
// document.
func TestVolumesReplicate(t *testing.T) {
	leader, cleanLeader := newHandlerTestServer(t)
	defer cleanLeader()
	follower, cleanFollower := newHandlerTestServer(t)
	defer cleanFollower()
	bl, err := binlog.NewBinlog(filepath.Join(t.TempDir(), "log.db"), binlog.BinlogConfig{RetentionInterval: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bl.Close() }()
	leader.Binlog = bl
	applier := NewReplicationApplier(follower)
	applied := uint64(0)
	replay := func() {
		t.Helper()
		entries, err := bl.ReadFrom(applied)
		if err != nil {
			t.Fatal(err)
		}
		if err := applier.ApplyBatch(entries); err != nil {
			t.Fatal(err)
		}
		applied = bl.CurrentLSN()
	}
	storeVolume(t, leader, "ct", "series", 4, 4, 0, 1)
	replay()
	assertVolume(t, follower, "ct", "series", 4, 4, 0, 1)
	leader.deleteVolume("ct", "series")
	replay()
	if n := volumeKeys(t, follower, "ct", "series"); n != 0 {
		t.Errorf("%d keys left on the follower", n)
	}
}
