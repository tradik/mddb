package main

import (
	"errors"
	"fmt"
	"slices"

	"mddb/internal/binlog"
	json "mddb/internal/jsonx"
	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// maxVolumeTxBytes is how much raw pixel data one transaction writes: large
// enough to make a commit worth its cost, small enough not to hold up other
// writers or to need much memory.
const maxVolumeTxBytes = 8 << 20

// volumeWriter stores the slices of one series: writeSlice for each of them,
// then finish. Until finish the series has no manifest, or the one from before.
// After an error the writer must be dropped; what it stored goes with the
// document or is overwritten by the next import. It is not safe for
// concurrent use.
type volumeWriter struct {
	// manifest is what finish writes. The caller may set Statistics, Window
	// and GeometryIssues until then; everything else belongs to the writer.
	manifest volume.Manifest

	s       *Server
	ref     volumeRef
	index   map[string]int // position in manifest.Slices by hash
	pending []volumeChunk
	bytes   int // raw size of pending
}

// volumeChunk is one sealed band waiting for its transaction.
type volumeChunk struct {
	key, value []byte
}

// newVolumeWriter starts storing slices for a series document. header holds
// what is known before the first slice: the size and value format, spacing and
// geometry; BandRows, Slices and SeriesDocId are set here. When the document has pixels
// already, the new slices are merged with them, and a header they cannot be
// merged with is refused (volume.ErrMergeMismatch) before anything is written.
func (s *Server) newVolumeWriter(collection, docID string, header volume.Manifest) (*volumeWriter, error) {
	var err error
	if header.BandRows, _, err = volume.Plan(header.Rows, header.Cols); err != nil {
		return nil, err
	}
	header.Slices, header.SeriesDocId = nil, docID
	stored, err := s.openVolume(collection, docID)
	switch {
	case errors.Is(err, errVolumeNotFound):
	case err != nil:
		return nil, err
	default:
		if err := checkMergeable(stored.manifest, header); err != nil {
			return nil, err
		}
		header.BandRows = stored.manifest.BandRows
	}
	return &volumeWriter{manifest: header, s: s, ref: volumeRef{collection, docID}, index: map[string]int{}}, nil
}

// checkMergeable reports whether slices described by header can join stored:
// it merges stored with its own slices under the new header.
func checkMergeable(stored, header volume.Manifest) error {
	if stored.Rows != header.Rows || stored.Cols != header.Cols {
		return fmt.Errorf("%w: different slice size", volume.ErrMergeMismatch)
	}
	header.BandRows, header.Slices = stored.BandRows, stored.Slices
	header.Finalize()
	_, err := stored.Merge(header)
	return err
}

// writeSlice stores one slice: values are its Rows×Cols stored values in row
// order, slice its hash, position and rescale; the rest of slice is computed
// here. values may be reused after the call. A slice written twice replaces
// the first.
func (w *volumeWriter) writeSlice(slice volume.Slice, values []uint16) error {
	m := &w.manifest
	if len(values) != m.Rows*m.Cols {
		return fmt.Errorf("%w: a slice of %d values, expected %d×%d", volume.ErrInvalidSize, len(values), m.Rows, m.Cols)
	}
	slice.Bands, slice.StoredBytes = 0, 0
	slice.RawBytes = 2 * int64(len(values))
	slice.Digest = volume.SliceDigest(values)
	for band := range slices.Chunk(values, m.BandRows*m.Cols) {
		suffix, keyErr := volume.ChunkKey(slice.SopHash, slice.Bands)
		chunk, err := volume.EncodeBand(band, m.Cols)
		sealed, sealErr := sealForCollection(chunk, w.ref.collection)
		if err = errors.Join(keyErr, err, sealErr); err != nil {
			return err
		}
		if err := w.queue(volumeChunk{w.ref.key(suffix), sealed}, 2*len(band)); err != nil {
			return err
		}
		slice.Bands++
		slice.StoredBytes += int64(len(chunk))
	}
	if i, again := w.index[slice.SopHash]; again {
		m.Slices[i] = slice
		return nil
	}
	w.index[slice.SopHash] = len(m.Slices)
	m.Slices = append(m.Slices, slice)
	return nil
}

// queue keeps a chunk of rawBytes for the next transaction, writing the ones
// before it first when it no longer fits.
func (w *volumeWriter) queue(chunk volumeChunk, rawBytes int) error {
	if w.bytes+rawBytes > maxVolumeTxBytes {
		if err := w.flush(); err != nil {
			return err
		}
	}
	w.pending = append(w.pending, chunk)
	w.bytes += rawBytes
	return nil
}

// flush writes the pending chunks in one transaction.
func (w *volumeWriter) flush() error {
	if len(w.pending) == 0 {
		return nil
	}
	err := w.s.updateLogged(w.ref.collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		for _, c := range w.pending {
			if err := putVolumeValue(tx, bo, c.key, c.value); err != nil {
				return err
			}
		}
		return nil
	})
	w.pending, w.bytes = nil, 0
	return err
}

