package main

import (
	"context"
	"errors"
	"net/http"

	"mddb/internal/segment"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// Masks: a part of a series, such as a kidney, as a set of its voxels. A mask
// is a document under the series ({seriesKey}/masks/{slug}, dicom_mask_docs.go)
// and its bits (dicom_mask_store.go). It comes from region growing
// (dicom_segment.go) or from a label volume (dicom_mask_import.go).
//
// The other functions of the module read one like this:
//
//	mask, err := s.loadDicomMask(ctx, collection, maskKey)
//	err = s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) error {
//		if err := mask.checkSeries(d.manifest); err != nil { // an import came between
//			return err
//		}
//		// mask.Mask has the slices, rows and columns of d.manifest
//	})

var (
	errDicomNoMask         = dicomErrorf(http.StatusNotFound, "no such mask")
	errDicomMaskUnfinished = dicomErrorf(http.StatusConflict, "this mask is not stored completely: make it again")
	errDicomMaskStale      = dicomErrorf(http.StatusConflict, "the series changed after this mask was made")
	errDicomMaskChanged    = dicomErrorf(http.StatusConflict, "this mask was changed while it was being stored: try again")
	errDicomMaskDamaged    = dicomErrorf(http.StatusInternalServerError, "the stored mask is damaged: make it again")
)

// dicomMask is a stored mask with its bits.
type dicomMask struct {
	dicomMaskInfo

	Mask *segment.Mask
}

// checkSeries refuses a mask that was made from other slices than those of m.
func (i *dicomMaskInfo) checkSeries(m *volume.Manifest) error {
	if dicomSeriesDigest(m) != i.digest {
		return errDicomMaskStale
	}
	return nil
}

func dicomDims(m *volume.Manifest) segment.Dims {
	return segment.Dims{Slices: len(m.Slices), Rows: m.Rows, Columns: m.Cols}
}

// loadDicomMask reads a mask by the key of its document. It refuses an unknown
// mask or series with 404 and one that is unfinished, or whose series is
// unfinished or has changed since, with 409.
func (s *Server) loadDicomMask(ctx context.Context, collection, key string) (*dicomMask, error) {
	mask, err := s.loadDicomMaskOnce(ctx, collection, key)
	if errors.Is(err, errDicomMaskDamaged) {
		// Replacing a mask removes the bits an answer may be about to read:
		// the document names the new ones.
		mask, err = s.loadDicomMaskOnce(ctx, collection, key)
	}
	return mask, err
}

func (s *Server) loadDicomMaskOnce(ctx context.Context, collection, key string) (*dicomMask, error) {
	doc, err := s.loadDocByRef(collection, key, dicomDocumentLang)
	if errors.Is(err, errDocNotFound) || err == nil && first(doc.Meta[metaKind]) != dicomKindMask {
		return nil, errDicomNoMask
	}
	if err != nil {
		return nil, errDicomDocumentRead
	}
	noteDicomSubject(ctx, doc)
	if !dicomMeta(doc.Meta).imported() {
		return nil, errDicomMaskUnfinished
	}
	info := newDicomMaskInfo(doc)
	series, err := s.openDicomSeries(ctx, collection, info.SeriesKey)
	if err != nil {
		return nil, err
	}
	if err := info.checkSeries(series.manifest); err != nil {
		return nil, err
	}
	bits, err := s.readMask(maskRef{collection, doc.ID, info.bits}, dicomDims(series.manifest), info.VoxelCount)
	if errors.Is(err, errMaskCorrupt) {
		return nil, errDicomMaskDamaged
	}
	if err != nil {
		return nil, err
	}
	return &dicomMask{dicomMaskInfo: info, Mask: bits}, nil
}

// dicomMasksOf lists the masks of a series in order of key, stale ones
// included, unfinished ones not.
func (s *Server) dicomMasksOf(collection, seriesKey string) ([]dicomMaskInfo, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindMask, map[string][]string{metaParent: {seriesKey}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	return s.finishedMasks(collection, docs), nil
}

func finishedDicomMasks(docs []storage.Doc) []dicomMaskInfo {
	masks := make([]dicomMaskInfo, 0, len(docs))
	for i := range docs {
		if dicomMeta(docs[i].Meta).imported() {
			masks = append(masks, newDicomMaskInfo(&docs[i]))
		}
	}
	return masks
}

// dicomMaskStoreError turns the error of a write into the refusal a client
// gets. Any other error loses its text, which may name a document.
func dicomMaskStoreError(err error) error {
	var conflict *RevisionConflictError
	if errors.As(err, &conflict) {
		return errDicomMaskChanged
	}
	if e := asQuotaError(err); e != nil {
		return &dicomError{status: e.Status(), message: e.Error(), detail: e.detail()}
	}
	if e := asReadOnlyError(err); e != nil {
		return &dicomError{status: http.StatusForbidden, message: e.Error(), detail: e.detail()}
	}
	return dicomStoreFailure(err)
}
