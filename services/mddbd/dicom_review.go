package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"

	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// Measuring the mask a review names (package review).

var (
	errDicomReviewTooLarge = dicomErrorf(http.StatusConflict, "the mask is too large to be reviewed")
	errDicomReviewTooLong  = dicomErrorf(http.StatusConflict, "the review took too long and was stopped")
)

// dicomReview reviews the mask of a validated request, within
// dicomSegmentDeadline.
func (s *Server) dicomReview(ctx context.Context, q *dicomReviewRequest) (*dicomReviewAnswer, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, dicomSegmentDeadline, errDicomReviewTooLong)
	defer cancel()
	answer, err := s.reviewDicomMask(ctx, q)
	if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(ctx), errDicomReviewTooLong) {
		return nil, errDicomReviewTooLong
	}
	return answer, err
}

func (s *Server) reviewDicomMask(ctx context.Context, q *dicomReviewRequest) (*dicomReviewAnswer, error) {
	mask, err := s.seriesMask(ctx, q.Collection, q.Key, q.Mask)
	if err != nil {
		return nil, err
	}
	if err := cmp.Or(s.checkStoneOptions(q.StoneFacts), s.checkReferences(&q.References)); err != nil {
		return nil, err
	}
	memory := &dicomMemory{}
	defer memory.release()
	own, err := s.reviewOneDate(ctx, q, mask, q.Reference, true, memory)
	if err != nil {
		return nil, err
	}
	dates, err := s.reviewDates(ctx, q, own, memory)
	if err != nil {
		return nil, err
	}
	histories, err := s.focusHistories(ctx, q, dates, memory)
	if err != nil {
		return nil, err
	}
	answer := q.answer(own, dates, histories)
	if isLiver(answer.Organ) {
		if answer.LiverDensity, err = s.liverReview(ctx, q, own.mask, dates, memory); err != nil {
			return nil, err
		}
		caveat := dicomCaveatLiverDensity
		if answer.LiverDensity == nil {
			caveat = dicomCaveatLiverSmall
		}
		answer.Caveats = append(answer.Caveats, caveat)
	}
	if err = s.reviewPancreas(q, own, answer); err == nil {
		err = s.reviewReferences(ctx, q, own, answer)
	}
	if err != nil {
		return nil, err
	}
	if q.Novelty != nil {
		if answer.Novelty, err = s.noveltyReview(ctx, q, own, dates, memory); err != nil {
			return nil, err
		}
		answer.Caveats = append(answer.Caveats, dicomCaveatNovelty)
	}
	return answer, cmp.Or(s.keepReview(ctx, q, own, answer.Organ, histories), s.nameStoredFoci(q.Collection, own.mask, answer.DenseFoci))
}

// dicomReviewed is what was measured in the mask of one date.
type dicomReviewed struct {
	mask  *dicomMaskInfo
	used  *dicomUsedMask
	align *dicomAlignment
	kind  review.Kind

	density    stats.Density
	filledMl   float64
	noise      *dicomNoise
	shape      dicomShape
	candidates []review.Candidate
	foci       review.Foci
	// stones are the foci of a kidney as possible stones, in the same order.
	stones []dicomStone
	// thickness is that of a pancreas, nil for other structures.
	thickness *review.HalfThickness
}

// nameStoredFoci says which of the foci of an organ are stored as masks.
func (s *Server) nameStoredFoci(collection string, organ *dicomMaskInfo, foci []dicomDenseFocus) error {
	if len(foci) == 0 {
		return nil
	}
	stored, err := s.fociOf(collection, organ)
	for i := range stored {
		for j := range foci {
			if stored[i].Focus.ParentMask == organ.Key && register.Distance(stored[i].Focus.CentreMm, foci[j].CentreMm) < 1 {
				foci[j].MaskKey = stored[i].Key
			}
		}
	}
	return err
}

// reviewOneDate measures a mask. Its places are also known in the frame of the
// reference.
func (s *Server) reviewOneDate(ctx context.Context, q *dicomReviewRequest, mask *dicomMask, reference string, candidates bool, memory *dicomMemory) (*dicomReviewed, error) {
	res := &dicomReviewed{mask: &mask.dicomMaskInfo, kind: dicomReviewKind(dicomOrganOf(q.Organ, &mask.dicomMaskInfo))}
	err := s.readDicomSeries(ctx, q.Collection, mask.SeriesKey, func(d *dicomSeries) (err error) {
		if res.align, err = s.alignDicomMask(ctx, d, mask, q.Collection, reference, memory); err != nil {
			return err
		}
		res.used = mask.used(d.manifest)
		structure, err := d.reviewStructure(ctx, res.kind, res.align, mask, memory)
		if err != nil {
			return err
		}
		res.density, res.filledMl = structure.Density, roundTo(structure.VolumeMl(), 1)
		if a := structure.Errors; a != nil {
			if res.mask.Errors.meanHu == nil { // of a mask stored without errors
				res.mask.Errors.fill(a, d)
			}
			half, blocks := a.NoiseError()
			res.density.SetMeanError(half, blocks)
			if a.NoiseBlocks > 0 {
				res.noise = &dicomNoise{a.NoiseHU, a.NoiseBlocks}
			}
		}
		if candidates {
			res.shape = newDicomShape(structure, mask, res.align.own)
			if res.kind == review.Pancreas {
				res.thickness = new(structure.ThicknessOfHalves(1))
			}
			if res.kind.HasCandidates() {
				res.candidates, err = structure.Candidates(ctx, *q.MinZ, *q.MinVolumeMl)
			}
			if err != nil {
				return err
			}
		}
		if res.kind.HasFoci() {
			if res.foci, err = structure.DenseFoci(ctx, *q.DenseMinHu, *q.DenseMinVoxels); err != nil {
				return err
			}
		}
		if res.kind == review.Kidney && !q.fociOnly {
			res.stones, err = s.measureStones(ctx, d, q, mask, structure, res.foci.List, candidates, memory)
		}
		return err
	})
	return res, err
}

// reviewStructure reads the surroundings of a mask, within the memory of the
// module.
func (d *dicomSeries) reviewStructure(ctx context.Context, kind review.Kind, align *dicomAlignment, mask *dicomMask, memory *dicomMemory) (*review.Structure, error) {
	if err := cmp.Or(mask.fits(d.manifest), d.checkHU()); err != nil {
		return nil, err
	}
	bounds, _ := mask.Mask.Bounds() // a stored mask has voxels
	box := align.own.Around(bounds, review.MarginMm)
	if err := memory.reserve(ctx, review.Bytes(box)+partBytes(d, box), errDicomReviewTooLarge); err != nil {
		return nil, err
	}
	part, err := loadDicomPart(ctx, d, box)
	if err != nil {
		return nil, err
	}
	structure, err := review.New(ctx, kind, align.own, mask.Mask, part)
	if err != nil {
		return nil, err
	}
	structure.Errors, err = d.assess(ctx, mask.Mask, mask.edge())
	return structure, err
}
