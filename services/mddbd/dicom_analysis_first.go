package main

import (
	"context"
	"errors"
	"net/http"

	"mddb/internal/spine"
	"mddb/internal/wall"
)

// What the analyses of the wall and of the bowel need of others. The server makes
// those first, each as an analysis of its own with its own time, place and
// memory. One that the series does not allow is left out: the later analysis then
// says what it could not judge.

const (
	dicomAnalysisWall  = "wall"
	dicomAnalysisBowel = "bowel"

	// dicomAnalysisRefused ends the kind under which the memory of the server
	// notes a refusal, so that it is not worked out again for every request.
	dicomAnalysisRefused = " refused"
)

// makeFirst makes an analysis with its default options unless it was made or
// refused before. The error is one that ends the request too: it was cancelled,
// or the server has no place now.
func makeFirst[R any](ctx context.Context, s *Server, collection, key string, a dicomAnalyser[R]) error {
	d, err := s.openDicomSeries(ctx, collection, key)
	if err != nil {
		return ofRequest(ctx, err)
	}
	refused := d.analysisName(a.kind + dicomAnalysisRefused)
	if dicomAnalyses.find(refused) != nil {
		return nil
	}
	_, err = analyseDicom(ctx, s, collection, key, a, false)
	var no *dicomError
	if errors.As(err, &no) && (no.status == http.StatusUnprocessableEntity || no.status == http.StatusRequestEntityTooLarge) {
		dicomAnalyses.keep(refused, no.message)
	}
	return ofRequest(ctx, err)
}

// ofRequest passes over a refusal of the series. If it holds for the later
// analysis too, that gives it.
func ofRequest(ctx context.Context, err error) error {
	if _, final := refusedForGood(err); final {
		return ctx.Err()
	}
	return err
}

func (s *Server) spineFirst(ctx context.Context, collection, key string) error {
	return makeFirst(ctx, s, collection, key, dicomSpineAnalyser(spine.Options{}))
}

func (s *Server) wallFirst(ctx context.Context, collection, key string) error {
	return makeFirst(ctx, s, collection, key, dicomWallAnalyser(wall.Options{}))
}

// mayStoreParts refuses a request to store masks before anything is measured.
func (s *Server) mayStoreParts(ctx context.Context, collection string, store bool) error {
	if !store {
		return nil
	}
	return s.mayStoreDicom(ctx, collection)
}

// dropOldParts removes the masks an analysis stored before and did not store
// now: the number of places differs from one set of options to another. A mask a
// clinician decided about stays.
func (s *Server) dropOldParts(collection, seriesKey, method string, stored []dicomStoredPart) error {
	kept := map[string]bool{}
	for _, part := range stored {
		kept[part.key] = true
	}
	masks, err := s.dicomMasksOf(collection, seriesKey)
	for i := range masks {
		if m := &masks[i]; m.Method != method || kept[m.Key] || m.ReviewStatus != dicomReviewCandidate {
			continue
		}
		if gone := s.deleteDocumentInternal(collection, masks[i].Key, dicomDocumentLang); gone != nil && !errors.Is(gone, errDocNotFound) {
			err = errors.Join(err, dicomMaskStoreError(gone))
		}
	}
	return err
}
