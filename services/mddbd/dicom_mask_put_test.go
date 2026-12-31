package main

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	"mddb/internal/segment"
	"mddb/internal/storage"
)

var mskSerDims = segment.Dims{Slices: serSlices, Rows: serRows, Columns: serCols}

// mskSlices is a new mask with the key "box" of the first count slices of serCT.
func mskSlices(t *testing.T, s *Server, count int) *dicomNewMask {
	t.Helper()
	n := &dicomNewMask{label: "Box", slug: "box", method: dicomMaskImported,
		mask: mskOf(t, mskSerDims, func(slice, _, _ int) bool { return slice < count })}
	if err := s.readDicomSeries(t.Context(), "docs", serKey, func(d *dicomSeries) error { return d.measureMask(t.Context(), n) }); err != nil {
		t.Fatal(err)
	}
	return n
}

// mskHolds requires the mask "box" to be readable with count slices, and
// stored keys in the bucket.
func mskHolds(t *testing.T, s *Server, step string, count, stored int) {
	t.Helper()
	key := dicomMaskKey(serKey, "box")
	m, err := s.loadDicomMask(t.Context(), "docs", key)
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	if want := int64(count * serRows * serCols); m.Mask.Count() != want || m.VoxelCount != want {
		t.Errorf("%s: %d voxels, %d in the document, want %d", step, m.Mask.Count(), m.VoxelCount, want)
	}
	if n := mskKeys(t, s, "docs", mskDocID(key)); n != stored {
		t.Errorf("%s: %d slices stored, want %d", step, n, stored)
	}
}

// Whatever step of a replacement fails, one complete mask is there, and the
// next replacement removes what was left.
func TestReplaceDicomMaskFailures(t *testing.T) {
	s := serServer(t)
	replace := func(count int) error {
		_, _, err := s.storeDicomMask(t.Context(), "docs", serKey, mskSlices(t, s, count))
		return err
	}
	docID := mskDocID(dicomMaskKey(serKey, "box"))
	if err := replace(3); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "stored", 3, 3)
	if err := replace(2); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "replaced", 2, 2)

	broken := maskRef{"docs", docID, mskTestBits}
	mskNextBits(t, broken.bits, func() { nestBucket(t, s, "docs", string(bucketVolumes), broken.key(1)) })
	if err := replace(4); err == nil {
		t.Error("bits that cannot be written were accepted")
	}
	// The nested bucket stands in the way of the clean-up as well.
	mskHolds(t, s, "the bits failed", 2, 3)
	mskUnnest(t, s, broken.key(1))

	mskNextBits(t, mskTestBits, func() {
		doc, err := s.loadDocByRef("docs", dicomMaskKey(serKey, "box"), dicomDocumentLang)
		if err != nil {
			t.Fatal(err)
		}
		// Not seen by the replacement, which has read the document.
		if _, _, err := s.addDocument("docs", doc.Key, doc.Lang, doc.Meta, doc.ContentMD+" Reviewed.", 0, false); err != nil {
			t.Fatal(err)
		}
	})
	serWant(t, "changed meanwhile", replace(4), http.StatusConflict, "changed while it was being stored")
	mskHolds(t, s, "the document failed", 2, 2)

	// A crash after the bits, before the document.
	if err := s.writeMask(broken, mskSlices(t, s, 4).mask); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "crashed", 2, 6)
	if err := replace(3); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "replaced after a crash", 3, 3)

	// Old bits that cannot be removed do not matter to the new mask.
	stuck := mskRef(t, s, "docs", docID)
	nestBucket(t, s, "docs", string(bucketVolumes), stuck.key(serSlices))
	if err := replace(1); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "the clean-up failed", 1, 5)
	mskUnnest(t, s, stuck.key(serSlices))
	if err := replace(2); err != nil {
		t.Fatal(err)
	}
	mskHolds(t, s, "cleaned up", 2, 2)

	cmpBreakDoc(t, s, dicomMaskKey(serKey, "box"), dicomDocumentLang)
	if err := replace(1); err == nil {
		t.Error("a document that cannot be read was replaced")
	}
}

