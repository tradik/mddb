package main

import (
	"context"
	"slices"

	"mddb/internal/register"
)

// Finding the followed focus a request means.

// askedFocus reviews the mask a request names and picks the focus.
func (s *Server) askedFocus(ctx context.Context, q *dicomHypothesesRequest) (*dicomKeptReview, *dicomFocusHistory, error) {
	mask, err := s.subjectMask(ctx, q.Collection, q.SubjectID, q.Focus.Mask)
	if err != nil {
		return nil, nil, err
	}
	focus := mask.Focus
	if focus == nil && q.Focus.Centre == nil {
		return nil, nil, dicomInvalid("missing focus.centre: only the mask of a focus can do without")
	}
	if focus != nil {
		if mask, err = s.subjectMask(ctx, q.Collection, q.SubjectID, focus.ParentMask); err != nil {
			return nil, nil, err
		}
	}
	ask := usualReview(q.Collection, mask.SeriesKey, mask.Key)
	ask.Organ, ask.DenseMinHu, ask.DenseMinVoxels = q.Focus.Organ, q.Focus.DenseMinHu, q.Focus.DenseMinVoxels
	review, err := s.followedFoci(ctx, ask)
	if err != nil {
		return nil, nil, err
	}
	var place register.Vec
	if focus != nil {
		place = focus.CentreMm
	} else {
		at := q.Focus.Centre
		place = review.own.Place(float64(at.Slice), float64(at.Row), float64(at.Column))
	}
	history := review.nearest(place)
	if history == nil {
		return nil, nil, errDicomNoFocusHere
	}
	return review, history, nil
}

func (s *Server) subjectMask(ctx context.Context, collection, subjectID, key string) (*dicomMaskInfo, error) {
	doc, err := s.loadDicomKindDoc(ctx, collection, key, dicomKindMask, errDicomNoMask)
	if err != nil {
		return nil, err
	}
	if dicomMeta(doc.Meta).text(dicomMetaSubjectID) != subjectID {
		return nil, errDicomOtherPerson
	}
	return new(newDicomMaskInfo(doc)), nil
}

// here is the entry of a history at the reviewed date.
func (k *dicomKeptReview) here(h *dicomFocusHistory) *dicomFocusAtDate {
	at := slices.IndexFunc(h.Dates, func(d dicomFocusAtDate) bool { return d.MaskKey == k.mask.Key })
	return &h.Dates[at] // the reviewed mask is one of the dates
}

// nearest picks the focus at a place of the reviewed series, nil without one.
func (k *dicomKeptReview) nearest(place register.Vec) *dicomFocusHistory {
	var best *dicomFocusHistory
	nearest := 0.0
	for i := range k.histories {
		_, at, size, known := k.here(&k.histories[i]).place()
		if !known {
			continue
		}
		if mm := register.Distance(at, place); mm <= max(dicomFocusPickMm, size/2) && (best == nil || mm < nearest) {
			best, nearest = &k.histories[i], mm
		}
	}
	return best
}

// place is where the focus lies in the scan of a date, or would lie.
func (d *dicomFocusAtDate) place() (voxel dicomSeed, at register.Vec, sizeMm float64, known bool) {
	switch {
	case d.Focus != nil:
		return d.Focus.Centre, d.Focus.CentreMm, d.Focus.MaxDiameterMm, true
	case d.Place != nil:
		return d.Place.Centre, d.Place.CentreMm, 0, true
	}
	return voxel, at, 0, false
}

func (k *dicomKeptReview) followed(h *dicomFocusHistory, q *dicomFocusRequest) dicomFollowedFocus {
	voxel, at, _, _ := k.here(h).place()
	return dicomFollowedFocus{k.organ, k.mask.SeriesKey, k.mask.Key, voxel, at, *q.DenseMinHu, *q.DenseMinVoxels}
}
