package main

import (
	"fmt"

	"mddb/internal/register"
	"mddb/internal/review"
)

// Filling in the answer of a review.

const (
	// dicomReviewDisclaimer goes with every review.
	dicomReviewDisclaimer = "Measurements for review by a clinician, not a diagnosis."
	// dicomReviewMaxListed bounds each list.
	dicomReviewMaxListed = 100

	dicomCaveatReviewMask = "Everything is measured inside the mask: what the mask leaves out is not reviewed, and tissue it wrongly includes is."
	dicomCaveatReviewRim  = "Parts with another density are averaged over about 6 mm and not looked for within 3.5 mm of the surface."
	dicomCaveatUneven     = "The inside of this structure has parts of different density by nature, so neither such parts nor dense foci are looked for. " +
		"The empty lists say nothing about them."
	dicomCaveatHollow = "The hollow of the kidney, with fat, vessels and the collecting system, is not searched for parts with another density. " +
		"A part next to it can belong to it, such as urine in a calyx."
	dicomCaveatFoci = "Dense foci are found by density alone. Material that is not much denser than soft tissue is not found, and one that is smaller " +
		"than about two slices looks fainter than it is or is missed."
	dicomCaveatSuggestion = "A suggestion follows from the place, density and shape of the focus. A clinician has to confirm it."
	dicomCaveatPlaces     = "Where a focus was not found at a date, the density at its place is measured there. The place comes from laying the outlines " +
		"of the two dates on each other and is searched with a margin for what is left between them. Thin slices show small foci earlier."
	dicomCaveatConfidence = "A confidence says how clearly the rules are met. It is no probability."
	dicomCaveatDateLimit  = "The study of %s was left out of the history of the foci: %s."
	dicomCaveatCandidates = "Only the largest %d candidates are listed."
)

func (q *dicomReviewRequest) answer(own *dicomReviewed, dates []*dicomReviewDate, histories []dicomFocusHistory) *dicomReviewAnswer {
	a := &dicomReviewAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: own.mask.StudyDate, Mask: own.used, Organ: dicomOrganOf(q.Organ, own.mask),
		Density: own.density, FilledVolumeMl: own.filledMl, Noise: own.noise, Shape: own.shape,
		Uncertainty: dicomErrors{"volumeMm3": own.mask.Errors.volumeMm3, "meanHu": own.mask.Errors.meanHu}.known(),
		Candidates:  []dicomReviewRegion{}, CandidatesTotal: len(own.candidates),
		DenseFoci: []dicomDenseFocus{}, FocusHistory: []dicomFocusHistory{}, Changes: []dicomReviewChange{},
		Rules:   dicomReviewRules{*q.MinZ, *q.MinVolumeMl, *q.MinVolumeChangePercent, *q.MinMeanChangeHu, *q.DenseMinHu, *q.DenseMinVoxels, *q.RaisedMinZ, *q.RaisedMinDifferenceHu, dicomErrorFactor},
		Caveats: []string{dicomCaveatReviewMask, dicomCaveatReviewRim}, Disclaimer: dicomReviewDisclaimer,
	}
	laid := q.laidOn(own)
	if laid != nil {
		a.Registration = &laid.report
	}
	for _, c := range own.candidates[:min(len(own.candidates), dicomReviewMaxListed)] {
		a.Candidates = append(a.Candidates, dicomReviewRegion{
			c.Direction, c.VolumeMl, c.MeanHU, c.DifferenceHU, c.Z, dicomErrors{"volumeMl": c.VolumeError, "meanHu": c.MeanError}, newDicomPlaced(&c.Focus, laid),
			newDicomMeasuredPart(&c.Measured),
		})
	}
	if len(own.candidates) > dicomReviewMaxListed {
		a.Caveats = append(a.Caveats, fmt.Sprintf(dicomCaveatCandidates, dicomReviewMaxListed))
	}
	a.addDates(q, dates)
	if !own.kind.HasCandidates() {
		a.Caveats = append(a.Caveats, dicomCaveatUneven)
	}
	if own.kind.HasFoci() {
		a.addFoci(own, dates, histories, laid)
	}
	return a
}