// Replacements at the same time end with one of the masks, whole, and nobody
// who reads meanwhile sees anything but a whole mask.
func TestReplaceDicomMaskConcurrently(t *testing.T) {
	s := serServer(t)
	masks := []*dicomNewMask{mskSlices(t, s, 1), mskSlices(t, s, 2), mskSlices(t, s, 4)}
	if _, _, err := s.storeDicomMask(t.Context(), "docs", serKey, masks[0]); err != nil {
		t.Fatal(err)
	}
	var writers, reader sync.WaitGroup
	done := make(chan struct{})
	reader.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			// Two replacements during one reading are more than it tries again for.
			if _, err := s.loadDicomMask(t.Context(), "docs", dicomMaskKey(serKey, "box")); err != nil && !errors.Is(err, errDicomMaskDamaged) {
				t.Error(err)
			}
		}
	})
	for _, n := range masks[1:] {
		writers.Go(func() {
			for range 5 {
				if _, _, err := s.storeDicomMask(t.Context(), "docs", serKey, n); err != nil {
					t.Error(err)
				}
			}
		})
	}
	writers.Wait()
	close(done)
	reader.Wait()
	m, err := s.loadDicomMask(t.Context(), "docs", dicomMaskKey(serKey, "box"))
	if err != nil {
		t.Fatal(err)
	}
	count := int(m.VoxelCount / (serRows * serCols))
	if count != 2 && count != 4 {
		t.Errorf("%d slices", count)
	}
	mskHolds(t, s, "at the end", count, count)
}

// A series that is deleted while a mask of it is being stored takes the mask
// with it, a new one and one that replaces another.
func TestStoreDicomMaskOfADeletedSeries(t *testing.T) {
	for _, replaced := range []bool{false, true} {
		s := serServer(t)
		if replaced {
			if _, _, err := s.storeDicomMask(t.Context(), "docs", serKey, mskSlices(t, s, 2)); err != nil {
				t.Fatal(err)
			}
		}
		mask, key := mskSlices(t, s, 3), dicomMaskKey(serKey, "box")
		mskNextBits(t, mskTestBits, func() {
			if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
				t.Fatal(err)
			}
		})
		_, _, err := s.storeDicomMask(t.Context(), "docs", serKey, mask)
		serWant(t, "deleted meanwhile", err, http.StatusNotFound, "no such series")
		if _, err := s.loadDocByRef("docs", key, dicomDocumentLang); !errors.Is(err, errDocNotFound) {
			t.Errorf("the document of the mask, replaced %v: %v", replaced, err)
		}
		if n := mskKeys(t, s, "docs", mskDocID(key)); n != 0 {
			t.Errorf("%d slices of the mask are left, replaced %v", n, replaced)
		}
		// Somebody else deleted the mask first.
		w := &dicomMaskWrite{series: &storage.Doc{Key: serKey}, key: key}
		serWant(t, "both deleted", s.dropDicomOrphan("docs", w.series.Key, w.key), http.StatusNotFound, "no such series")
	}
	s := serServer(t)
	cfg := &CollectionConfig{ReadOnly: true}
	if _, _, err := s.storeDicomMask(t.Context(), "docs", serKey, mskSlices(t, s, 2)); err != nil {
		t.Fatal(err)
	}
	mskConfigure(t, s, &CollectionConfig{})
	if err := s.CollectionManager.put("docs", cfg); err != nil {
		t.Fatal(err)
	}
	w := &dicomMaskWrite{series: &storage.Doc{Key: "gone"}, key: dicomMaskKey(serKey, "box")}
	if err := s.dropDicomOrphan("docs", w.series.Key, w.key); asReadOnlyError(err) == nil {
		t.Errorf("a mask that cannot be deleted: %v", err)
	}
}
