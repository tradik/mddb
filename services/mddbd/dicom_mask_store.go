package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"mddb/internal/binlog"
	"mddb/internal/segment"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// Stored bits of masks (module dicom). They live next to the pixels, in the
// bucket "volumes", for the same reasons (dicom_store.go):
//
//	msk|collection|docID|{bits}|{slice}  one slice, as segment.Mask.EncodeSlice has it
//
// docID is the ID of the mask document (dicom_mask.go). bits names one set of
// slices: the document says which set is the mask's, so that a new one can be
// written beside it (dicom_mask_put.go). slice has a fixed number of digits. An
// empty slice is not stored, so a lost one looks empty: the document holds the
// number of voxels, and reading compares it.

// errMaskCorrupt: the stored bits are not those that were written.
var errMaskCorrupt = errors.New("stored mask is damaged")

const (
	// maskSliceDigits is the length of the slice number in a key.
	maskSliceDigits = 8
	// maskBitsBytes is how many random bytes, written as hex, name a set.
	maskBitsBytes = 8
)

// maskRef names the stored bits of one mask document.
type maskRef struct {
	collection, docID, bits string
}

// newMaskBits names a new set of bits. A variable only so that a test can make
// a step fail.
var newMaskBits = func() string {
	name := make([]byte, maskBitsBytes)
	_, _ = rand.Read(name) // it never fails: see crypto/rand
	return hex.EncodeToString(name)
}

// maskCollectionPrefix starts the key of every mask of a collection.
func maskCollectionPrefix(collection string) []byte {
	return []byte("msk|" + collection + "|")
}

// maskPrefix starts the keys of every set of bits of one mask document.
func maskPrefix(collection, docID string) []byte {
	return append(maskCollectionPrefix(collection), docID+"|"...)
}

// key is the bucket key of a slice.
func (r maskRef) key(slice int) []byte {
	return fmt.Appendf(maskPrefix(r.collection, r.docID), "%s|%0*d", r.bits, maskSliceDigits, slice)
}

// isMaskSuffix reports whether suffix is what follows maskPrefix in a key: the
// name of a set and a slice, both of fixed length. As with pixels, one document
// ID can be the start of another.
func isMaskSuffix(suffix []byte) bool {
	bits, slice, ok := bytes.Cut(suffix, []byte("|"))
	return ok && len(bits) == hex.EncodedLen(maskBitsBytes) && len(slice) == maskSliceDigits &&
		!bytes.ContainsFunc(bits, func(r rune) bool { return !strings.ContainsRune("0123456789abcdef", r) }) &&
		!bytes.ContainsFunc(slice, func(r rune) bool { return r < '0' || r > '9' })
}

// deleteMask removes the bits of a document that it does not name as its mask:
// all of them once it is deleted. It logs a failure; what stays goes the next
// time.
func (s *Server) deleteMask(collection, docID string) {
	if err := s.deleteUnusedMaskBits(collection, docID); err != nil {
		slog.Warn("removing the bits of a mask failed", "collection", collection, "err", err)
	}
}

// deleteUnusedMaskBits reads the document in the transaction that deletes, so
// the bits of a mask stored meanwhile stay. Every document delete gets here, so
// it writes only when there is something to look at.
func (s *Server) deleteUnusedMaskBits(collection, docID string) error {
	prefix, found := maskPrefix(collection, docID), false
	err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		found = len(prefixedKeys(tx.Bucket(bucketVolumes), prefix, isMaskSuffix)) > 0
		return nil
	})
	if err != nil || !found {
		return err
	}
	return s.updateLogged(collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		used := ""
		if data := tx.Bucket([]byte("docs")).Get(storage.DocKey(collection, docID)); data != nil {
			doc, err := loadDoc(data)
			if err != nil {
				return err
			}
			used = dicomMeta(doc.Meta).text(dicomMetaMaskBits) + "|"
		}
		return deletePrefixedKeys(tx, bo, bucketVolumes, prefix, func(suffix []byte) bool {
			return isMaskSuffix(suffix) && (used == "" || !bytes.HasPrefix(suffix, []byte(used)))
		})
	})
}

// writeMask stores a set of bits. It takes several transactions: until it
// returns, the set is not complete.
func (s *Server) writeMask(ref maskRef, mask *segment.Mask) error {
	// Only the transactions of the pixel writer are used, not its manifest.
	w := &volumeWriter{s: s, ref: volumeRef{collection: ref.collection}}
	var err error
	for slice := 0; err == nil && slice < mask.Dims().Slices; slice++ {
		data := mask.EncodeSlice(slice)
		if data == nil {
			continue
		}
		var sealed []byte
		if sealed, err = sealForCollection(data, ref.collection); err == nil {
			err = w.queue(volumeChunk{ref.key(slice), sealed}, len(sealed))
		}
	}
	return errors.Join(err, w.flush())
}

// readMask returns the mask a set of bits holds, which must have the given
// number of voxels, at least one.
func (s *Server) readMask(ref maskRef, dims segment.Dims, voxels int64) (*segment.Mask, error) {
	mask, err := segment.NewMask(dims)
	if err != nil {
		return nil, err
	}
	err = s.DBViewC(ref.collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketVolumes)
		if b == nil {
			return nil
		}
		for slice := range dims.Slices {
			data, err := maybeDecrypt(b.Get(ref.key(slice)))
			if err != nil {
				return err
			}
			if err := mask.DecodeSliceInto(data, slice); err != nil {
				slog.Error("a stored mask cannot be decoded", "slice", slice, "err", err)
				return errMaskCorrupt
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if n := mask.Count(); n != voxels || n == 0 {
		slog.Error("a stored mask has the wrong size", "voxels", n, "expected", voxels)
		return nil, errMaskCorrupt
	}
	return mask, nil
}
