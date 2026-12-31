package main

import (
	"context"
	"log/slog"

	"mddb/internal/novelty"
	"mddb/internal/register"

	bolt "go.etcd.io/bbolt"
)

// The vectors of a mask (package novelty): one for every small cube of the
// structure. They are made when a review first needs them and kept beside the
// bits of the mask, under a slice number no scan has. So they go when the mask
// is replaced or deleted, count towards the quota, are encrypted, backed up and
// replicated like it, and never mix with the vectors of texts, which have
// another length and another meaning.

// dicomVectorSlice is the number the vectors of this version are stored under;
// those of a structure with a hollow have the next one.
const dicomVectorSlice = 90_000_000 + 2*novelty.Version

func dicomVectorKey(ref maskRef, hollow bool) []byte {
	if hollow {
		return ref.key(dicomVectorSlice + 1)
	}
	return ref.key(dicomVectorSlice)
}

// dicomVectors are the vectors of a mask with what places them.
type dicomVectors struct {
	collection string
	mask       *dicomMaskInfo
	set        *novelty.Set
	frame      *register.Frame
	// hollow: the fat inside is left out (novelty.Describe).
	hollow bool
}

// maskVectors returns the vectors of a mask, stored or made now.
func (s *Server) maskVectors(ctx context.Context, collection, maskKey string, hollow bool, memory *dicomMemory) (*dicomVectors, error) {
	mask, err := s.loadDicomMask(ctx, collection, maskKey)
	if err != nil {
		return nil, err
	}
	v := &dicomVectors{collection: collection, mask: &mask.dicomMaskInfo, hollow: hollow}
	ref := maskRef{collection, mask.docID, mask.dicomMaskInfo.bits}
	err = s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) error {
		if v.frame, err = d.dicomFrame(); err != nil {
			return err
		}
		if err := d.checkHU(); err != nil {
			return err
		}
		if v.set = s.storedVectors(ref, hollow); v.set != nil {
			return nil
		}
		bounds, _ := mask.Mask.Bounds() // a stored mask has voxels
		box := v.frame.Around(bounds, novelty.MarginMm)
		if err := memory.reserve(ctx, novelty.Bytes(v.frame, box)+partBytes(d, box), errDicomReviewTooLarge); err != nil {
			return err
		}
		part, err := loadDicomPart(ctx, d, box)
		if err != nil {
			return err
		}
		v.set, err = novelty.Describe(ctx, v.frame, mask.Mask, part, hollow)
		return err
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// storedVectors reads the vectors of a set of bits, nil when there are none of
// this version.
func (s *Server) storedVectors(ref maskRef, hollow bool) (set *novelty.Set) {
	_ = s.DBViewC(ref.collection, func(tx *bolt.Tx) error { // what cannot be read is made again
		if b := tx.Bucket(bucketVolumes); b != nil {
			if data, err := maybeDecrypt(b.Get(dicomVectorKey(ref, hollow))); err == nil && data != nil {
				set, _ = novelty.Decode(data)
			}
		}
		return nil
	})
	return set
}

// keepVectors stores the vectors the server made of a mask, if the collection may be written.
// They can always be made again, so a failure is no error of the request.
func (s *Server) keepVectors(v *dicomVectors) {
	ref := maskRef{v.collection, v.mask.docID, v.mask.bits}
	if v.set.Space != nil || effectiveMode(s.Mode, s.Config.HTTP.Mode) == ModeRead || s.collectionReadOnly(v.collection) || s.storedVectors(ref, v.hollow) != nil {
		return
	}
	sealed, err := sealForCollection(v.set.Encode(), v.collection)
	if err == nil {
		w := &volumeWriter{s: s, ref: volumeRef{collection: v.collection}}
		_ = w.queue(volumeChunk{dicomVectorKey(ref, v.hollow), sealed}, len(sealed)) // it fits: nothing is written yet
		err = w.flush()
	}
	if err != nil {
		slog.Warn("the vectors of a mask were not kept", "collection", v.collection, "err", err)
	}
}
