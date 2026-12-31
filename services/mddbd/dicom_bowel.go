package main

import (
	"context"
	"fmt"
	"net/http"

	"mddb/internal/bowel"
)

// POST /v1/dicom/bowel and /v1/dicom/bowel/compare: gas, fluid and dense content
// of the bowel in a CT series, the parts that can be followed, and places to look
// at (package bowel).

type dicomBowelRequest struct {
	dicomAnalysisTarget

	Options bowel.Options `json:"options,omitzero"`
	// StoreMasks stores the gas, the gas outside bowel, the outpouchings and the
	// lumen of every segment as masks of the series.
	StoreMasks bool `json:"storeMasks,omitempty"`
}

func (*dicomBowelRequest) action() string { return dicomAnalysisBowel }

type dicomBowelAnswer struct {
	Collection string       `json:"collection"`
	Key        string       `json:"key"`
	StudyDate  string       `json:"studyDate"`
	Bowel      *bowel.Bowel `json:"bowel"`
	dicomBowelKnown
	// Masks are the stored ones, absent without storeMasks.
	Masks      *dicomBowelMasks `json:"masks,omitempty"`
	Disclaimer string           `json:"disclaimer"`
}

// dicomBowelKnown says what was known about the series before.
type dicomBowelKnown struct {
	SpineUsed bool `json:"spineUsed"`
	WallUsed  bool `json:"wallUsed"`
	// OrgansUsed are those with a mask, which are not searched for bowel.
	OrgansUsed []string `json:"organsUsed"`
}

// dicomBowelMasks are keys. One of nothing is absent.
type dicomBowelMasks struct {
	Gas             string                  `json:"gas,omitempty"`
	GasOutsideBowel string                  `json:"gasOutsideBowel,omitempty"`
	Outpouchings    string                  `json:"outpouchings,omitempty"`
	Segments        []dicomBowelSegmentMask `json:"segments"`
}

type dicomBowelSegmentMask struct {
	Segment int    `json:"segment"`
	Class   string `json:"class"`
	Key     string `json:"key"`
}

type dicomBowelCompareRequest struct {
	dicomAnalysisPair

	Options bowel.Options `json:"options,omitzero"`
}

func (*dicomBowelCompareRequest) action() string { return dicomAnalysisBowel + ".compare" }

type dicomBowelComparison struct {
	dicomPairAnswer

	Comparison *bowel.Comparison `json:"comparison"`
	Disclaimer string            `json:"disclaimer"`
}

// The spine and the wall of each series may have to be measured first.
const dicomBowelAnalyses = 3

func (s *Server) handleDicomBowel(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, dicomBowelAnalyses, s.dicomBowel)
}

func (s *Server) handleDicomBowelCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2*dicomBowelAnalyses, s.dicomBowelCompare)
}

// measureBowel measures the spine and the wall first. They give the landmarks a
// comparison needs, and the wall the border of the abdomen.
func (s *Server) measureBowel(ctx context.Context, collection, key string, options bowel.Options, store bool) (*dicomAnalysed[bowel.Bowel], dicomBowelKnown, error) {
	known := dicomBowelKnown{OrgansUsed: []string{}}
	if err := s.mayStoreParts(ctx, collection, store); err != nil {
		return nil, known, err
	}
	for _, first := range []func(context.Context, string, string) error{s.spineFirst, s.wallFirst} {
		if err := first(ctx, collection, key); err != nil {
			return nil, known, err
		}
	}
	a, err := analyseDicom(ctx, s, collection, key, dicomBowelAnalyser(options, store, &known), store)
	if err == nil && store {
		err = s.dropOldParts(collection, key, dicomMaskOfBowel, a.masks)
	}
	return a, known, err
}

func (s *Server) dicomBowel(ctx context.Context, q *dicomBowelRequest) (*dicomBowelAnswer, error) {
	a, known, err := s.measureBowel(ctx, q.Collection, q.Key, q.Options, q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomBowelAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Bowel: a.result, dicomBowelKnown: known, Disclaimer: dicomAnalysisDisclaimer,
	}
	if q.StoreMasks {
		answer.Masks = bowelMaskKeys(q.Key, a)
	}
	return answer, nil
}

func bowelMaskKeys(seriesKey string, a *dicomAnalysed[bowel.Bowel]) *dicomBowelMasks {
	key := storedPartKeys(seriesKey, a.masks)
	out := &dicomBowelMasks{key(bowelPartGas), key(bowelPartOutside), key(bowelPartPouches), []dicomBowelSegmentMask{}}
	for i := range a.result.Segments {
		s := &a.result.Segments[i]
		if at := key(bowelPartSegment(s.ID)); at != "" {
			out.Segments = append(out.Segments, dicomBowelSegmentMask{s.ID, s.Class, at})
		}
	}
	return out
}

func bowelPartSegment(id int) string { return fmt.Sprintf("bowel segment %d", id) }

func (s *Server) dicomBowelCompare(ctx context.Context, q *dicomBowelCompareRequest) (*dicomBowelComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[bowel.Bowel], error) {
		a, _, err := s.measureBowel(ctx, q.Collection, key, q.Options, false)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	pair, _, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	comparison, err := bowel.Compare(before.result, after.result)
	if err != nil {
		return nil, dicomAnalysisError(err)
	}
	return &dicomBowelComparison{pair, comparison, dicomAnalysisDisclaimer}, nil
}
