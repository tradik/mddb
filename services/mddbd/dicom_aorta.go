package main

import (
	"context"
	"net/http"

	"mddb/internal/aorta"
	"mddb/internal/reference"
)

// POST /v1/dicom/aorta and /v1/dicom/aorta/compare: the aorta of a CT series
// along its centreline (package aorta).

type dicomAortaRequest struct {
	dicomAnalysisTarget

	Options aorta.Options `json:"options,omitzero"`
	// StoreMasks stores the vessel and the calcium in its wall as masks of the
	// series.
	StoreMasks bool `json:"storeMasks,omitempty"`
	// References says which published reference values are given.
	References dicomReferenceChoice `json:"references,omitzero"`
}

func (*dicomAortaRequest) action() string { return dicomAnalysisAorta }

type dicomAortaAnswer struct {
	Collection string       `json:"collection"`
	Key        string       `json:"key"`
	StudyDate  string       `json:"studyDate"`
	Aorta      *aorta.Aorta `json:"aorta"`
	// SpineUsed: the vertebrae measured before gave the levels. Without them the
	// zones are not certain.
	SpineUsed bool `json:"spineUsed"`
	// Masks are the stored ones, absent without storeMasks.
	Masks *dicomAortaMasks `json:"masks,omitempty"`
	// References set measurements beside published values, absent where there are none.
	References []reference.Assessment `json:"references,omitempty"`
	Disclaimer string                 `json:"disclaimer"`
}

// dicomAortaMasks are keys; Calcium is absent when there is none.
type dicomAortaMasks struct {
	Vessel  string `json:"vessel"`
	Calcium string `json:"calcium,omitempty"`
}

type dicomAortaCompareRequest struct {
	dicomAnalysisPair

	Options aorta.Options `json:"options,omitzero"`
	// CompareOptions.IntervalDays is always taken from the dates of the studies.
	CompareOptions aorta.CompareOptions `json:"compareOptions,omitzero"`
}

func (*dicomAortaCompareRequest) action() string { return dicomAnalysisAorta + ".compare" }

type dicomAortaComparison struct {
	dicomPairAnswer

	Comparison *aorta.Comparison `json:"comparison"`
	Disclaimer string            `json:"disclaimer"`
}

func (s *Server) handleDicomAorta(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 1, s.dicomAorta)
}

func (s *Server) handleDicomAortaCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2, s.dicomAortaCompare)
}

const (
	dicomPartVessel  = "vessel"
	dicomPartCalcium = "calcium"
)

func dicomAortaAnalyser(options aorta.Options) dicomAnalyser[aorta.Aorta] {
	return dicomAnalyser[aorta.Aorta]{
		kind: dicomAnalysisAorta, options: options,
		prepare: func(_ context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			return nil
		},
		bytes: func(in *dicomAnalysisInput) int64 {
			return dicomBoxedBytes(aorta.Bytes(in.volume), in)
		},
		reduced: func(r *aorta.Aorta) dicomReducedFields {
			return dicomReducedFields{&r.ReducedResolution, &r.Warnings, "Small deposits of calcium are averaged away, so the calcium is not comparable with a result in all voxels."}
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*aorta.Aorta, []*dicomNewMask, error) {
			o := options
			o.Spine, o.MaxBytes = in.spine, in.maxBytes
			result, err := aorta.Analyse(ctx, in.volume, o)
			if err != nil {
				return nil, nil, err
			}
			masks := []*dicomNewMask{
				newDicomPart(dicomMaskOfAorta, "Aorta", "aorta vessel", result.Mask, dicomAnalysedPart{Part: dicomPartVessel}),
				newDicomPart(dicomMaskOfAorta, "Aortic calcium", "aorta calcium", result.CalciumMask, dicomAnalysedPart{Part: dicomPartCalcium}),
			}
			result.Mask, result.CalciumMask = nil, nil
			return result, masks, nil
		},
	}
}

func (s *Server) dicomAorta(ctx context.Context, q *dicomAortaRequest) (*dicomAortaAnswer, error) {
	if err := s.checkReferences(&q.References); err != nil {
		return nil, err // before the work
	}
	a, err := analyseDicom(ctx, s, q.Collection, q.Key, dicomAortaAnalyser(q.Options), q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomAortaAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Aorta: a.result, SpineUsed: a.spineUsed, Disclaimer: dicomAnalysisDisclaimer,
	}
	if q.StoreMasks {
		keys := map[string]string{}
		for _, m := range a.masks {
			keys[m.Part] = m.key
		}
		answer.Masks = &dicomAortaMasks{keys[dicomPartVessel], keys[dicomPartCalcium]}
	}
	answer.References, err = s.analysisReferences(ctx, &q.dicomAnalysisTarget, q.References, a.series, a.result)
	return answer, err
}

func (s *Server) dicomAortaCompare(ctx context.Context, q *dicomAortaCompareRequest) (*dicomAortaComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[aorta.Aorta], error) {
		return analyseDicom(ctx, s, q.Collection, key, dicomAortaAnalyser(q.Options), false)
	})
	if err != nil {
		return nil, err
	}
	pair, days, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	q.CompareOptions.IntervalDays = float64(derefInt(days, 0))
	comparison, err := aorta.Compare(before.result, after.result, q.CompareOptions)
	if err != nil {
		return nil, dicomAnalysisError(err)
	}
	return &dicomAortaComparison{pair, comparison, dicomAnalysisDisclaimer}, nil
}
