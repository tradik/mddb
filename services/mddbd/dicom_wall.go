package main

import (
	"context"
	"fmt"
	"net/http"

	"mddb/internal/wall"
)

// POST /v1/dicom/wall and /v1/dicom/wall/compare: the muscles and fascia around
// the abdomen in a CT series, and the places where contents of the abdomen may lie
// beyond them (package wall).

type dicomWallRequest struct {
	dicomAnalysisTarget

	Options wall.Options `json:"options,omitzero"`
	// StoreMasks stores what lies beyond the layer at every place to review as a
	// mask of the series.
	StoreMasks bool `json:"storeMasks,omitempty"`
}

func (*dicomWallRequest) action() string { return dicomAnalysisWall }

type dicomWallAnswer struct {
	Collection string     `json:"collection"`
	Key        string     `json:"key"`
	StudyDate  string     `json:"studyDate"`
	Wall       *wall.Wall `json:"wall"`
	// SpineUsed: the vertebrae name the heights. Without them the opening of the
	// diaphragm is not looked at.
	SpineUsed bool `json:"spineUsed"`
	// Masks are the stored ones, absent without storeMasks.
	Masks      []dicomWallMask `json:"masks,omitempty"`
	Disclaimer string          `json:"disclaimer"`
}

// dicomWallMask belongs to the place with this number in placesToReview, counted
// from 0.
type dicomWallMask struct {
	Place int    `json:"place"`
	Key   string `json:"key"`
}

type dicomWallCompareRequest struct {
	dicomAnalysisPair

	Options wall.Options `json:"options,omitzero"`
}

func (*dicomWallCompareRequest) action() string { return dicomAnalysisWall + ".compare" }

type dicomWallComparison struct {
	dicomPairAnswer

	Comparison *wall.Comparison `json:"comparison"`
	Disclaimer string           `json:"disclaimer"`
}

// The spine of each series may have to be measured first.
const dicomWallAnalyses = 2

func (s *Server) handleDicomWall(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, dicomWallAnalyses, s.dicomWall)
}

func (s *Server) handleDicomWallCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2*dicomWallAnalyses, s.dicomWallCompare)
}

// dicomMaskOfWall is the method of the masks.
const dicomMaskOfWall = "wallAnalysis"

// analyseWall is a variable only so that a test need not draw a large scan.
var analyseWall = wall.Analyse

// wallPartName is the last part of the key of the mask of a place.
func wallPartName(place int) string { return fmt.Sprintf("wall place %d", place+1) }

func dicomWallAnalyser(options wall.Options) dicomAnalyser[wall.Wall] {
	return dicomAnalyser[wall.Wall]{
		kind: dicomAnalysisWall, options: options,
		prepare: func(_ context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			return nil
		},
		bytes: func(in *dicomAnalysisInput) int64 { return wall.Bytes(in.volume) },
		reduced: func(r *wall.Wall) dicomReducedFields {
			return dicomReducedFields{&r.ReducedResolution, &r.Warnings, "Openings of a few millimetres may be missed."}
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*wall.Wall, []*dicomNewMask, error) {
			o := options
			o.Spine, o.PatientPosition, o.MaxBytes = in.spine, in.meta.text(dicomMetaPosition), in.maxBytes
			result, err := analyseWall(ctx, in.volume, o)
			if err != nil {
				return nil, nil, err
			}
			result.Options.Spine = nil // not to be kept twice
			masks := make([]*dicomNewMask, len(result.PlacesToReview))
			for i := range result.PlacesToReview {
				p := &result.PlacesToReview[i]
				label := sentenceStart(joinWords(wallKindLabels[p.Kind], wallPlaceWords(p.Location, p.Side)))
				masks[i] = newDicomPart(dicomMaskOfWall, label, wallPartName(i), p.Mask, dicomAnalysedPart{Part: p.Kind, Level: p.Level})
				p.Mask = nil
			}
			return result, masks, nil
		},
	}
}

// measureWall measures the spine first, which names the heights.
func (s *Server) measureWall(ctx context.Context, collection, key string, options wall.Options, store bool) (*dicomAnalysed[wall.Wall], error) {
	if err := s.mayStoreParts(ctx, collection, store); err != nil {
		return nil, err
	}
	if err := s.spineFirst(ctx, collection, key); err != nil {
		return nil, err
	}
	a, err := analyseDicom(ctx, s, collection, key, dicomWallAnalyser(options), store)
	if err == nil && store {
		err = s.dropOldParts(collection, key, dicomMaskOfWall, a.masks)
	}
	return a, err
}

func (s *Server) dicomWall(ctx context.Context, q *dicomWallRequest) (*dicomWallAnswer, error) {
	a, err := s.measureWall(ctx, q.Collection, q.Key, q.Options, q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomWallAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Wall: a.result, SpineUsed: a.spineUsed, Disclaimer: dicomAnalysisDisclaimer,
	}
	stored := storedPartKeys(q.Key, a.masks)
	for i := range a.result.PlacesToReview {
		if key := stored(wallPartName(i)); key != "" {
			answer.Masks = append(answer.Masks, dicomWallMask{i, key})
		}
	}
	return answer, nil
}

func (s *Server) dicomWallCompare(ctx context.Context, q *dicomWallCompareRequest) (*dicomWallComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[wall.Wall], error) {
		return s.measureWall(ctx, q.Collection, key, q.Options, false)
	})
	if err != nil {
		return nil, err
	}
	pair, _, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	comparison, err := wall.Compare(before.result, after.result)
	if err != nil {
		return nil, dicomAnalysisError(err)
	}
	return &dicomWallComparison{pair, comparison, dicomAnalysisDisclaimer}, nil
}
