package main

import (
	"context"
	"errors"
	"net/http"

	"mddb/internal/bodycomp"
	"mddb/internal/locate"
	"mddb/internal/reference"
)

// POST /v1/dicom/body and /v1/dicom/body/compare: the size of the trunk, its fat
// and its muscles in a CT series (package bodycomp).

type dicomBodyRequest struct {
	dicomAnalysisTarget

	Options bodycomp.Options `json:"options,omitzero"`
	// StoreMasks stores the classes of tissue in the slice at the level as masks
	// of the series.
	StoreMasks bool `json:"storeMasks,omitempty"`
	// References says which published reference values are given.
	References dicomReferenceChoice `json:"references,omitzero"`
}

func (*dicomBodyRequest) action() string { return dicomAnalysisBody }

type dicomBodyAnswer struct {
	Collection string         `json:"collection"`
	Key        string         `json:"key"`
	StudyDate  string         `json:"studyDate"`
	Body       *bodycomp.Body `json:"body"`
	// SpineUsed: the vertebrae measured before gave the level.
	SpineUsed bool `json:"spineUsed"`
	// Masks are the keys of the stored ones by class, absent without storeMasks.
	Masks map[string]string `json:"masks,omitempty"`
	// Stated is absent when neither the weight nor the height is known.
	Stated *dicomStated `json:"stated,omitempty"`
	// References set measurements beside published values, absent where there are none.
	References []reference.Assessment `json:"references,omitempty"`
	Disclaimer string                 `json:"disclaimer"`
}

type dicomBodyCompareRequest struct {
	dicomAnalysisPair

	Options bodycomp.Options `json:"options,omitzero"`
}

func (*dicomBodyCompareRequest) action() string { return dicomAnalysisBody + ".compare" }

type dicomBodyComparison struct {
	dicomPairAnswer

	Comparison *bodycomp.Comparison `json:"comparison"`
	// SideBySide has the stated weight and height next to what was measured.
	SideBySide bodycomp.SideBySide `json:"sideBySide"`
	// StatedBefore and StatedAfter say where these come from, absent when not known.
	StatedBefore *dicomStated `json:"statedBefore,omitempty"`
	StatedAfter  *dicomStated `json:"statedAfter,omitempty"`
	Disclaimer string              `json:"disclaimer"`
}

func (s *Server) handleDicomBody(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 1, s.dicomBody)
}

func (s *Server) handleDicomBodyCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2, s.dicomBodyCompare)
}

// dicomTissues are the classes with the labels of their masks.
var dicomTissues = [][2]string{
	{bodycomp.ClassSubcutaneous, "Subcutaneous fat"}, {bodycomp.ClassVisceral, "Visceral fat"}, {bodycomp.ClassIntermuscular, "Intermuscular fat"},
	{bodycomp.ClassMuscle, "Muscle"}, {bodycomp.ClassBone, "Bone at the level"}, {bodycomp.ClassOther, "Other tissue"},
}

func dicomBodyAnalyser(options bodycomp.Options) dicomAnalyser[bodycomp.Body] {
	input := func(in *dicomAnalysisInput) bodycomp.Input {
		return bodycomp.Input{
			Series: in.volume, Spine: in.spine, KidneyLowerPolesMm: in.kidneyPolesMm, Position: in.position(), ContrastAgent: in.contrastAgent(),
		}
	}
	return dicomAnalyser[bodycomp.Body]{
		kind: dicomAnalysisBody, options: options,
		prepare: func(ctx context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			return in.findKidneyPoles(ctx)
		},
		bytes: func(in *dicomAnalysisInput) int64 { return bodycomp.Bytes(input(in)) },
		reduced: func(r *bodycomp.Body) dicomReducedFields {
			return dicomReducedFields{&r.ReducedResolution, &r.Warnings, "Thin layers of fat between muscles are counted less exactly."}
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*bodycomp.Body, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := bodycomp.Analyse(ctx, input(in), o)
			if err != nil {
				return nil, nil, err
			}
			masks := make([]*dicomNewMask, len(dicomTissues))
			for i, tissue := range dicomTissues {
				masks[i] = newDicomPart(dicomMaskOfBody, tissue[1], "body "+tissue[1], result.Classes[tissue[0]],
					dicomAnalysedPart{Part: tissue[0], Level: result.Reference.Level})
			}
			result.Classes = nil
			return result, masks, nil
		},
	}
}

