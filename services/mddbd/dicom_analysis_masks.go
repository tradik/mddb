package main

import (
	"context"
	"errors"
	"net/http"

	"mddb/internal/segment"
)

// Masks an analysis stores on request. They are masks like the others: they can
// be outlined, measured and shown in 3D, and go with the series.

// The methods of these masks.
const (
	dicomMaskOfSpine = "spineAnalysis"
	dicomMaskOfAorta = "aortaAnalysis"
	dicomMaskOfBody  = "bodyAnalysis"
)

// dicomAnalysisSlug starts the last part of their keys, so that they replace
// each other and no mask a person named.
const dicomAnalysisSlug = "analysis "

// dicomAnalysedPart says what a mask of an analysis shows.
type dicomAnalysedPart struct {
	// Part is vertebra, vessel, calcium, or a class of tissue.
	Part string
	// Level is the name of a vertebra, and for tissue the one it was measured at.
	Level string
}

func (p *dicomAnalysedPart) meta(m dicomMeta) {
	m.set(dicomMetaAnalysisPart, p.Part)
	m.set(dicomMetaAnalysisLevel, p.Level)
}

// dicomStoredPart is a stored mask of an analysis.
type dicomStoredPart struct {
	dicomAnalysedPart

	key string
}

// newDicomPart is a mask of an analysis that is not measured yet.
func newDicomPart(method, label, name string, mask *segment.Mask, part dicomAnalysedPart) *dicomNewMask {
	return &dicomNewMask{label: label, slug: dicomMaskSlug(dicomAnalysisSlug + name), method: method, mask: mask, analysed: &part}
}

// measureParts measures the masks and leaves out empty ones.
func (d *dicomSeries) measureParts(ctx context.Context, parts []*dicomNewMask) ([]*dicomNewMask, error) {
	var out []*dicomNewMask
	for _, n := range parts {
		if n.mask == nil || n.mask.Count() == 0 {
			continue
		}
		if err := d.measureMask(ctx, n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func (s *Server) storeDicomParts(ctx context.Context, collection, seriesKey string, parts []*dicomNewMask) ([]dicomStoredPart, error) {
	var out []dicomStoredPart
	for _, n := range parts {
		key, _, err := s.storeDicomMask(ctx, collection, seriesKey, n)
		if err != nil {
			return nil, err
		}
		out = append(out, dicomStoredPart{*n.analysed, key})
	}
	return out, nil
}

var (
	errDicomForbidden = dicomErrorf(http.StatusForbidden, "forbidden")
	errDicomReadMode  = dicomErrorf(http.StatusForbidden, "read-only mode")
)

// mayStoreDicom is what the gate of a writing route checks, for a request that
// stores something only when it says so.
func (s *Server) mayStoreDicom(ctx context.Context, collection string) error {
	if effectiveMode(s.Mode, s.Config.HTTP.Mode) == ModeRead {
		return errDicomReadMode
	}
	if !s.mayDicom(ctx, ruleWrite, collection) {
		return errDicomForbidden
	}
	return dicomStorageBlocked(s.writeBlocked())
}

// dicomStorageBlocked is the refusal of a server that cannot write now.
func dicomStorageBlocked(err error) error {
	if err == nil {
		return nil
	}
	if _, follower := errors.AsType[*notLeaderError](err); follower {
		return dicomErrorf(http.StatusServiceUnavailable, "this server is not the leader and stores nothing: send the request to the leader")
	}
	return &dicomError{status: http.StatusServiceUnavailable, message: err.Error(), retryAfter: dicomSegmentRetrySeconds}
}
