package main

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"mddb/internal/storage"
)

// Outlining an organ by name: the server finds it (dicom_locate.go), or with
// prefer: segmenter takes the outline the model of the operator made of it. This
// never sends anything to the model.

// Why the server found the organ although the model was preferred.
const (
	dicomFallbackNotConfigured = "notConfigured"
	dicomFallbackNotRun        = "notRun"
	dicomFallbackNotInResult   = "notInResult"
	dicomFallbackUnusable      = "unusable"
)

// dicomFallback says so in an answer.
type dicomFallback struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func (q *dicomSegmentRequest) checkPrefer() error {
	switch q.Prefer {
	case "", dicomSourceBuiltin:
		return nil
	case dicomSourceSegmenter:
		if q.Organ != "" {
			return nil
		}
		return dicomInvalid("prefer goes with organ")
	}
	return dicomInvalid("prefer must be %s or %s", dicomSourceBuiltin, dicomSourceSegmenter)
}

// segmentOrgan outlines the organ of a validated request and returns the mask,
// which is stored. Everything that takes an organ by name calls it, so that the
// choice between the two sources is made here only. The caller holds a place, and
// releases memory.
func (s *Server) segmentOrgan(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) (*dicomMaskAnswer, error) {
	var fallback *dicomFallback
	if req.Prefer == dicomSourceSegmenter {
		answer, why, err := s.storedModelOrgan(ctx, req, memory)
		if err != nil || answer != nil {
			return answer, err
		}
		fallback = why
	}
	var found *dicomNewMask
	err := s.findSacrum(ctx, req)
	if err == nil {
		err = s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
			found, err = series.locate(ctx, req, memory)
			return err
		})
	}
	var answer *dicomMaskAnswer
	if err == nil {
		answer, err = s.storedDicomMask(ctx, req.Collection, req.Key, found)
	}
	if err != nil {
		return nil, fallback.explain(err)
	}
	answer.Fallback = fallback
	return answer, nil
}

// explain adds the fallback to a refusal of the server: neither source has the
// organ.
func (f *dicomFallback) explain(err error) error {
	refused, ok := errors.AsType[*dicomError](err)
	if f == nil || !ok {
		return err
	}
	both := *refused
	both.detail = map[string]any{"fallback": f}
	for key, value := range refused.detail {
		both.detail[key] = value
	}
	return &both
}

// storedModelOrgan returns the newest usable outline of the organ that a model
// made of the series, or why there is none.
func (s *Server) storedModelOrgan(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) (*dicomMaskAnswer, *dicomFallback, error) {
	masks, err := s.dicomMasksOf(req.Collection, req.Key)
	if err != nil {
		return nil, nil, err
	}
	masks = slices.DeleteFunc(masks, func(m dicomMaskInfo) bool { return m.Made == nil })
	if len(masks) == 0 {
		if _, err := s.segmenter(); err != nil {
			return nil, &dicomFallback{dicomFallbackNotConfigured, "no segmentation model can be used now, and none has worked on this series"}, nil
		}
		return nil, &dicomFallback{dicomFallbackNotRun, "the segmentation model has not worked on this series yet"}, nil
	}
	masks = slices.DeleteFunc(masks, func(m dicomMaskInfo) bool { return m.Organ != req.Organ })
	if len(masks) == 0 {
		return nil, &dicomFallback{dicomFallbackNotInResult, "the segmentation model gave no outline of this organ"}, nil
	}
	best := slices.MinFunc(masks, func(a, b dicomMaskInfo) int { return compareOutlines(&a, &b) })
	unusable := &dicomFallback{dicomFallbackUnusable, "the outline of the segmentation model was rejected"}
	if best.ReviewStatus == dicomReviewRejected {
		return nil, unusable, nil
	}
	answer, err := s.describeStoredMask(ctx, req.Collection, best.Key, memory)
	if refused, final := refusedForGood(err); final && refused.status == http.StatusConflict {
		unusable.Message = "the outline of the segmentation model cannot be used: " + refused.message
		return nil, unusable, nil
	}
	return answer, nil, err
}

// describeStoredMask answers about a mask of a model that is there already as if
// it had just been stored.
func (s *Server) describeStoredMask(ctx context.Context, collection, key string, memory *dicomMemory) (*dicomMaskAnswer, error) {
	mask, err := s.loadDicomMask(ctx, collection, key)
	if err != nil {
		return nil, err
	}
	n := &dicomNewMask{label: mask.Label, method: mask.Method, mask: mask.Mask, modelled: &dicomModelled{
		dicomMadeByModel: *mask.Made, organ: mask.Organ, confidence: mask.Confidence, incomplete: mask.Incomplete,
	}}
	err = s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) error {
		err := mask.checkSeries(d.manifest)
		if err == nil {
			err = memory.reserve(ctx, d.splitBytes(1), errDicomMasksTooLarge)
		}
		if err == nil {
			err = d.measureMask(ctx, n)
		}
		return err
	})
	var series *storage.Doc
	if err == nil {
		series, err = s.loadDicomSeriesDoc(ctx, collection, mask.SeriesKey)
	}
	if err != nil {
		return nil, err
	}
	answer := n.describe(collection, key, series)
	answer.ReviewStatus = mask.ReviewStatus
	return answer, nil
}
