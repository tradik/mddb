package main

import (
	"context"
	"maps"
	"net/http"
	"time"

	"mddb/internal/storage"
)

// Choosing which outline of an organ counts.

var (
	errDicomMaskNoOrgan = dicomReasonError(http.StatusConflict, "noOrgan",
		"this mask shows no organ the server knows, so there is nothing to choose between")
	errDicomMaskRejected = dicomReasonError(http.StatusConflict, "rejected", "this mask was rejected: change its reviewStatus first")
	errDicomMaskDecided  = dicomReasonError(http.StatusConflict, "decided",
		"a person decided about the stored mask of this model, so it was not replaced")
)

// dicomMaskCurrentRequest chooses the outline of an organ that counts.
type dicomMaskCurrentRequest struct {
	Collection string `json:"collection"`
	Mask       string `json:"mask"`
}

func (q *dicomMaskCurrentRequest) collectionName() string { return q.Collection }

func (*dicomMaskCurrentRequest) action() string { return "mask.current" }

func (q *dicomMaskCurrentRequest) validate() error {
	if q.Collection == "" {
		return dicomInvalid("missing collection")
	}
	return checkDicomText("mask", q.Mask, dicomMaxMaskKeyLength, true)
}

// dicomMaskCurrentAnswer lists the outlines of the organ after the choice.
type dicomMaskCurrentAnswer struct {
	Collection string         `json:"collection"`
	SeriesKey  string         `json:"seriesKey"`
	Organ      string         `json:"organ"`
	Outlines   []dicomOutline `json:"outlines"`
}

// handleDicomMaskCurrent serves POST /v1/dicom/mask/current. There is no tool
// for it: which outline counts is for a clinician to say.
func (s *Server) handleDicomMaskCurrent(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomMaskCurrentRequest, *dicomMaskCurrentAnswer]{
		method: http.MethodPost, run: s.chooseDicomMask, write: writeDicomJSON[*dicomMaskCurrentAnswer], writes: true,
		decode: func(r *http.Request) (*dicomMaskCurrentRequest, error) {
			req := &dicomMaskCurrentRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

func (s *Server) chooseDicomMask(ctx context.Context, req *dicomMaskCurrentRequest) (*dicomMaskCurrentAnswer, error) {
	doc, err := s.loadDicomKindDoc(ctx, req.Collection, req.Mask, dicomKindMask, errDicomNoMask)
	if err != nil {
		return nil, err
	}
	mask := newDicomMaskInfo(doc)
	organ := dicomOrganOf("", &mask)
	switch {
	case !dicomMeta(doc.Meta).imported():
		return nil, errDicomMaskUnfinished
	case organ == "" || mask.Focus != nil:
		return nil, errDicomMaskNoOrgan
	case mask.ReviewStatus == dicomReviewRejected:
		return nil, errDicomMaskRejected
	}
	series, err := s.openDicomSeries(ctx, req.Collection, mask.SeriesKey)
	if err == nil {
		err = mask.checkSeries(series.manifest) // one that is out of date never counts
	}
	if err != nil {
		return nil, err
	}
	var masks []dicomMaskInfo
	if err = s.markCurrent(ctx, req.Collection, &mask, doc); err == nil {
		masks, err = s.dicomMasksOf(req.Collection, mask.SeriesKey)
	}
	if err != nil {
		return nil, err
	}
	return &dicomMaskCurrentAnswer{req.Collection, mask.SeriesKey, organ, outlinesLike(&mask, masks)}, nil
}

// markCurrent stores that a mask was chosen now. The earlier choice stays in its
// document: the latest one counts.
func (s *Server) markCurrent(ctx context.Context, collection string, mask *dicomMaskInfo, doc *storage.Doc) error {
	series, err := s.loadDicomSeriesDoc(ctx, collection, mask.SeriesKey)
	if err != nil {
		return err
	}
	meta := dicomMeta(maps.Clone(doc.Meta))
	meta.set(dicomMetaCurrentSince, time.Now().UTC().Format(dicomSortableTime))
	dicomMaskMu.Lock()
	defer dicomMaskMu.Unlock()
	_, _, err = s.dicomChildWriter(collection, series).putDocument(mask.Key, meta, doc.ContentMD, true, writeCondition{ExpectedRevision: docRevision(doc)})
	if err != nil {
		return dicomMaskStoreError(err)
	}
	return nil
}
