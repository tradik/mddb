package main

import (
	"errors"
	"log/slog"

	"mddb/internal/binlog"
	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// Stored pixels of image series (module dicom).
//
// A series is an ordinary document; its decoded pixels live apart, in the
// "volumes" bucket, for the reasons image bytes do (image_store.go):
//
//	vol|collection|docID|m                  manifest (JSON)
//	vol|collection|docID|p|{sopHash}|{band} one band of a slice
//
// The bucket is a collection bucket: it moves with the collection, is in
// every backup, replicates through the binlog and goes when the document or
// the collection goes. Each value is sealed with the collection's encryption.
//
// dicom_store_write.go writes a series, dicom_store_read.go reads it. The
// manifest is written last, so a series that has one has all its chunks. No
// error here names a collection, a document or a key: document IDs of series
// contain identifiers from the source file.

// bucketVolumes holds the pixels of image series.
var bucketVolumes = []byte("volumes")

var (
	// errVolumeNotFound: the document has no stored pixels, or their import
	// has not reached the manifest.
	errVolumeNotFound = errors.New("no stored pixels")
	// errVolumeIncomplete: the manifest lists a chunk that is not stored.
	errVolumeIncomplete = errors.New("stored pixels are incomplete")
	// errVolumeSliceRange: the series has no slice with that index.
	errVolumeSliceRange = errors.New("slice index out of range")
	// errVolumeChanged: the slices are not those the caller worked from.
	errVolumeChanged = errors.New("stored pixels changed meanwhile")
)

// volumeRef names the stored pixels of one series document.
type volumeRef struct {
	collection, docID string
}

// key is the bucket key for a key suffix of package volume.
func (r volumeRef) key(suffix string) []byte {
	return append(volumeCollectionPrefix(r.collection), r.docID+"|"+suffix...)
}

// volumeCollectionPrefix starts every key of a collection.
func volumeCollectionPrefix(collection string) []byte {
	return []byte("vol|" + collection + "|")
}

// isVolumeSuffix reports whether suffix ends a key of the store. Document IDs
// may contain "|", so one ID can be the start of another: what follows the
// prefix decides whose key it is.
func isVolumeSuffix(suffix []byte) bool {
	if string(suffix) == volume.ManifestKey {
		return true
	}
	_, _, err := volume.ParseChunkKey(string(suffix))
	return err == nil
}

// deleteVolume removes the stored pixels of a document, if it has any. Every
// document delete calls it, so it writes only when there is something to
// remove.
func (s *Server) deleteVolume(collection, docID string) {
	prefix := volumeRef{collection, docID}.key("")
	found := false
	err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		found = len(prefixedKeys(tx.Bucket(bucketVolumes), prefix, isVolumeSuffix)) > 0
		return nil
	})
	if err == nil && found {
		err = s.updateLogged(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
			return deletePrefixedKeys(tx, bo, bucketVolumes, prefix, isVolumeSuffix)
		})
	}
	if err != nil {
		slog.Warn("removing the stored pixels of a deleted document failed", "collection", collection, "err", err)
	}
}

// deleteCollectionVolumes removes a collection's stored pixels inside the
// collection delete's transaction, recording each deletion for followers.
func deleteCollectionVolumes(tx *bolt.Tx, collection string, bo *binlog.BinlogOps) error {
	return deletePrefixedKeys(tx, bo, bucketVolumes, volumeCollectionPrefix(collection), anySuffix)
}
