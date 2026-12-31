package main

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// Stored pixels are what was written, for the series it was written for, or
// they are not used at all.

// intSwap exchanges two stored values of a collection.
func intSwap(t *testing.T, s *Server, collection string, a, b []byte) {
	t.Helper()
	if err := s.DBUpdateC(collection, func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketVolumes)
		x, y := bytes.Clone(bucket.Get(a)), bytes.Clone(bucket.Get(b))
		if x == nil || y == nil || bytes.Equal(x, y) {
			t.Fatal("there is nothing to swap")
		}
		return errors.Join(bucket.Put(a, y), bucket.Put(b, x))
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDicomSwappedPixels(t *testing.T) {
	const otherKey = impStudyKey + "/2.25.6"
	series, other := volumeRef{"docs", genID("docs", impSeriesKey, "en_US")}, volumeRef{"docs", genID("docs", otherKey, "en_US")}
	chunk := func(ref volumeRef, n string) []byte {
		suffix, err := volume.ChunkKey(volume.SopHash("2.25.5000"+n, 1), 0)
		if err != nil {
			t.Fatal(err)
		}
		return ref.key(suffix)
	}
	for name, swap := range map[string][2][]byte{
		"two slices":    {chunk(series, "1"), chunk(series, "2")},
		"two series":    {chunk(series, "1"), chunk(other, "3")},
		"two manifests": {series.key(volume.ManifestKey), other.key(volume.ManifestKey)},
	} {
		t.Run(name, func(t *testing.T) {
			s := impServer(t)
			impWant(t, impUpload(t, s, nil, impFile(1), impFile(2), impFile(3, impOtherSeries), impFile(4, impOtherSeries)), 200)
			intSwap(t, s, "docs", swap[0], swap[1])
			var log bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
			defer slog.SetDefault(previous)

			_, imageErr := s.dicomImage(t.Context(), &dicomImageRequest{Collection: "docs", Key: impSeriesKey, MaxSize: 1024})
			readErr := s.readDicomSeries(t.Context(), "docs", impSeriesKey, func(d *dicomSeries) error {
				_, err := d.slice(0)
				return err
			})
			for what, err := range map[string]error{"the image": imageErr, "a reading": readErr} {
				if !errors.Is(err, errDicomDamaged) || dicomErrorDetail(err)["status"] != http.StatusInternalServerError {
					t.Errorf("%s: %v", what, err)
				}
			}
			// Nor does another import build on them.
			rec := impUpload(t, s, nil, impFile(9))
			if a := impWant(t, rec, http.StatusInternalServerError); a.Error != errDicomDamaged.Error() {
				t.Errorf("the import: %s", a.Error)
			}
			allOf(t, "the log", log.String(), "level=ERROR")
			noneOf(t, "the log", log.String(), "2.25.", series.docID, "p|")
		})
	}
}

// A slice that an import replaced since the reader was opened is not damaged.
func TestVolumeReplacedWhileReading(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	storeVolume(t, s, "ct", "series", 4, 4, 0)
	r, err := s.openVolume("ct", "series")
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.newVolumeWriter("ct", "series", volumeHeader(4, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(0), volumeValues(4, 4, 7)); err != nil {
		t.Fatal(err)
	}
	if err := w.flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.readSlice(0, nil); !errors.Is(err, errVolumeCorrupt) {
		t.Errorf("before the manifest is written: %v", err)
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.readSlice(0, nil); !errors.Is(err, errVolumeChanged) {
		t.Errorf("after: %v", err)
	}
}

// BenchmarkVolumeReadSlice reads a CT slice; the digest is part of it, and
// digest alone is what it costs.
func BenchmarkVolumeReadSlice(b *testing.B) {
	values := make([]uint16, 512*512)
	for i := range values {
		values[i] = uint16(i%512 + i/512 + i*40503%16) // #nosec G115 -- below 65536
	}
	b.Run("digest", func(b *testing.B) {
		for b.Loop() {
			volume.SliceDigest(values)
		}
	})
	b.Run("read", func(b *testing.B) {
		s, cleanup := newHandlerTestServer(b)
		defer cleanup()
		w, err := s.newVolumeWriter("ct", "series", volumeHeader(512, 512))
		if err == nil {
			err = w.writeSlice(volumeSliceAt(0), values)
		}
		if err == nil {
			_, err = w.finish()
		}
		if err != nil {
			b.Fatal(err)
		}
		r, err := s.openVolume("ct", "series")
		if err != nil {
			b.Fatal(err)
		}
		buffer := slices.Clone(values)
		for b.Loop() {
			if _, err := r.readSlice(0, buffer); err != nil {
				b.Fatal(err)
			}
		}
	})
}