// finish writes the remaining chunks, then the manifest, merged with the
// stored one if there is one, and returns it. Statistics is nil in the result
// when the merge changed the set of slices: they have to be computed again
// from the stored slices and saved with putVolumeStatistics.
func (w *volumeWriter) finish() (volume.Manifest, error) {
	if err := w.flush(); err != nil {
		return volume.Manifest{}, err
	}
	written := w.manifest
	written.Finalize()
	return w.s.updateVolumeManifest(w.ref, func(stored volume.Manifest, err error) (volume.Manifest, error) {
		if errors.Is(err, errVolumeNotFound) {
			return written, nil
		}
		if err != nil {
			return volume.Manifest{}, err
		}
		return stored.Merge(written)
	})
}

// putVolumeStatistics stores the statistics and the window of m, a manifest
// that finish or openVolume returned. When the slices have changed since, it
// returns errVolumeChanged and leaves the stored manifest as it is.
func (s *Server) putVolumeStatistics(collection, docID string, m volume.Manifest) error {
	_, err := s.updateVolumeManifest(volumeRef{collection, docID}, func(stored volume.Manifest, err error) (volume.Manifest, error) {
		if err == nil {
			err = checkSameSlices(&m, &stored)
		}
		stored.Statistics, stored.Window = m.Statistics, m.Window
		return stored, err
	})
	return err
}

// updateVolumeManifest replaces a manifest by what change makes of it, in one
// transaction, so two imports of a series do not lose each other's slices.
// change is given the error of reading it, errVolumeNotFound for none.
func (s *Server) updateVolumeManifest(ref volumeRef, change func(volume.Manifest, error) (volume.Manifest, error)) (volume.Manifest, error) {
	var m volume.Manifest
	err := s.updateLogged(ref.collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		var err error
		if m, err = change(ref.loadManifest(tx)); err != nil {
			return err
		}
		if err = m.Validate(); err != nil {
			return err
		}
		data, err := json.Marshal(m)
		sealed, sealErr := sealForCollection(data, ref.collection)
		if err = errors.Join(err, sealErr); err == nil {
			err = putVolumeValue(tx, bo, ref.key(volume.ManifestKey), sealed)
		}
		return err
	})
	if err != nil {
		return volume.Manifest{}, err
	}
	dicomVolumes.forget(string(ref.key("")))
	return m, nil
}

// putVolumeValue stores a sealed value and records it for followers. Like
// putImageBytes it creates the bucket when the file has none yet.
func putVolumeValue(tx *bolt.Tx, bo *binlog.BinlogOps, key, value []byte) error {
	b, err := tx.CreateBucketIfNotExists(bucketVolumes)
	if err == nil {
		bo.Put(string(bucketVolumes), key, value)
		err = b.Put(key, value)
	}
	return err
}
