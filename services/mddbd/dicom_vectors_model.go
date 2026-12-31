package main

import (
	"context"
	"log/slog"
	"net/http"

	"mddb/internal/novelty"

	bolt "go.etcd.io/bbolt"
)

// The vectors a segmentation model gave with a mask (dicom_segmenter_store.go).
// They are kept beside the bits of the mask as those of the server are
// (dicom_vectors.go), under a number of their own, and belong to the space of that
// version of that model. Unlike those of the server they cannot be made again.

// dicomModelVectorSlice is the slice number they are stored under, which no scan
// has.
const dicomModelVectorSlice = 91_000_000

var errDicomNoModelVectors = dicomReasonError(http.StatusConflict, "noModelVectors",
	"this mask has no vectors of a segmentation model: leave novelty.space out, or review a mask of a model that gives them")

// writeModelVectors stores the vectors of a new mask, if it has any.
func (s *Server) writeModelVectors(ref maskRef, made *dicomModelled) error {
	if made == nil || made.vectors == nil {
		return nil
	}
	sealed, err := sealForCollection(made.vectors.EncodeSpace(made.dimension), ref.collection)
	if err != nil {
		return err
	}
	w := &volumeWriter{s: s, ref: volumeRef{collection: ref.collection}}
	if err := w.queue(volumeChunk{ref.key(dicomModelVectorSlice), sealed}, len(sealed)); err != nil {
		return err
	}
	return w.flush()
}

// modelVectors returns the vectors a model gave with a mask.
func (s *Server) modelVectors(ctx context.Context, collection, maskKey string) (*dicomVectors, error) {
	mask, err := s.loadDicomMask(ctx, collection, maskKey)
	if err != nil {
		return nil, err
	}
	v := &dicomVectors{collection: collection, mask: &mask.dicomMaskInfo}
	if v.set = s.storedModelVectors(maskRef{collection, mask.docID, mask.dicomMaskInfo.bits}); v.set == nil {
		return nil, errDicomNoModelVectors
	}
	err = s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) (err error) {
		v.frame, err = d.dicomFrame()
		return err
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Server) storedModelVectors(ref maskRef) (set *novelty.Set) {
	err := s.DBViewC(ref.collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketVolumes)
		if b == nil {
			return nil
		}
		data, err := maybeDecrypt(b.Get(ref.key(dicomModelVectorSlice)))
		if err == nil && data != nil {
			set, err = novelty.DecodeSpace(data)
		}
		return err
	})
	if err != nil {
		slog.Warn("the vectors of a model cannot be read", "collection", ref.collection, "err", err)
	}
	return set
}

// structureVectors returns the vectors of a mask in the space a request asks for.
func (s *Server) structureVectors(ctx context.Context, collection, maskKey, space string, hollow bool, memory *dicomMemory) (*dicomVectors, error) {
	if space == dicomSourceSegmenter {
		return s.modelVectors(ctx, collection, maskKey)
	}
	return s.maskVectors(ctx, collection, maskKey, hollow, memory)
}

// space is where the vectors come from.
func (v *dicomVectors) space() string {
	if v.set != nil && v.set.Space != nil {
		return dicomSourceSegmenter
	}
	return dicomSourceBuiltin
}

// comparable picks from the masks of one structure those that can have vectors in
// the space of v: outlines of the same version of the same model, or for the
// vectors of the server the current ones.
func (v *dicomVectors) comparable(masks []dicomMaskInfo) []dicomMaskInfo {
	if v.set.Space == nil {
		return currentOutlines(masks)
	}
	var out []dicomMaskInfo
	for i := range masks {
		if m := masks[i].model(); m != nil && *m == *v.mask.model() {
			out = append(out, masks[i])
		}
	}
	return out
}

// dicomVectorSpace says which vectors were compared.
type dicomVectorSpace struct {
	// Source is builtin or segmenter; Model and ModelVersion are set for segmenter.
	Source       string `json:"source"`
	Model        string `json:"model,omitempty"`
	ModelVersion string `json:"modelVersion,omitempty"`
	// Dimension is the length of a vector.
	Dimension int `json:"dimension"`
}

func (v *dicomVectors) describeSpace() dicomVectorSpace {
	out := dicomVectorSpace{Source: v.space(), Dimension: novelty.Dims}
	if v.set.Space == nil {
		return out
	}
	model := v.mask.model() // only a mask of a model has such vectors
	out.Model, out.ModelVersion = model.ID, model.Version
	if out.Dimension = len(v.set.Space.Whole); len(v.set.Patches) > 0 {
		out.Dimension = len(v.set.Patches[0].Vector)
	}
	return out
}
