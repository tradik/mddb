package main

import (
	"context"
	"math"
	"slices"
	"strings"

	"mddb/internal/imgcompare"
)

// The same structure at other dates: masks of the same subject with the same
// label, one per date.

// dicomReviewMaxDates is how many dates a review covers, its own included.
const dicomReviewMaxDates = 9

const dicomLimitCutOff = "A scan ends inside the organ, so the two volumes are not those of the same part."

// dicomReviewDate is the structure at one date.
type dicomReviewDate struct {
	mask   *dicomMaskInfo
	series imgcompare.Series
	// seen is what was found of dense foci; nil where none were looked for.
	seen *dicomReviewed
	// limit says why the date cannot be laid on the others.
	limit   string
	current bool
}

// reviewDates returns the dates with a usable mask, the oldest first, the
// reviewed one among them. For kidneys and the gallbladder the dense foci of
// each are looked for.
func (s *Server) reviewDates(ctx context.Context, q *dicomReviewRequest, own *dicomReviewed, memory *dicomMemory) ([]*dicomReviewDate, error) {
	masks, err := s.masksOfDates(q.Collection, own.mask)
	if err != nil {
		return nil, err
	}
	dates := make([]*dicomReviewDate, 0, len(masks))
	for _, info := range masks {
		date := &dicomReviewDate{mask: info, current: info == own.mask}
		doc, err := s.loadDicomSeriesDoc(ctx, q.Collection, info.SeriesKey)
		if err != nil {
			return nil, err
		}
		date.series = newDicomCompared(*doc, "").point
		date.series.MaskMethod = info.howMade()
		if date.current {
			date.seen = own
		} else if own.kind.HasFoci() {
			if err := s.reviewOtherDate(ctx, q, own, date, memory); err != nil {
				return nil, err
			}
		}
		dates = append(dates, date)
	}
	return dates, nil
}

// reviewOtherDate looks for the dense foci of another date, in the frame of
// the reviewed mask. A date that cannot be read this way is kept with the
// reason.
func (s *Server) reviewOtherDate(ctx context.Context, q *dicomReviewRequest, own *dicomReviewed, date *dicomReviewDate, memory *dicomMemory) error {
	mask, err := s.loadDicomMask(ctx, q.Collection, date.mask.Key)
	if err == nil {
		date.seen, err = s.reviewOneDate(ctx, q, mask, own.mask.Key, false, memory)
	}
	if refused, ok := refusedForGood(err); ok {
		date.seen, date.limit = nil, refused.message
		return nil
	}
	if err == nil {
		date.mask.Errors = date.seen.mask.Errors
	}
	return err
}

// masksOfDates picks one mask per study date: of several the one made like the
// given mask, then the last in order of key. The dates around it are kept when
// there are too many.
func (s *Server) masksOfDates(collection string, own *dicomMaskInfo) ([]*dicomMaskInfo, error) {
	if own.subject == "" {
		return []*dicomMaskInfo{own}, nil
	}
	docs, err := s.dicomDocsByMeta(collection, dicomKindMask, map[string][]string{dicomMetaSubjectID: {own.subject}, dicomMetaLabel: {own.Label}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	byDate := map[string]*dicomMaskInfo{own.StudyDate: own}
	for _, info := range currentLast(s.finishedMasks(collection, docs)) {
		best := byDate[info.StudyDate]
		if best == nil || best != own && (best.howMade() != own.howMade() || info.howMade() == own.howMade()) {
			byDate[info.StudyDate] = &info
		}
	}
	masks := make([]*dicomMaskInfo, 0, len(byDate))
	for _, info := range byDate {
		masks = append(masks, info)
	}
	slices.SortFunc(masks, func(a, b *dicomMaskInfo) int { return strings.Compare(a.StudyDate, b.StudyDate) })
	start := max(0, min(slices.Index(masks, own)-dicomReviewMaxDates/2, len(masks)-dicomReviewMaxDates))
	return masks[start:min(len(masks), start+dicomReviewMaxDates)], nil
}

// scanLimits says why the scans of two dates compare badly.
func scanLimits(before, after *dicomReviewDate) []string {
	out := []string{}
	bothFound := before.mask.Organ != "" && after.mask.Organ != ""
	for _, check := range imgcompare.Comparable(before.series, after.series) {
		// An organ the server found is the same one whatever else was scanned.
		if bothFound && (check.Code == imgcompare.CheckCoverage || check.Code == imgcompare.CheckBodyPart) {
			continue
		}
		if check.Outcome == imgcompare.OutcomeSuppresses || check.Outcome == imgcompare.OutcomeBlocks {
			out = append(out, check.Statement)
		}
	}
	return out
}

// change compares a date with the one before it.
func (q *dicomReviewRequest) change(before, after *dicomReviewDate) dicomReviewChange {
	c := dicomReviewChange{
		FromDate: before.mask.StudyDate, ToDate: after.mask.StudyDate, FromMaskKey: before.mask.Key, ToMaskKey: after.mask.Key,
		MeanDifferenceHu: roundTo(after.mask.MeanHu-before.mask.MeanHu, 1), Within: []string{}, Flagged: []string{}, Limits: scanLimits(before, after),
	}
	alike := len(c.Limits) == 0
	if a, b := before.mask.VolumeMm3, after.mask.VolumeMm3; a != nil && b != nil && *a > 0 {
		c.VolumeDifferenceMl, c.VolumePercent = new(roundTo((*b-*a)/1000, 2)), new(roundTo(100*(*b / *a - 1), 1))
	}
	c.setErrors(before.mask, after.mask)
	if c.VolumePercent != nil {
		if before.mask.Incomplete || after.mask.Incomplete {
			c.Limits = append(c.Limits, dicomLimitCutOff)
		} else if alike && math.Abs(*c.VolumePercent) >= *q.MinVolumeChangePercent && c.Beyond["volumePercent"] {
			c.Flagged = append(c.Flagged, "volume")
		}
	}
	if alike && math.Abs(c.MeanDifferenceHu) >= *q.MinMeanChangeHu && c.Beyond["meanDifferenceHu"] {
		c.Flagged = append(c.Flagged, "meanHu")
	}
	return c
}
