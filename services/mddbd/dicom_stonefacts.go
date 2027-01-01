package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/locate"
	"mddb/internal/review"
	"mddb/internal/stonefacts"
)

// The dense foci of a kidney measured as possible stones (package stonefacts): a
// part of a review for the reviewed date, and the changes over the dates.

// dicomStoneMaxFoci bounds the foci of a date that are measured. A kidney with more has
// no single stone to plan for. Tests lower it.
var dicomStoneMaxFoci = 20

// dicomStoneRequest is the option stoneFacts of a review. A zero
// value stands for the default.
type dicomStoneRequest struct {
	SizeMarksMm        []float64 `json:"sizeMarksMm,omitempty"`
	DensityMarkHu      float64   `json:"densityMarkHu,omitempty"`
	SkinDistanceMarkMm float64   `json:"skinDistanceMarkMm,omitempty"`
	// PositionMark is upper, middle or lower.
	PositionMark string `json:"positionMark,omitempty"`
	// Models are the ids of published models. Absent means all; an empty list turns
	// them off.
	Models []string `json:"models,omitempty"`
	// Full adds every line and place to the short form of the tool. The route always
	// gives them.
	Full bool `json:"full,omitempty"`
}

func (s *Server) stoneOptions(q *dicomStoneRequest) stonefacts.Options {
	o := stonefacts.Options{Table: s.Dicom.stoneModels()}
	if q != nil {
		o.SizeMarksMm, o.DensityMarkHu, o.SkinDistanceMarkMm, o.PositionMark, o.Models = q.SizeMarksMm, q.DensityMarkHu, q.SkinDistanceMarkMm, q.PositionMark, q.Models
	}
	return o
}

// checkStoneOptions refuses options before anything is measured. The package looks
// at them first.
func (s *Server) checkStoneOptions(q *dicomStoneRequest) error {
	if q == nil {
		return nil
	}
	if _, err := stonefacts.Analyse(context.Background(), stonefacts.Input{}, s.stoneOptions(q)); errors.Is(err, trunk.ErrOptions) {
		return dicomInvalid("stoneFacts: %s", plainError(err))
	}
	return nil
}

// dicomStone is a focus measured as a possible stone, or why it was not.
type dicomStone struct {
	facts  *stonefacts.Facts
	reason string
}

func (r *dicomReviewed) stone(i int) dicomStone {
	if i < len(r.stones) {
		return r.stones[i]
	}
	return dicomStone{}
}

// dicomKidneyFoci are the dense foci of a kidney at one date. own: it is the date that
// is reviewed.
type dicomKidneyFoci struct {
	mask      *dicomMask
	structure *review.Structure
	list      []review.DenseFocus
	own       bool
}

