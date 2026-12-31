package main

import (
	"context"
	"errors"
	"fmt"

	"mddb/internal/register"
	"mddb/internal/review"
)

// The label of a focus that the caller gives none: the same for the same focus
// at every date, so that a comparison by label finds it.

// dicomMaxKnownFoci bounds the stored foci a new one is compared with.
const dicomMaxKnownFoci = 64

// focusLabel is the label of a stored focus that lies at the same place of the
// organ, in this study or another one. A new focus gets the label of its organ
// and the first free number.
func (s *Server) focusLabel(ctx context.Context, collection string, organ *dicomMaskInfo, at register.Vec) (string, error) {
	known, err := s.fociOf(collection, organ)
	if err != nil {
		return "", err
	}
	used, label, nearest := map[string]bool{}, "", float64(review.MatchMm)
	for i := range known {
		used[known[i].Label] = true
		place, ok, err := s.focusPlace(ctx, collection, known[i].Focus, organ)
		if err != nil {
			return "", err
		}
		if mm := register.Distance(place, at); ok && mm <= nearest {
			nearest, label = mm, known[i].Label
		}
	}
	for number := 1; label == ""; number++ {
		if next := fmt.Sprintf("%s focus %d", clipDicomText(organ.Label, dicomMaxLabel-12), number); !used[next] {
			label = next
		}
	}
	return label, nil
}

// focusPlace is where a stored focus lies in the frame of an organ mask. ok is
// false for one of another organ and where the two scans cannot be laid on each
// other.
func (s *Server) focusPlace(ctx context.Context, collection string, focus *dicomMaskFocus, organ *dicomMaskInfo) (place register.Vec, ok bool, err error) {
	if focus.ParentMask == organ.Key {
		return focus.CentreMm, true, nil
	}
	doc, err := s.loadDocByRef(collection, focus.ParentMask, dicomDocumentLang)
	if errors.Is(err, errDocNotFound) || err == nil && newDicomMaskInfo(doc).Label != organ.Label {
		return place, false, nil
	}
	if err != nil {
		return place, false, errDicomDocumentRead
	}
	align, err := s.alignStoredMask(ctx, collection, focus.ParentMask, organ.Key)
	if _, refused := refusedForGood(err); refused {
		return place, false, nil
	}
	if err != nil {
		return place, false, err
	}
	return align.toReference.Apply(focus.CentreMm), align.report.Status != register.StatusUnreliable, nil
}

// fociOf are the stored foci of the subject of an organ mask, or of its series
// when the subject is not known.
func (s *Server) fociOf(collection string, organ *dicomMaskInfo) ([]dicomMaskInfo, error) {
	of := map[string][]string{dicomMetaMethod: {dicomMaskOfFocus}, dicomMetaSubjectID: {organ.subject}}
	if organ.subject == "" {
		of = map[string][]string{dicomMetaMethod: {dicomMaskOfFocus}, metaParent: {organ.SeriesKey}}
	}
	docs, err := s.dicomDocsByMeta(collection, dicomKindMask, of)
	if err != nil {
		return nil, errDicomDocumentRead
	}
	foci := finishedDicomMasks(docs)
	return foci[:min(len(foci), dicomMaxKnownFoci)], nil
}
