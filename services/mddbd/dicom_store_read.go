package main

import (
	"fmt"
	"slices"

	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// volumeReader reads the slices of one series, in any order and as often as
// needed. It works from the manifest as it was when opened.
type volumeReader struct {
	s        *Server
	ref      volumeRef
	manifest volume.Manifest
}

// openVolume opens the stored pixels of a series document. Without a manifest
// it returns errVolumeNotFound.
func (s *Server) openVolume(collection, docID string) (*volumeReader, error) {
	r := &volumeReader{s: s, ref: volumeRef{collection, docID}}
	err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		var err error
		r.manifest, err = r.ref.loadManifest(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// loadManifest reads the manifest in tx.
func (r volumeRef) loadManifest(tx *bolt.Tx) (volume.Manifest, error) {
	data, err := r.load(tx, volume.ManifestKey)
	if err != nil {
		return volume.Manifest{}, err
	}
	if data == nil {
		return volume.Manifest{}, errVolumeNotFound
	}
	return volume.DecodeManifest(data)
}

// load returns the unsealed value under a key suffix, nil when there is none.
// It is valid only during tx.
func (r volumeRef) load(tx *bolt.Tx, suffix string) ([]byte, error) {
	b := tx.Bucket(bucketVolumes)
	if b == nil {
		return nil, nil
	}
	return maybeDecrypt(b.Get(r.key(suffix)))
}

// readSlice returns the stored values, Rows×Cols in row order, of the slice at
// index in manifest.Slices. They are raw 16-bit patterns: manifest.Signed says
// whether they are two's complement, and the slice holds its rescale. dst is
// used for the result when it is large enough; nil allocates. After an error
// the content of dst is undefined.
func (r *volumeReader) readSlice(index int, dst []uint16) ([]uint16, error) {
	m := &r.manifest
	if index < 0 || index >= len(m.Slices) {
		return nil, errVolumeSliceRange
	}
	size := m.Rows * m.Cols
	dst = slices.Grow(dst[:0], size)[:size]
	err := r.s.DBViewC(r.ref.collection, func(tx *bolt.Tx) error {
		band := 0
		for values := range slices.Chunk(dst, m.BandRows*m.Cols) {
			if err := r.readBand(tx, m.Slices[index].SopHash, band, values); err != nil {
				return fmt.Errorf("slice %d, band %d: %w", index, band, err)
			}
			band++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return dst, nil
}

// readBand decodes one stored band into dst.
func (r *volumeReader) readBand(tx *bolt.Tx, sopHash string, band int, dst []uint16) error {
	suffix, err := volume.ChunkKey(sopHash, band)
	if err != nil {
		return err
	}
	chunk, err := r.ref.load(tx, suffix)
	if err != nil {
		return err
	}
	if chunk == nil {
		return errVolumeIncomplete
	}
	return volume.DecodeBandInto(dst, chunk, r.manifest.Cols)
}
