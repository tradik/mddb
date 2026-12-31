package main

import (
	"cmp"
	"context"

	"mddb/internal/locate"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// The density of the liver in a review: its tissue without vessels and foci,
// next to that of the spleen, by parts and over the dates. Fat makes a liver
// less dense, but so do other things, and contrast agent changes all of it.

const (
	// dicomEnhancedKidneyHu and dicomEnhancedSpleenHu are means that these
	// organs do not reach without contrast agent.
	dicomEnhancedKidneyHu = 60
	dicomEnhancedSpleenHu = 75

	dicomContrastYes, dicomContrastNo = "yes", "no"

	dicomLiverContrastFact    = "the series was taken with contrast agent"
	dicomLiverContrastKidney  = "a kidney is as dense as after contrast agent"
	dicomLiverContrastSpleen  = "the spleen is as dense as after contrast agent"
	dicomLiverContrastUnknown = "the study does not say whether contrast agent was used, and no kidney mask of the series tells"

	dicomLimitKvp           = "The tube voltage differs or is not known, and it changes the density."
	dicomLimitContrast      = "Contrast agent was used at one of the dates, or it is not known, and it changes the density."
	dicomCaveatLiverDensity = "The density of the liver is measured more than 5 mm below its surface, without vessels and foci. Fat lowers it, " +
		"and so do other conditions; iron, some medicines and contrast agent raise it."
	dicomCaveatLiverSmall = "The liver in this scan is too small to measure its density."
)

// dicomLiverSeen is the liver of one date.
type dicomLiverSeen struct {
	dicomLiverValues

	parts []review.TissuePart
	// tissue and spleen are what the rules are applied to.
	tissue review.Tissue
	spleen *review.Tissue
}

func isLiver(organ string) bool { return locate.Organ(organ) == locate.Liver }

// tissueOf measures the tissue of a mask.
func (s *Server) tissueOf(ctx context.Context, collection string, mask *dicomMask, memory *dicomMemory) (tissue review.Tissue, parts []review.TissuePart, err error) {
	err = s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) error {
		own, err := d.dicomFrame()
		if err != nil {
			return err
		}
		structure, err := d.reviewStructure(ctx, review.Other, &dicomAlignment{own: own}, mask, memory)
		if err != nil {
			return err
		}
		tissue, parts, err = structure.Tissue(ctx)
		return err
	})
	memory.release()
	return tissue, parts, err
}

// liverAt measures the liver of a date; nil when it is too small.
func (s *Server) liverAt(ctx context.Context, collection string, info *dicomMaskInfo, memory *dicomMemory) (*dicomLiverSeen, error) {
	doc, errDoc := s.loadDicomSeriesDoc(ctx, collection, info.SeriesKey)
	masks, errMasks := s.currentMasksOf(collection, info.SeriesKey)
	mask, errMask := s.loadDicomMask(ctx, collection, info.Key)
	if err := cmp.Or(errDoc, errMasks, errMask); err != nil {
		return nil, err
	}
	var err error
	seen := &dicomLiverSeen{}
	if seen.tissue, seen.parts, err = s.tissueOf(ctx, collection, mask, memory); err != nil || len(seen.parts) == 0 {
		return nil, err
	}
	seen.MeanHu, seen.MedianHu, seen.VolumeMl = seen.tissue.MeanHU, seen.tissue.MedianHU, seen.tissue.VolumeMl
	seen.Uncertainty = dicomErrors{"meanHu": seen.tissue.Error}.known()
	series := dicomMeta(doc.Meta)
	seen.Kvp, seen.Contrast = series.number(dicomMetaKvp), series.yesNo(dicomMetaContrast)
	kidneys, enhanced := 0, false
	for i := range masks {
		switch locate.Organ(dicomOrganOf("", &masks[i])) {
		case locate.LeftKidney, locate.RightKidney:
			kidneys, enhanced = kidneys+1, enhanced || masks[i].MeanHu >= dicomEnhancedKidneyHu
		case locate.Spleen:
			if err := s.addSpleen(ctx, collection, &masks[i], seen, memory); err != nil {
				return nil, err
			}
		}
	}
	seen.judgeContrast(kidneys, enhanced)
	return seen, nil
}

// addSpleen measures the first usable spleen of the series.
func (s *Server) addSpleen(ctx context.Context, collection string, info *dicomMaskInfo, seen *dicomLiverSeen, memory *dicomMemory) error {
	if seen.spleen != nil {
		return nil
	}
	mask, err := s.loadDicomMask(ctx, collection, info.Key)
	var tissue review.Tissue
	if err == nil {
		tissue, _, err = s.tissueOf(ctx, collection, mask, memory)
	}
	if _, refused := refusedForGood(err); refused || err == nil && tissue.VolumeMl == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	seen.spleen = &tissue
	seen.Spleen = &dicomSpleenValues{info.Key, tissue.MeanHU, tissue.MedianHU, tissue.VolumeMl, dicomErrors{"meanHu": tissue.Error}.known()}
	seen.LiverMinusSpleenHu = new(roundTo(seen.MeanHu-tissue.MeanHU, 1))
	if tissue.MeanHU > 0 {
		seen.LiverToSpleenRatio = new(roundTo(seen.MeanHu/tissue.MeanHU, 2))
		seen.Uncertainty["liverToSpleenRatio"] = stats.Ratio(2, seen.MeanHu, tissue.MeanHU, seen.tissue.Error, tissue.Error)
	}
	seen.Uncertainty["liverMinusSpleenHu"] = stats.Difference(1, tissue.Error, seen.tissue.Error)
	seen.Uncertainty.known()
	return nil
}