func (a *dicomReviewAnswer) addDates(q *dicomReviewRequest, dates []*dicomReviewDate) {
	for i, date := range dates {
		entry := dicomReviewDateAnswer{
			StudyDate: date.mask.StudyDate, SeriesKey: date.mask.SeriesKey, MaskKey: date.mask.Key,
			MeanHu: roundTo(date.mask.MeanHu, 1), Current: date.current,
			Uncertainty: dicomErrors{"volumeMl": date.mask.Errors.volumeMm3.Times(1e-3, 2), "meanHu": date.mask.Errors.meanHu}.known(),
		}
		if v := date.mask.VolumeMm3; v != nil {
			entry.VolumeMl = new(roundTo(*v/1000, 2))
		}
		a.Dates = append(a.Dates, entry)
		if i > 0 {
			a.Changes = append(a.Changes, q.change(dates[i-1], date))
		}
	}
}

func (a *dicomReviewAnswer) addFoci(own *dicomReviewed, dates []*dicomReviewDate, histories []dicomFocusHistory, laid *dicomAlignment) {
	a.Rules.DenseMinHu = own.foci.ThresholdHU
	a.ContrastLimitsDenseFoci, a.ContrastReason = own.foci.Contrast != "", own.foci.Contrast
	for i := range own.foci.List[:min(len(own.foci.List), dicomReviewMaxListed)] {
		focus, stone := newDicomDenseFocus(&own.foci.List[i], laid), own.stone(i)
		focus.StoneFacts, focus.StoneFactsReason = stone.facts, stone.reason
		a.DenseFoci = append(a.DenseFoci, focus)
	}
	a.FocusHistory = histories
	if own.kind == review.Kidney {
		a.Caveats = append(a.Caveats, dicomCaveatHollow)
	}
	a.Caveats = append(a.Caveats, dicomCaveatFoci, dicomCaveatSuggestion, dicomCaveatConfidence, dicomCaveatPlaces)
	for _, date := range dates {
		if left := date.seen.stonesLeftOut(); left != "" {
			a.Caveats = append(a.Caveats, date.mask.StudyDate+": "+left+".")
			if !date.current {
				a.stoneLimits = append(a.stoneLimits, "of "+date.mask.StudyDate+": "+left)
			}
		}
		if date.limit != "" {
			a.Caveats = append(a.Caveats, fmt.Sprintf(dicomCaveatDateLimit, date.mask.StudyDate, date.limit))
		}
	}
}

func newDicomPlaced(f *review.Focus, laid *dicomAlignment) dicomPlaced {
	p := dicomPlaced{
		Centre: dicomSeed(f.Centre), CentreMm: dicomPoint(f.CentreMm),
		Bounds: dicomIndexBox{dicomRange(f.Bounds.Slices), dicomRange(f.Bounds.Rows), dicomRange(f.Bounds.Columns)},
	}
	if laid != nil {
		p.ReferenceMm = new(dicomPoint(laid.toReference.Apply(f.CentreMm)))
	}
	return p
}

func newDicomDenseFocus(f *review.DenseFocus, laid *dicomAlignment) dicomDenseFocus {
	return dicomDenseFocus{
		dicomPlaced: newDicomPlaced(&f.Focus, laid), SizeMm: f.SizeMm, MaxDiameterMm: f.MaxDiameterMm, VolumeMm3: f.VolumeMm3,
		Voxels: f.Voxels, MaxHu: f.MaxHU, MeanHu: f.MeanHU, CoreHu: f.CoreHU, DensityBand: f.Band,
		Position: dicomFocusPlace{f.Position.Region, f.Position.Third}, Suggestion: f.Kind, Confidence: f.Confidence, Reasons: f.Reasons,
		Uncertainty:       dicomFocusErrors{f.Errors.SizeMm, f.Errors.MaxDiameterMm, f.Errors.VolumeMm3, f.Errors.CoreHU},
		dicomMeasuredPart: newDicomMeasuredPart(&f.Measured),
	}
}

// dicomPoint is a place to a tenth of a millimetre.
func dicomPoint(p register.Vec) register.Vec {
	for a := range p {
		p[a] = roundTo(p[a], 1) + 0 // no -0
	}
	return p
}
