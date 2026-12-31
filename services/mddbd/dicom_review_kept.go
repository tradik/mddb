package main

import (
	"context"
	"strings"

	json "mddb/internal/jsonx"
	"mddb/internal/register"
)

// The followed foci of a review, kept like the results of the other analyses
// (dicom_analysis_cache.go): the comparison of explanations asks for the same
// ones each time an input is changed, and the history of a patient shows them
// without measuring anything. They are used only while every date has the same
// mask of the same pixels.

const dicomKeptReviewKind = "review"

// dicomKeptReview is what is kept of a review.
type dicomKeptReview struct {
	mask  dicomMaskInfo
	organ string
	// own is the frame of the reviewed series.
	own       *register.Frame
	histories []dicomFocusHistory
	// dates names the masks and pixels the foci were followed in.
	dates string
	// usual: the review ran with the usual rules for foci.
	usual bool
}

// dicomSharedPlace is where a focus was seen at a date, in the frame the dates of
// a review share.
type dicomSharedPlace struct {
	at register.Vec
	// halfVoxelMm is half the largest distance between voxels of the scan, and
	// residualMm what the registration left.
	halfVoxelMm, residualMm float64
}

func newDicomSharedPlace(d *dicomReviewDate, at register.Vec) *dicomSharedPlace {
	slice, row, column := d.seen.align.own.Spacing()
	return &dicomSharedPlace{at, max(slice, row, column) / 2, d.residual()}
}

// focusRules are the numbers of a review that decide about foci.
func (q *dicomReviewRequest) focusRules() string {
	rules, _ := json.Marshal([]any{q.Organ, q.DenseMinHu, q.DenseMinVoxels, q.RaisedMinZ, q.RaisedMinDifferenceHu}) // numbers and a name: always encodes
	return string(rules)
}

func usualReview(collection, seriesKey, mask string) *dicomReviewRequest {
	q := &dicomReviewRequest{Collection: collection, Key: seriesKey, Mask: mask}
	_ = q.validate() // fills in the usual rules; the keys are those of stored documents
	return q
}

func (m *dicomMaskInfo) keptName(collection string) dicomAnalysisName {
	return dicomAnalysisName{kind: dicomKeptReviewKind, stored: string(volumeRef{collection, genID(collection, m.SeriesKey, dicomDocumentLang)}.key("")), digest: m.digest}
}

// keepReview keeps the foci of a review.
func (s *Server) keepReview(ctx context.Context, q *dicomReviewRequest, own *dicomReviewed, organ string, histories []dicomFocusHistory) error {
	dates, err := s.reviewedDates(ctx, q.Collection, own.mask)
	if err != nil {
		return err
	}
	name := own.mask.keptName(q.Collection)
	name.options = own.mask.docID + own.mask.bits + q.focusRules()
	usual := q.focusRules() == usualReview(q.Collection, q.Key, q.Mask).focusRules()
	dicomAnalyses.keep(name, &dicomKeptReview{*own.mask, organ, own.align.own, histories, dates, usual})
	return nil
}

// reviewedDates names the masks a review of mask covers and the pixels they
// belong to.
func (s *Server) reviewedDates(ctx context.Context, collection string, mask *dicomMaskInfo) (string, error) {
	masks, err := s.masksOfDates(collection, mask)
	if err != nil {
		return "", err
	}
	var names []string
	for _, m := range masks {
		pixels := ""
		if d, err := s.openDicomSeries(ctx, collection, m.SeriesKey); err == nil {
			pixels = dicomSeriesDigest(d.manifest)
		}
		names = append(names, m.docID, m.bits, m.StudyDate, pixels)
	}
	return strings.Join(names, "\n"), nil
}

// current reports whether the masks and pixels are still those of the review.
func (k *dicomKeptReview) current(ctx context.Context, s *Server, collection string) bool {
	dates, err := s.reviewedDates(ctx, collection, &k.mask)
	return err == nil && dates == k.dates
}

// followedFoci returns the foci of the mask of a validated request over the
// dates: the kept ones, or those of a review made now.
func (s *Server) followedFoci(ctx context.Context, q *dicomReviewRequest) (*dicomKeptReview, error) {
	mask, err := s.seriesMask(ctx, q.Collection, q.Key, q.Mask)
	if err != nil {
		return nil, err
	}
	name := mask.keptName(q.Collection)
	name.options = mask.docID + mask.dicomMaskInfo.bits + q.focusRules()
	find := func() (*dicomKeptReview, error) {
		kept, ok := dicomAnalyses.find(name).(*dicomKeptReview)
		if ok && kept.current(ctx, s, q.Collection) {
			return kept, nil
		}
		return nil, errDicomMaskChanged
	}
	if kept, err := find(); err == nil {
		return kept, nil
	}
	release, err := takeDicomShare(ctx, dicomSegmentPlaces, 1)
	if err != nil {
		return nil, err
	}
	defer release()
	foci := *q
	foci.fociOnly = true
	if _, err := s.dicomReview(ctx, &foci); err != nil {
		return nil, err
	}
	return find() // none when a mask changed meanwhile
}
