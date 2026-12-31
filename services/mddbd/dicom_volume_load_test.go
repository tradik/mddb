package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"mddb/internal/binlog"
	"mddb/internal/volume"
)

// Memory for a region or an import comes from an unused volume; without any,
// an image in another plane is refused for a while, and the stored slices are
// served on.
func TestDicomVolumeMemory(t *testing.T) {
	segHurry(t)
	s := plnServer(t, serCT())
	if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusOK || len(dicomVolumes.kept) != 1 {
		t.Fatalf("%d, %d kept", rec.Code, len(dicomVolumes.kept))
	}
	memory := &dicomMemory{}
	if err := memory.reserve(t.Context(), dicomMaskMemoryBytes, nil); err != nil || len(dicomVolumes.kept) != 0 {
		t.Fatalf("%v, %d kept", err, len(dicomVolumes.kept))
	}
	rec, _ := serImage(t, s, "&plane=coronal")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" || !strings.Contains(rec.Body.String(), "no memory left") {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if rec, _ := serImage(t, s, ""); rec.Code != http.StatusOK {
		t.Errorf("a stored slice: %d", rec.Code)
	}
	memory.release()
	if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusOK {
		t.Errorf("with memory again: %d", rec.Code)
	}
}

// Nothing decoded outlives the stored pixels, whichever way they go.
func TestDicomVolumeGoesWithThePixels(t *testing.T) {
	s := plnServer(t, serCT())
	ref := volumeRef{"docs", genID("docs", serKey, dicomDocumentLang)}
	for name, c := range map[string]struct {
		change func()
		status int
	}{
		"import again": {func() { serCT().storePixels(t, s, "docs", ref.docID) }, http.StatusOK},
		"a follower": {func() {
			NewReplicationApplier(s).updateInMemoryState(&binlog.BinlogEntry{
				Type: binlog.BinlogPut, BucketName: string(bucketVolumes), Key: ref.key(volume.ManifestKey)})
		}, http.StatusOK},
		"a restore": {s.rebuildInMemoryState, http.StatusOK},
		"the document": {func() {
			if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
				t.Error(err)
			}
		}, http.StatusNotFound},
		"the collection": {func() {
			if _, err := s.deleteCollection("docs"); err != nil {
				t.Error(err)
			}
		}, http.StatusNotFound},
	} {
		serCT().store(t, s, "docs", serKey)
		if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusOK || len(dicomVolumes.kept) != 1 {
			t.Fatalf("%s: %d, %d kept", name, rec.Code, len(dicomVolumes.kept))
		}
		c.change()
		if len(dicomVolumes.kept) != 0 {
			t.Errorf("%s: the decoded volume is still there", name)
		}
		if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != c.status {
			t.Errorf("%s: then %d", name, rec.Code)
		}
	}
}

// The chunks of an import that is still arriving change nothing yet.
func TestDicomVolumeOfAReplicatedChunk(t *testing.T) {
	s := plnServer(t, serCT())
	serImage(t, s, "&plane=coronal")
	for key := range dicomVolumes.kept {
		forgetReplicatedVolume([]byte(key.stored + "p|x|0"))
		if len(dicomVolumes.kept) != 1 {
			t.Error("forgotten")
		}
	}
}

// A damaged or missing chunk is noticed as for a stored slice.
func TestDicomVolumeOfDamagedPixels(t *testing.T) {
	many := serCT() // more than are decoded at once: the rest is given up
	positions := make([]float64, 5*dicomVolumeReaders)
	for i := range positions {
		positions[i] = float64(i)
	}
	many.place(positions...)
	s := plnServer(t, many)
	suffix, err := volume.ChunkKey(many.slices[3].SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := volumeRef{"docs", genID("docs", serKey, dicomDocumentLang)}
	changeVolumeValue(t, s, ref, suffix, []byte("damaged"))
	if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "damaged") {
		t.Errorf("damaged: %d %s", rec.Code, rec.Body)
	}
	changeVolumeValue(t, s, ref, suffix, nil)
	if rec, _ := serImage(t, s, "&plane=coronal"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "incomplete") {
		t.Errorf("missing: %d %s", rec.Code, rec.Body)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := d.reader.readVolume(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if !dicomMaskMemory.TryAcquire(dicomMaskMemoryBytes) {
		t.Fatal("a failed decoding kept its memory")
	}
	dicomMaskMemory.Release(dicomMaskMemoryBytes)
}

// A client that leaves while it waits for memory gets none.
func TestDicomMemoryOfAClientThatLeft(t *testing.T) {
	free := segFill(t, dicomMaskMemory, dicomMaskMemoryBytes)
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if _, err := takeDicomMemory(ctx, 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
	free()
	segFill(t, dicomMaskMemory, dicomMaskMemoryBytes)()
}
