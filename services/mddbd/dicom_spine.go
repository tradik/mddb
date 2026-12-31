package main

import (
	"context"
	"net/http"

	"mddb/internal/reference"
	"mddb/internal/spine"
)

// POST /v1/dicom/spine and /v1/dicom/spine/compare: the vertebral column of a CT
// series, level by level (package spine).

type dicomSpineRequest struct {
	dicomAnalysisTarget

	Options spine.Options `json:"options,omitzero"`
	// StoreMasks stores every vertebral body as a mask of the series.
	StoreMasks bool `json:"storeMasks,omitempty"`
	// References says which published reference values are given.
	References dicomReferenceChoice `json:"references,omitzero"`
}

func (*dicomSpineRequest) action() string { return dicomAnalysisSpine }

type dicomSpineAnswer struct {
	Collection string       `json:"collection"`
	Key        string       `json:"key"`
	StudyDate  string       `json:"studyDate"`
	Spine      *spine.Spine `json:"spine"`
	// Masks are the stored ones, absent without storeMasks.
	Masks []dicomSpineMask `json:"masks,omitempty"`
	// References set measurements beside published values, absent where there are none.
	References []reference.Assessment `json:"references,omitempty"`
	Disclaimer string                 `json:"disclaimer"`
}

type dicomSpineMask struct {
	Level int    `json:"level"`
	Label string `json:"label"`
	Key   string `json:"key"`
}

type dicomSpineCompareRequest struct {
	dicomAnalysisPair

	Options        spine.Options        `json:"options,omitzero"`
	CompareOptions spine.CompareOptions `json:"compareOptions,omitzero"`
}

func (*dicomSpineCompareRequest) action() string { return dicomAnalysisSpine + ".compare" }

type dicomSpineComparison struct {
	dicomPairAnswer

	Comparison *spine.Comparison `json:"comparison"`
	Disclaimer string            `json:"disclaimer"`
}

func (s *Server) handleDicomSpine(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 1, s.dicomSpine)
}

func (s *Server) handleDicomSpineCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2, s.dicomSpineCompare)
}

func dicomSpineAnalyser(options spine.Options) dicomAnalyser[spine.Spine] {
	return dicomAnalyser[spine.Spine]{
		kind: dicomAnalysisSpine, options: options,
		bytes: func(in *dicomAnalysisInput) int64 {
			return dicomBoxedBytes(spine.Bytes(in.volume), in)
		},
		reduced: func(r *spine.Spine) dicomReducedFields {
			return dicomReducedFields{&r.ReducedResolution, &r.Warnings, "Heights, angles and widths of the spine have no error of their own here: their precision is that of these voxels."}
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*spine.Spine, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := spine.Analyse(ctx, in.volume, o)
			if err != nil {
				return nil, nil, err
			}
			masks := make([]*dicomNewMask, len(result.Vertebrae))
			for i := range result.Vertebrae {
				v := &result.Vertebrae[i]
				masks[i] = newDicomPart(dicomMaskOfSpine, "Vertebra "+v.Label, "spine "+v.Label, v.Mask, dicomAnalysedPart{Part: "vertebra", Level: v.Label})
				v.Mask = nil
			}
			return result, masks, nil
		},
	}
}

func (s *Server) dicomSpine(ctx context.Context, q *dicomSpineRequest) (*dicomSpineAnswer, error) {
	if err := s.checkReferences(&q.References); err != nil {
		return nil, err // before the work
	}
	a, err := analyseDicom(ctx, s, q.Collection, q.Key, dicomSpineAnalyser(q.Options), q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomSpineAnswer{Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Spine: a.result, Disclaimer: dicomAnalysisDisclaimer}
	levels := map[string]int{}
	for i := range a.result.Vertebrae {
		levels[a.result.Vertebrae[i].Label] = a.result.Vertebrae[i].Level
	}
	for _, m := range a.masks {
		answer.Masks = append(answer.Masks, dicomSpineMask{levels[m.Level], m.Level, m.key})
	}
	answer.References, err = s.analysisReferences(ctx, &q.dicomAnalysisTarget, q.References, a.series, a.result)
	return answer, err
}

func (s *Server) dicomSpineCompare(ctx context.Context, q *dicomSpineCompareRequest) (*dicomSpineComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[spine.Spine], error) {
		return analyseDicom(ctx, s, q.Collection, key, dicomSpineAnalyser(q.Options), false)
	})
	if err != nil {
		return nil, err
	}
	pair, _, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	comparison, err := spine.Compare(before.result, after.result, q.CompareOptions)
	if err != nil {
		return nil, dicomAnalysisError(err)
	}
	return &dicomSpineComparison{pair, comparison, dicomAnalysisDisclaimer}, nil
}
