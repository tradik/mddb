package main

import (
	"context"
	"net/http"

	"mddb/internal/appendix"
	"mddb/internal/bowel"
)

// POST /v1/dicom/appendix and /v1/dicom/appendix/compare: whether a tube like the
// appendix is found at the caecum in a CT series, its measures, and places to look
// at (package appendix).

const dicomAnalysisAppendix = "appendix"

type dicomAppendixRequest struct {
	dicomAnalysisTarget

	Options appendix.Options `json:"options,omitzero"`
}

func (*dicomAppendixRequest) action() string { return dicomAnalysisAppendix }

type dicomAppendixAnswer struct {
	Collection string             `json:"collection"`
	Key        string             `json:"key"`
	StudyDate  string             `json:"studyDate"`
	Appendix   *appendix.Appendix `json:"appendix"`
	dicomAppendixKnown
	Disclaimer string `json:"disclaimer"`
}

// dicomAppendixKnown says what was known about the series before.
type dicomAppendixKnown struct {
	// BowelUsed: without the bowel the caecum is not known.
	BowelUsed bool `json:"bowelUsed"`
	SpineUsed bool `json:"spineUsed"`
}

type dicomAppendixCompareRequest struct {
	dicomAnalysisPair

	Options appendix.Options `json:"options,omitzero"`
}

func (*dicomAppendixCompareRequest) action() string { return dicomAnalysisAppendix + ".compare" }

type dicomAppendixComparison struct {
	dicomPairAnswer

	Comparison *appendix.Comparison `json:"comparison"`
	Disclaimer string               `json:"disclaimer"`
}

// The spine, the wall and the bowel of each series may have to be measured first.
const dicomAppendixAnalyses = 1 + dicomBowelAnalyses

func (s *Server) handleDicomAppendix(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, dicomAppendixAnalyses, s.dicomAppendix)
}

func (s *Server) handleDicomAppendixCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2*dicomAppendixAnalyses, s.dicomAppendixCompare)
}

// analyseAppendix is a variable only so that a test need not draw a large scan.
var analyseAppendix = appendix.Analyse

// dicomAppendixAnalyser fills in known. A smaller volume would hide the tube, so it
// is not offered.
func dicomAppendixAnalyser(options appendix.Options, known *dicomAppendixKnown) dicomAnalyser[appendix.Appendix] {
	var found *bowel.Bowel
	input := func(in *dicomAnalysisInput) appendix.Input {
		return appendix.Input{Series: in.volume, Bowel: found, Spine: in.spine, ContrastAgent: in.contrastAgent()}
	}
	return dicomAnalyser[appendix.Appendix]{
		kind: dicomAnalysisAppendix, options: options,
		prepare: func(_ context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			found = in.useBowel()
			known.BowelUsed, known.SpineUsed = found != nil, in.spine != nil
			return nil
		},
		bytes: func(in *dicomAnalysisInput) int64 { return appendix.Bytes(input(in)) },
		run: func(ctx context.Context, in *dicomAnalysisInput) (*appendix.Appendix, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := analyseAppendix(ctx, input(in), o)
			return result, nil, err
		},
	}
}

// useBowel takes the result of the bowel there is.
func (in *dicomAnalysisInput) useBowel() *bowel.Bowel {
	found, options := in.s.latestAnalysis(in.collection, in.series, dicomAnalysisBowel)
	if found == nil {
		return nil
	}
	in.more = append(in.more, dicomAnalysisBowel, options)
	return found.(*bowel.Bowel)
}

// bowelFirst measures the bowel like a request for it, with the spine and the wall
// before it.
func (s *Server) bowelFirst(ctx context.Context, collection, key string) error {
	for _, first := range []func(context.Context, string, string) error{s.spineFirst, s.wallFirst} {
		if err := first(ctx, collection, key); err != nil {
			return err
		}
	}
	return makeFirst(ctx, s, collection, key, dicomBowelAnalyser(bowel.Options{}, false, &dicomBowelKnown{}))
}

func (s *Server) measureAppendix(ctx context.Context, collection, key string, options appendix.Options) (*dicomAnalysed[appendix.Appendix], dicomAppendixKnown, error) {
	known := dicomAppendixKnown{}
	if err := s.bowelFirst(ctx, collection, key); err != nil {
		return nil, known, err
	}
	a, err := analyseDicom(ctx, s, collection, key, dicomAppendixAnalyser(options, &known), false)
	return a, known, err
}

func (s *Server) dicomAppendix(ctx context.Context, q *dicomAppendixRequest) (*dicomAppendixAnswer, error) {
	a, known, err := s.measureAppendix(ctx, q.Collection, q.Key, q.Options)
	if err != nil {
		return nil, err
	}
	return &dicomAppendixAnswer{q.Collection, q.Key, a.date(), a.result, known, dicomAnalysisDisclaimer}, nil
}

func (s *Server) dicomAppendixCompare(ctx context.Context, q *dicomAppendixCompareRequest) (*dicomAppendixComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[appendix.Appendix], error) {
		a, _, err := s.measureAppendix(ctx, q.Collection, key, q.Options)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	pair, _, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	return &dicomAppendixComparison{pair, appendix.Compare(before.result, after.result), dicomAnalysisDisclaimer}, nil
}
