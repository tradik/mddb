package main

import (
	"errors"
	"math"
	"slices"
	"testing"

	"mddb/internal/encryption"
	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// The store of image series pixels: writing, merging, reading, and what it
// answers when something is missing or damaged.

// volumeHeader describes a small series of rows×cols slices lying in planes
// across z.
func volumeHeader(rows, cols int) volume.Manifest {
	return volume.Manifest{
		SubjectId: "S1", Modality: "CT", Rows: rows, Cols: cols, BitsStored: 16, PhotometricInterpretation: "MONOCHROME2",
		Geometry: &volume.Geometry{RowDirection: volume.Vector{1, 0, 0}, ColDirection: volume.Vector{0, 1, 0}, SliceNormal: volume.Vector{0, 0, 1}},
	}
}

// volumeSliceAt is slice n of the synthetic series, n millimetres up.
func volumeSliceAt(n int) volume.Slice {
	return volume.Slice{SopHash: volume.SopHash("synthetic", n), ImagePosition: volume.Vector{0, 0, float64(n)}, RescaleSlope: 1, RescaleIntercept: -1024}
}

// volumeValues are the pixels of slice n, different for every n and hard to
// compress, with every bit in use.
func volumeValues(rows, cols, n int) []uint16 {
	out := make([]uint16, rows*cols)
	for i := range out {
		out[i] = uint16((i + 1) * (n + 1) * 40503 % 65536) // #nosec G115 -- below 65536
	}
	return out
}

// storeVolume stores the given slices of the synthetic series.
func storeVolume(t *testing.T, s *Server, collection, docID string, rows, cols int, numbers ...int) volume.Manifest {
	t.Helper()
	w, err := s.newVolumeWriter(collection, docID, volumeHeader(rows, cols))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range numbers {
		if err := w.writeSlice(volumeSliceAt(n), volumeValues(rows, cols, n)); err != nil {
			t.Fatal(err)
		}
	}
	m, err := w.finish()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// assertVolume checks that exactly the given slices are stored, in order, and
// read back bit for bit.
func assertVolume(t *testing.T, s *Server, collection, docID string, rows, cols int, numbers ...int) {
	t.Helper()
	r, err := s.openVolume(collection, docID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.manifest.Slices) != len(numbers) {
		t.Fatalf("%d slices, want %d", len(r.manifest.Slices), len(numbers))
	}
	var buffer []uint16
	for i, n := range numbers {
		if buffer, err = r.readSlice(i, buffer); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(buffer, volumeValues(rows, cols, n)) || r.manifest.Slices[i].Digest != volume.SliceDigest(buffer) {
			t.Fatalf("slice %d is not what was stored", i)
		}
	}
}

// volumeKeys counts the keys a document has in the store.
func volumeKeys(t *testing.T, s *Server, collection, docID string) int {
	t.Helper()
	n := 0
	if err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		n = len(prefixedKeys(tx.Bucket(bucketVolumes), volumeRef{collection, docID}.key(""), isVolumeSuffix))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// changeVolumeValue replaces one stored value; nil removes it.
func changeVolumeValue(t *testing.T, s *Server, ref volumeRef, suffix string, value []byte) {
	t.Helper()
	if err := s.DBUpdateC(ref.collection, func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketVolumes)
		if err != nil || value == nil {
			return errors.Join(err, b.Delete(ref.key(suffix)))
		}
		return b.Put(ref.key(suffix), value)
	}); err != nil {
		t.Fatal(err)
	}
}

// Slices of several bands, with a short last one, come back bit for bit in
// the order of their positions, whatever the order they were written in.
func TestVolumeRoundTrip(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	const rows, cols = 1200, 1024 // bands of 512 rows: 512, 512, 176
	m := storeVolume(t, s, "ct", "series", rows, cols, 2, 0, 1)
	if m.Totals.Slices != 3 || m.Slices[0].Bands != 3 || m.SliceSpacing != 1 || m.Totals.RawBytes != 3*2*rows*cols {
		t.Fatalf("manifest: %+v", m.Totals)
	}
	assertVolume(t, s, "ct", "series", rows, cols, 0, 1, 2)
	if n := volumeKeys(t, s, "ct", "series"); n != 10 {
		t.Fatalf("%d keys, want 9 chunks and a manifest", n)
	}

	r, err := s.openVolume("ct", "series")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{-1, 3} {
		if _, err := r.readSlice(index, nil); !errors.Is(err, errVolumeSliceRange) {
			t.Errorf("slice %d: %v", index, err)
		}
	}
	buffer := make([]uint16, rows*cols)
	if got, err := r.readSlice(1, buffer); err != nil || &got[0] != &buffer[0] {
		t.Errorf("a buffer of the right size was not used: %v", err)
	}
}

// The band height of the manifest is used, also when it is not the one Plan
// gives today, for reading and for slices added later.
func TestVolumeKeepsTheStoredBandHeight(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	w, err := s.newVolumeWriter("ct", "series", volumeHeader(10, 4))
	if err != nil {
		t.Fatal(err)
	}
	w.manifest.BandRows = 3 // as an earlier version may have cut it
	if err := w.writeSlice(volumeSliceAt(0), volumeValues(10, 4, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	if m := storeVolume(t, s, "ct", "series", 10, 4, 1); m.BandRows != 3 || m.Slices[1].Bands != 4 {
		t.Fatalf("band height %d, %d bands", m.BandRows, m.Slices[1].Bands)
	}
	assertVolume(t, s, "ct", "series", 10, 4, 0, 1)
}

// A second import adds its slices and replaces those it repeats. Statistics
// survive only when they still describe the slices, and can be stored anew.
func TestVolumeMerge(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	first := storeVolume(t, s, "ct", "series", 8, 8, 0, 1)
	first.Statistics = &volume.Statistics{Min: -1024, Max: 3000, Mean: 10, StdDev: 5}
	first.Window = &volume.Window{Center: 40, Width: 400}
	if err := s.putVolumeStatistics("ct", "series", first); err != nil {
		t.Fatal(err)
	}
	if again := storeVolume(t, s, "ct", "series", 8, 8, 0, 1); again.Statistics == nil || *again.Window != *first.Window {
		t.Fatalf("the same import again lost the statistics: %+v", again)
	}
	merged := storeVolume(t, s, "ct", "series", 8, 8, 2, 1)
	if merged.Statistics != nil || len(merged.Slices) != 3 {
		t.Fatalf("merged: %d slices, statistics %v", len(merged.Slices), merged.Statistics)
	}
	assertVolume(t, s, "ct", "series", 8, 8, 0, 1, 2)

	// Statistics of the slices before the merge are not taken for the new.
	if err := s.putVolumeStatistics("ct", "series", first); !errors.Is(err, errVolumeChanged) {
		t.Fatalf("outdated statistics: %v", err)
	}
	merged.Statistics = &volume.Statistics{Min: math.NaN()}
	if err := s.putVolumeStatistics("ct", "series", merged); !errors.Is(err, volume.ErrInvalidManifest) {
		t.Fatalf("invalid statistics: %v", err)
	}
	if err := s.putVolumeStatistics("ct", "other", merged); !errors.Is(err, errVolumeNotFound) {
		t.Fatalf("statistics without pixels: %v", err)
	}
	assertVolume(t, s, "ct", "series", 8, 8, 0, 1, 2)
}

// A slice that is in one import twice is stored once, as it came last.
func TestVolumeSliceWrittenTwice(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	w, err := s.newVolumeWriter("ct", "series", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range [][]uint16{volumeValues(4, 4, 7), volumeValues(4, 4, 0)} {
		if err := w.writeSlice(volumeSliceAt(0), values); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	assertVolume(t, s, "ct", "series", 4, 4, 0)
}

// What cannot be stored is refused, and pixels that are there stay readable.
func TestVolumeWriterRefusals(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	storeVolume(t, s, "ct", "series", 4, 4, 0)

	signed := volumeHeader(4, 4)
	signed.Signed = true
	for name, tc := range map[string]struct {
		header volume.Manifest
		want   error
	}{
		"no size":      {volumeHeader(0, 4), volume.ErrInvalidSize},
		"another size": {volumeHeader(4, 5), volume.ErrMergeMismatch},
		"value format": {signed, volume.ErrMergeMismatch},
	} {
		if _, err := s.newVolumeWriter("ct", "series", tc.header); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	w, err := s.newVolumeWriter("ct", "series", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(1), make([]uint16, 15)); !errors.Is(err, volume.ErrInvalidSize) {
		t.Errorf("a short slice: %v", err)
	}
	if err := w.writeSlice(volume.Slice{SopHash: "x"}, make([]uint16, 16)); !errors.Is(err, volume.ErrInvalidKey) {
		t.Errorf("a slice without a hash: %v", err)
	}
	empty, err := s.newVolumeWriter("ct", "empty", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.finish(); !errors.Is(err, volume.ErrInvalidManifest) {
		t.Errorf("a series without slices: %v", err)
	}
	if _, err := s.openVolume("ct", "empty"); !errors.Is(err, errVolumeNotFound) {
		t.Errorf("a refused manifest was stored: %v", err)
	}
	assertVolume(t, s, "ct", "series", 4, 4, 0)
}

// Missing and damaged values are told apart, and no error names the document.
func TestVolumeMissingAndDamaged(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	if _, err := s.openVolume("ct", "series"); !errors.Is(err, errVolumeNotFound) {
		t.Fatalf("no pixels: %v", err)
	}
	storeVolume(t, s, "ct", "series", 4, 4, 0)
	ref := volumeRef{"ct", "series"}
	chunk, err := volume.ChunkKey(volumeSliceAt(0).SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.openVolume("ct", "series")
	if err != nil {
		t.Fatal(err)
	}
	sealed := append(slices.Clone(encryption.MagicV2), make([]byte, 64)...) // no key can open it
	for name, tc := range map[string]struct {
		value []byte
		want  error // nil: any error
	}{
		"missing": {nil, errVolumeIncomplete},
		"damaged": {[]byte("not a chunk"), volume.ErrCorruptBand},
		"sealed":  {sealed, nil},
	} {
		changeVolumeValue(t, s, ref, chunk, tc.value)
		if _, err := r.readSlice(0, nil); err == nil || tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s chunk: %v", name, err)
		}
	}
	r.manifest.Slices[0].SopHash = "x"
	if _, err := r.readSlice(0, nil); !errors.Is(err, volume.ErrInvalidKey) {
		t.Errorf("a manifest without a hash: %v", err)
	}

	w, err := s.newVolumeWriter("ct", "series", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(1), volumeValues(4, 4, 1)); err != nil {
		t.Fatal(err)
	}
	changeVolumeValue(t, s, ref, volume.ManifestKey, sealed)
	if _, err := s.openVolume("ct", "series"); err == nil || errors.Is(err, errVolumeNotFound) {
		t.Errorf("a manifest no key can open: %v", err)
	}
	if _, err := s.newVolumeWriter("ct", "series", volumeHeader(4, 4)); err == nil {
		t.Error("a writer over a manifest that cannot be read")
	}
	if _, err := w.finish(); err == nil {
		t.Error("a manifest that cannot be read was replaced")
	}
}

// Chunks are written in transactions of at most maxVolumeTxBytes, before the
// manifest, and a failed write is reported by whichever call makes it.
func TestVolumeTransactions(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	const rows, cols = 1024, 1024 // 2 MiB a slice, 4 to a transaction
	w, err := s.newVolumeWriter("ct", "series", volumeHeader(rows, cols))
	if err != nil {
		t.Fatal(err)
	}
	write := func(n int) error { return w.writeSlice(volumeSliceAt(n), volumeValues(rows, cols, n)) }
	for n, stored := range []int{0, 0, 0, 0, 8, 8} {
		if err := write(n); err != nil {
			t.Fatal(err)
		}
		if got := volumeKeys(t, s, "ct", "series"); got != stored || w.bytes > maxVolumeTxBytes {
			t.Fatalf("after slice %d: %d chunks stored, want %d; %d bytes pending", n, got, stored, w.bytes)
		}
	}
	if _, err := s.openVolume("ct", "series"); !errors.Is(err, errVolumeNotFound) {
		t.Fatalf("an unfinished series: %v", err)
	}
	// A chunk that cannot be stored fails its transaction, and none of that
	// transaction's chunks stay.
	blocked, err := s.newVolumeWriter("ct", "blocked", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	last, err := volume.ChunkKey(volumeSliceAt(1).SopHash, 0)
	if err != nil {
		t.Fatal(err)
	}
	nestBucket(t, s, "ct", string(bucketVolumes), volumeRef{"ct", "blocked"}.key(last))
	for n := range 2 {
		if err := blocked.writeSlice(volumeSliceAt(n), volumeValues(4, 4, n)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := blocked.finish(); err == nil || volumeKeys(t, s, "ct", "blocked") != 1 {
		t.Errorf("a chunk that cannot be stored: %v", err)
	}
	closeStorage(t, s, "ct")
	for n := 6; n < 8; n++ {
		if err := write(n); err != nil {
			t.Fatal(err)
		}
	}
	if err := write(8); err == nil {
		t.Error("a failed transaction went unnoticed")
	}
	if err := write(9); err != nil { // queued again: the next failure is finish's
		t.Fatal(err)
	}
	if _, err := w.finish(); err == nil {
		t.Error("finish wrote to a closed database")
	}
	if _, err := s.newVolumeWriter("ct", "series", volumeHeader(rows, cols)); err == nil {
		t.Error("a writer on a closed database")
	}
}

// An encrypted collection's pixels are sealed, manifest and chunks; a value
// that cannot be sealed is not stored in the clear.
func TestVolumeEncrypted(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	e := withKey(t, envBase64Key(t), "1", "")
	e.SetCollectionEnabled("vault", true)
	SetGlobalEncryptor(e)
	defer SetGlobalEncryptor(nil)
	storeVolume(t, s, "vault", "series", 4, 4, 0, 1)
	storeVolume(t, s, "open", "series", 4, 4, 0)
	assertVolume(t, s, "vault", "series", 4, 4, 0, 1)
	for collection, want := range map[string]bool{"vault": true, "open": false} {
		if err := s.DBViewC(collection, func(tx *bolt.Tx) error {
			for _, k := range prefixedKeys(tx.Bucket(bucketVolumes), volumeCollectionPrefix(collection), anySuffix) {
				if encryption.IsEncrypted(tx.Bucket(bucketVolumes).Get(k)) != want {
					t.Errorf("%s: a value sealed: %v, want %v", collection, !want, want)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	SetGlobalEncryptor(nil)
	if _, err := s.openVolume("vault", "series"); err == nil {
		t.Error("a sealed manifest was read without a key")
	}
}
