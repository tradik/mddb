package main

import (
	"errors"
	"testing"

	"mddb/internal/segment"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

var mskDims = segment.Dims{Slices: 5, Rows: 6, Columns: 70}

// mskBlock is a mask of 3 slices, 2 rows and 66 columns: slices 0 and 4 are
// empty.
func mskBlock(t *testing.T) *segment.Mask {
	t.Helper()
	return mskOf(t, mskDims, func(slice, row, col int) bool { return slice > 0 && slice < 4 && row < 2 && col >= 2 && col < 68 })
}

const mskBlockVoxels = 3 * 2 * 66

func mskAssert(t *testing.T, s *Server, collection, docID string, want *segment.Mask) {
	t.Helper()
	got, err := s.readMask(maskRef{collection, docID, mskTestBits}, want.Dims(), want.Count())
	if err != nil {
		t.Fatal(err)
	}
	for slice := range want.Dims().Slices {
		if string(got.EncodeSlice(slice)) != string(want.EncodeSlice(slice)) {
			t.Fatalf("slice %d changed", slice)
		}
	}
}

func mskWrite(t *testing.T, s *Server, collection, docID string, mask *segment.Mask) {
	t.Helper()
	if err := s.writeMask(maskRef{collection, docID, mskTestBits}, mask); err != nil {
		t.Fatal(err)
	}
}

func TestMaskRoundTrip(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	// Before the first image or mask a file may lack the bucket.
	if err := s.DBUpdateC("ct", func(tx *bolt.Tx) error {
		if tx.Bucket(bucketVolumes) == nil {
			return nil
		}
		return tx.DeleteBucket(bucketVolumes)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.readMask(maskRef{"ct", "a", mskTestBits}, mskDims, 1); !errors.Is(err, errMaskCorrupt) {
		t.Errorf("no bucket: %v", err)
	}
	mskWrite(t, s, "ct", "a", mskBlock(t))
	mskAssert(t, s, "ct", "a", mskBlock(t))
	if n := mskKeys(t, s, "ct", "a"); n != 3 {
		t.Errorf("%d slices stored, want 3: empty ones are not", n)
	}
	// Another set is apart from it, and goes when no document names it.
	small, ref := mskOf(t, mskDims, func(slice, row, _ int) bool { return slice == 0 && row == 0 }), maskRef{"ct", "a", newMaskBits()}
	if err := s.writeMask(ref, small); err != nil {
		t.Fatal(err)
	}
	mskAssert(t, s, "ct", "a", mskBlock(t))
	if got, err := s.readMask(ref, mskDims, small.Count()); err != nil || got.Count() != small.Count() {
		t.Errorf("the second set: %v", err)
	}
	s.deleteMask("ct", "a")
	if n := mskKeys(t, s, "ct", "a"); n != 0 {
		t.Errorf("%d slices left", n)
	}
}

func TestMaskDamageIsNoticed(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	other := mskOf(t, segment.Dims{Slices: 1, Rows: 6, Columns: 71}, func(int, int, int) bool { return true })
	for name, value := range map[string][]byte{"a lost slice": nil, "other bytes": []byte("x"), "another size": other.EncodeSlice(0)} {
		mskWrite(t, s, "ct", "a", mskBlock(t))
		mskSetSlice(t, s, "ct", "a", 2, value)
		if _, err := s.readMask(maskRef{"ct", "a", mskTestBits}, mskDims, mskBlockVoxels); !errors.Is(err, errMaskCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	mskWrite(t, s, "ct", "a", mskBlock(t))
	if _, err := s.readMask(maskRef{"ct", "a", mskTestBits}, mskDims, mskBlockVoxels-1); !errors.Is(err, errMaskCorrupt) {
		t.Errorf("another number of voxels: %v", err)
	}
	if _, err := s.readMask(maskRef{"ct", "none", mskTestBits}, mskDims, 0); !errors.Is(err, errMaskCorrupt) {
		t.Errorf("a mask without voxels: %v", err)
	}
	if _, err := s.readMask(maskRef{"ct", "a", mskTestBits}, segment.Dims{}, 1); err == nil {
		t.Error("a volume without size was accepted")
	}
}

// Keys hold document IDs of any form; one can be the start of another, or look
// like the pixels of a series.
func TestMaskDeleteTakesNoOther(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "ct", "a", "en", "a mask", nil)
	id := genID("ct", "a", "en")
	ids := []string{id, id + "|en", id + "|" + mskTestBits, id + "|p", id + "2"}
	for _, docID := range ids {
		mskWrite(t, s, "ct", docID, mskBlock(t))
		storeVolume(t, s, "ct", docID, 4, 4, 0, 1)
	}
	if err := s.deleteDocumentInternal("ct", "a", "en"); err != nil {
		t.Fatal(err)
	}
	if n, pixels := mskKeys(t, s, "ct", id), volumeKeys(t, s, "ct", id); n != 0 || pixels != 0 {
		t.Errorf("left of the deleted document: %d slices of the mask, %d keys of pixels", n, pixels)
	}
	for _, docID := range ids[1:] {
		mskAssert(t, s, "ct", docID, mskBlock(t))
		assertVolume(t, s, "ct", docID, 4, 4, 0, 1)
	}
	s.deleteVolume("ct", ids[1])
	mskAssert(t, s, "ct", ids[1], mskBlock(t))
	s.deleteMask("ct", ids[2])
	assertVolume(t, s, "ct", ids[2], 4, 4, 0, 1)
	for suffix, want := range map[string]bool{mskTestBits + "|00000001": true, mskTestBits + "|0000000x": false, mskTestBits + "|0000001": false,
		"0123456789abcdeg|00000001": false, "0123|00000001": false, "00000001": false, mskTestBits + "|" + mskTestBits + "|00000001": false} {
		if isMaskSuffix([]byte(suffix)) != want {
			t.Errorf("isMaskSuffix %s", suffix)
		}
	}
}

func TestCollectionDeleteRemovesMasks(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for _, c := range []string{"ct", "ct2"} {
		addTestDoc(t, s, c, "a", "en", "a mask", nil)
		mskWrite(t, s, c, genID(c, "a", "en"), mskBlock(t))
	}
	if _, err := s.deleteCollection("ct"); err != nil {
		t.Fatal(err)
	}
	if n := mskKeys(t, s, "ct", genID("ct", "a", "en")); n != 0 {
		t.Errorf("%d slices left of the deleted collection", n)
	}
	mskAssert(t, s, "ct2", genID("ct2", "a", "en"), mskBlock(t))
}

func TestRotationCoversMasks(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	job := rotateKeys(t, s, "", func() { mskWrite(t, s, "vault", "a", mskBlock(t)) }, "vault")
	if job.Status != RotationCompleted || job.Errors != 0 || job.Reencrypted != 3 {
		t.Fatalf("rotation: %+v", job)
	}
	mskAssert(t, s, "vault", "a", mskBlock(t))
	SetGlobalEncryptor(nil)
	if _, err := s.readMask(maskRef{"vault", "a", mskTestBits}, mskDims, mskBlockVoxels); err == nil || errors.Is(err, errMaskCorrupt) {
		t.Errorf("read without the key: %v", err)
	}
}

func TestMaskStorageFailures(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	ref := maskRef{"ct", "a", mskTestBits}
	mskWrite(t, s, "ct", "a", mskBlock(t))
	nestBucket(t, s, "ct", string(bucketVolumes), ref.key(1))
	if err := s.writeMask(ref, mskBlock(t)); err == nil {
		t.Error("a slice that cannot be written was accepted")
	}
	if err := s.deleteUnusedMaskBits("ct", "a"); err == nil {
		t.Error("a slice that cannot be removed was")
	}
	// Which bits a document names is not known when it cannot be read.
	if err := s.DBUpdateC("ct", func(tx *bolt.Tx) error { return tx.Bucket([]byte("docs")).Put(storage.DocKey("ct", "b"), []byte("{")) }); err != nil {
		t.Fatal(err)
	}
	mskWrite(t, s, "ct", "b", mskBlock(t))
	if err := s.deleteUnusedMaskBits("ct", "b"); err == nil || mskKeys(t, s, "ct", "b") != 3 {
		t.Errorf("bits of a damaged document were removed: %v", err)
	}
	closeStorage(t, s, "ct")
	s.deleteMask("ct", "a") // logs
}