// measureStones measures the foci of a kidney. Of a date other than the reviewed one
// only the sizes and densities are used, so it gets no estimates.
func (s *Server) measureStones(ctx context.Context, d *dicomSeries, q *dicomReviewRequest, kidney *dicomKidneyFoci, memory *dicomMemory) ([]dicomStone, error) {
	foci := kidney.list
	if len(foci) == 0 {
		return nil, nil
	}
	out, held := make([]dicomStone, len(foci)), memory.held
	in, reason, err := s.stoneInput(ctx, d, q, kidney.mask, len(foci), kidney.own)
	if err != nil {
		return nil, err
	}
	options := s.stoneOptions(q.StoneFacts)
	if !kidney.own {
		options.Models = []string{}
	}
	for i := range foci {
		switch {
		case reason != "":
			out[i].reason = reason
		case i >= dicomStoneMaxFoci:
			out[i].reason = stonesLeftOut(len(foci))
		default:
			if out[i], err = measureStone(ctx, in, kidney.structure, &foci[i], options, memory, held); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func measureStone(ctx context.Context, in stonefacts.Input, structure *review.Structure, focus *review.DenseFocus, options stonefacts.Options, memory *dicomMemory, held int64) (dicomStone, error) {
	var err error
	if in.Focus, err = structure.Mask(focus); err != nil {
		return dicomStone{}, err
	}
	in.Reviewed = &stonefacts.Reviewed{
		VolumeMm3: focus.VolumeMm3, VolumeError: focus.Errors.VolumeMm3, LargestDiameterMm: focus.MaxDiameterMm, DiameterError: focus.Errors.MaxDiameterMm,
	}
	// The surroundings of the kidney are held at the same time.
	if err := memory.reserve(ctx, held+stonefacts.Bytes(in), errDicomReviewTooLarge); err != nil {
		return dicomStone{}, err
	}
	facts, err := stonefacts.Analyse(ctx, in, options)
	if refused := (*trunk.Refusal)(nil); errors.As(err, &refused) {
		return dicomStone{reason: refused.Message}, nil
	}
	return dicomStone{facts: facts}, err
}

// stoneInput is what is the same for all foci of a kidney. reason says why none can be
// measured.
func (s *Server) stoneInput(ctx context.Context, d *dicomSeries, q *dicomReviewRequest, mask *dicomMask, foci int, own bool) (in stonefacts.Input, reason string, err error) {
	volume, err := d.analysisVolume()
	if refused, final := refusedForGood(err); final {
		return in, refused.message, nil
	}
	doc, err := s.loadDicomSeriesDoc(ctx, q.Collection, mask.SeriesKey)
	if err != nil {
		return in, "", err
	}
	m := dicomMeta(doc.Meta)
	volume.SliceThicknessMm = derefFloat64(m.number(dicomMetaSliceThickness), 0)
	in = stonefacts.Input{
		Series: volume, Kidney: mask.Mask, ContrastAgent: statedYes(m.yesNo(dicomMetaContrast)), FociInKidney: &foci,
		Side: map[string]string{string(locate.LeftKidney): stonefacts.SideLeft, string(locate.RightKidney): stonefacts.SideRight}[dicomOrganOf(q.Organ, &mask.dicomMaskInfo)],
	}
	if own && !q.References.personHidden {
		person, err := s.personOfSeries(ctx, q.Collection, mask.SeriesKey)
		if err != nil {
			return in, "", err
		}
		in.Age = person.ageForModels()
	}
	return in, "", nil
}

// ageForModels is the age as far as it is known, as two years or as a band.
func (p *dicomPerson) ageForModels() *stonefacts.AgeRange {
	age := p.ageRange(false)
	if age == nil {
		return nil
	}
	out := &stonefacts.AgeRange{From: float64(age.From)}
	if age.To != nil {
		out.To = new(float64(*age.To))
	}
	return out
}

// stonesLeftOut says how many foci were not measured of a date with more than
// dicomStoneMaxFoci. They are sorted by their volume.
func stonesLeftOut(found int) string {
	return fmt.Sprintf("only the %d largest by volume of the %d dense foci of this date were measured as possible stones, and %d were not",
		dicomStoneMaxFoci, found, found-dicomStoneMaxFoci)
}

// stonesLeftOut is the same for a date of a review; empty when none was left out, and
// where nothing could be measured, which every focus says.
func (r *dicomReviewed) stonesLeftOut() string {
	if r == nil || len(r.stones) <= dicomStoneMaxFoci || r.stones[dicomStoneMaxFoci].reason != stonesLeftOut(len(r.stones)) {
		return ""
	}
	return stonesLeftOut(len(r.stones))
}

// stoneHistory follows a focus over the dates up to one, all when that is empty; nil
// when it was measured at none.
func stoneHistory(dates []dicomFocusAtDate, until string) *stonefacts.History {
	var list []stonefacts.Dated
	measured := false
	for i := range dates {
		d := &dates[i]
		day, err := time.Parse(time.DateOnly, d.StudyDate)
		if err != nil || until != "" && d.StudyDate > until {
			continue
		}
		at := stonefacts.Dated{Date: day, State: d.State, Facts: d.stone}
		if d.assessed && d.shared != nil {
			at.PlaceMm, at.PlaceErrorMm = new(stonefacts.Vec(d.shared.at)), d.shared.residualMm
		}
		measured = measured || d.stone != nil
		list = append(list, at)
	}
	if !measured {
		return nil
	}
	h, _ := stonefacts.Follow(list, 0) // a review has one mask for a date, the oldest first
	return h
}

// reviewReferences sets the volume of the organ and the density of a liver beside
// published values.
func (s *Server) reviewReferences(ctx context.Context, q *dicomReviewRequest, own *dicomReviewed, a *dicomReviewAnswer) error {
	if q.fociOnly {
		return nil
	}
	refs, err := s.referencesOf(ctx, q.Collection, q.Key, q.References)
	if err != nil || refs == nil {
		return err
	}
	doc, err := s.loadDicomSeriesDoc(ctx, q.Collection, q.Key)
	if err != nil {
		return err
	}
	a.References = refs.of(newDicomScanFacts(doc.Meta), organReferences(a.Organ, own.mask))
	if a.LiverDensity != nil {
		a.References = append(a.References, refs.of(a.LiverDensity.scanFacts(), a.LiverDensity.references())...)
	}
	return nil
}