// findKidneyPoles takes the lower ends of the kidneys from their masks, for a
// series whose vertebrae have no certain names. A mask that cannot be used is
// left out.
func (in *dicomAnalysisInput) findKidneyPoles(ctx context.Context) error {
	if in.spine != nil && in.spine.LabelsCertain {
		return nil
	}
	masks, err := in.s.currentMasksOf(in.collection, in.series.key)
	if err != nil {
		return err
	}
	for i := range masks {
		organ := locate.Organ(dicomOrganOf("", &masks[i]))
		if organ != locate.LeftKidney && organ != locate.RightKidney || masks[i].Incomplete || masks[i].Focus != nil {
			continue
		}
		if mask, err := in.s.loadDicomMask(ctx, in.collection, masks[i].Key); err == nil {
			b, _ := mask.Mask.Bounds() // a stored mask has voxels
			step := in.volume.Spacing.Slice * in.volume.SliceDirection[2]
			low := min(float64(b.Slices.Start)*step, float64(b.Slices.End-1)*step)
			in.kidneyPolesMm = append(in.kidneyPolesMm, in.volume.Origin[2]+low)
		}
	}
	return ctx.Err()
}

func (s *Server) dicomBody(ctx context.Context, q *dicomBodyRequest) (*dicomBodyAnswer, error) {
	if err := s.checkReferences(&q.References); err != nil {
		return nil, err // before the work
	}
	a, err := analyseDicom(ctx, s, q.Collection, q.Key, dicomBodyAnalyser(q.Options), q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomBodyAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Body: a.result, SpineUsed: a.spineUsed,
		Disclaimer: dicomAnalysisDisclaimer,
	}
	if answer.Stated, err = s.dicomStatedOf(ctx, q.Collection, q.Key); err != nil {
		return nil, err
	}
	for _, m := range a.masks {
		if answer.Masks == nil {
			answer.Masks = map[string]string{}
		}
		answer.Masks[m.Part] = m.key
	}
	answer.References, err = s.analysisReferences(ctx, &q.dicomAnalysisTarget, q.References, a.series, a.result)
	return answer, err
}

// dicomBodyCompareError says what to do about heights that cannot be matched
// for want of a measured spine.
func dicomBodyCompareError(err error, spinesUsed bool) error {
	if errors.Is(err, bodycomp.ErrNoMatch) && !spinesUsed {
		return dicomRefusal(http.StatusConflict, "noMatch", "the heights of the two series cannot be matched: measure the spine of both series first")
	}
	return dicomAnalysisError(err)
}

func (s *Server) dicomBodyCompare(ctx context.Context, q *dicomBodyCompareRequest) (*dicomBodyComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[bodycomp.Body], error) {
		return analyseDicom(ctx, s, q.Collection, key, dicomBodyAnalyser(q.Options), false)
	})
	if err != nil {
		return nil, err
	}
	pair, days, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	comparison, err := bodycomp.Compare(before.result, after.result)
	if err != nil {
		return nil, dicomBodyCompareError(err, before.spineUsed && after.spineUsed)
	}
	statedBefore, err := s.dicomStatedOf(ctx, q.Collection, q.BeforeKey)
	if err != nil {
		return nil, err
	}
	statedAfter, err := s.dicomStatedOf(ctx, q.Collection, q.AfterKey)
	if err != nil {
		return nil, err
	}
	together := bodycomp.Together(statedBefore.on(pair.BeforeDate), statedAfter.on(pair.AfterDate), comparison)
	together.Dates, together.Days = [2]string{pair.BeforeDate, pair.AfterDate}, derefInt(days, 0)
	return &dicomBodyComparison{pair, comparison, together, statedBefore, statedAfter, dicomAnalysisDisclaimer}, nil
}