// judgeContrast decides whether contrast agent changes the values. What the
// organs show wins over what the study says.
func (seen *dicomLiverSeen) judgeContrast(kidneys int, enhancedKidney bool) {
	switch {
	case enhancedKidney:
		seen.Contrast, seen.ContrastReason = dicomContrastYes, dicomLiverContrastKidney
	case seen.spleen != nil && seen.spleen.MeanHU >= dicomEnhancedSpleenHu:
		seen.Contrast, seen.ContrastReason = dicomContrastYes, dicomLiverContrastSpleen
	case seen.Contrast == dicomContrastYes:
		seen.ContrastReason = dicomLiverContrastFact
	case seen.Contrast == dicomContrastNo:
	case kidneys > 0:
		seen.Contrast = dicomContrastNo
	default:
		seen.ContrastReason = dicomLiverContrastUnknown
	}
	seen.ContrastLimitsDensity = seen.ContrastReason != ""
}

// liverReview measures the liver at all dates; nil when it is too small at the
// reviewed one. An earlier or later date that cannot be measured is left out.
func (s *Server) liverReview(ctx context.Context, q *dicomReviewRequest, own *dicomMaskInfo, dates []*dicomReviewDate, memory *dicomMemory) (*dicomLiverDensity, error) {
	memory.release()
	seen, err := s.liverAt(ctx, q.Collection, own, memory)
	if err != nil || seen == nil {
		return nil, err
	}
	rules := dicomLiverRules{*q.LiverMinMeanHu, *q.LiverMaxBelowSpleenHu, *q.LiverMinPartDifferenceHu}
	out := &dicomLiverDensity{
		dicomLiverValues: seen.dicomLiverValues, Parts: seen.parts, PartSpreadHu: partSpread(seen.parts), Rules: rules,
		Suggestions: []review.LowLiver{}, Changes: []dicomLiverChange{},
	}
	if !seen.ContrastLimitsDensity {
		out.Suggestions = review.LiverRules{
			MinMeanHU: rules.LiverMinMeanHu, MaxBelowSpleenHU: rules.LiverMaxBelowSpleenHu, MinPartDifferenceHU: rules.LiverMinPartDifferenceHu,
		}.Judge(seen.tissue, seen.parts, seen.spleen)
	}
	for _, date := range dates {
		at := seen
		if !date.current {
			at, err = s.liverAt(ctx, q.Collection, date.mask, memory)
			if _, refused := refusedForGood(err); refused || err == nil && at == nil {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		entry := dicomLiverAtDate{date.mask.StudyDate, date.mask.SeriesKey, date.mask.Key, date.current, at.dicomLiverValues}
		if n := len(out.Dates); n > 0 {
			out.Changes = append(out.Changes, liverChange(&out.Dates[n-1], &entry))
		}
		out.Dates = append(out.Dates, entry)
	}
	return out, nil
}

func partSpread(parts []review.TissuePart) float64 {
	low, high := parts[0].MedianHU, parts[0].MedianHU
	for _, p := range parts {
		low, high = min(low, p.MedianHU), max(high, p.MedianHU)
	}
	return roundTo(high-low, 1)
}

func liverChange(from, to *dicomLiverAtDate) dicomLiverChange {
	c := dicomLiverChange{FromDate: from.StudyDate, ToDate: to.StudyDate, MeanDifferenceHu: roundTo(to.MeanHu-from.MeanHu, 1), Limits: []string{}}
	c.Uncertainty = dicomErrors{"meanDifferenceHu": stats.Difference(1, from.Uncertainty["meanHu"], to.Uncertainty["meanHu"],
		stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU})}
	changes := map[string]float64{"meanDifferenceHu": c.MeanDifferenceHu}
	if from.LiverMinusSpleenHu != nil && to.LiverMinusSpleenHu != nil {
		c.LiverMinusSpleenDifferenceHu = new(roundTo(*to.LiverMinusSpleenHu-*from.LiverMinusSpleenHu, 1))
		// Both organs are on the same scale of their scan, so its error cancels.
		c.Uncertainty["liverMinusSpleenDifferenceHu"] = stats.Difference(1, from.Uncertainty["liverMinusSpleenHu"], to.Uncertainty["liverMinusSpleenHu"])
		changes["liverMinusSpleenDifferenceHu"] = *c.LiverMinusSpleenDifferenceHu
	}
	c.Beyond = c.Uncertainty.known().beyond(changes)
	if c.KvpDiffers = from.Kvp == nil || to.Kvp == nil || *from.Kvp != *to.Kvp; c.KvpDiffers {
		c.Limits = append(c.Limits, dicomLimitKvp)
	}
	if from.ContrastLimitsDensity || to.ContrastLimitsDensity {
		c.Limits = append(c.Limits, dicomLimitContrast)
	}
	return c
}
