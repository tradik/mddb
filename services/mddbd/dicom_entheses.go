package main

import (
	"context"
	"net/http"

	"mddb/internal/entheses"
	"mddb/internal/vessels"
)

// POST /v1/dicom/entheses and /v1/dicom/entheses/compare: calcium at the places
// where tendons are attached to the pelvis and the thigh in a CT series, and the
// cross-section of both iliopsoas muscles (package entheses).

const dicomAnalysisEntheses = "entheses"

type dicomEnthesesRequest struct {
	dicomAnalysisTarget

	Options entheses.Options `json:"options,omitzero"`
}

func (*dicomEnthesesRequest) action() string { return dicomAnalysisEntheses }

type dicomEnthesesAnswer struct {
	Collection string             `json:"collection"`
	Key        string             `json:"key"`
	StudyDate  string             `json:"studyDate"`
	Entheses   *entheses.Entheses `json:"entheses"`
	dicomEnthesesKnown
	Disclaimer string `json:"disclaimer"`
}

// dicomEnthesesKnown says what was known about the series before.
type dicomEnthesesKnown struct {
	// VesselsUsed: calcium of the vessels that were followed is told apart.
	VesselsUsed bool `json:"vesselsUsed"`
}

type dicomEnthesesCompareRequest struct {
	dicomAnalysisPair

	Options entheses.Options `json:"options,omitzero"`
}

func (*dicomEnthesesCompareRequest) action() string { return dicomAnalysisEntheses + ".compare" }

type dicomEnthesesComparison struct {
	dicomPairAnswer

	Comparison *entheses.Comparison `json:"comparison"`
	Disclaimer string               `json:"disclaimer"`
}

func (s *Server) handleDicomEntheses(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 1, s.dicomEntheses)
}

func (s *Server) handleDicomEnthesesCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2, s.dicomEnthesesCompare)
}

// analyseEntheses is a variable only so that a test need not draw a large scan.
var analyseEntheses = entheses.Analyse

// dicomEnthesesAnalyser fills in known. A smaller volume would hide small foci, so
// it is not offered.
func dicomEnthesesAnalyser(options entheses.Options, known *dicomEnthesesKnown) dicomAnalyser[entheses.Entheses] {
	var followed []entheses.Vessel
	return dicomAnalyser[entheses.Entheses]{
		kind: dicomAnalysisEntheses, options: options,
		prepare: func(_ context.Context, in *dicomAnalysisInput) error {
			followed = in.useVessels()
			known.VesselsUsed = len(followed) > 0
			return nil
		},
		bytes: func(in *dicomAnalysisInput) int64 { return entheses.Bytes(in.volume) },
		run: func(ctx context.Context, in *dicomAnalysisInput) (*entheses.Entheses, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := analyseEntheses(ctx, entheses.Input{Series: in.volume, Vessels: followed, ContrastAgent: in.contrastAgent()}, o)
			return result, nil, err
		},
	}
}

// useVessels takes the vessels that were followed, when that was done.
func (in *dicomAnalysisInput) useVessels() []entheses.Vessel {
	found, options := in.s.latestAnalysis(in.collection, in.series, dicomAnalysisVessels)
	if found == nil {
		return nil
	}
	in.more = append(in.more, dicomAnalysisVessels, options)
	var out []entheses.Vessel
	for _, system := range found.(*vessels.Vessels).Systems {
		for i := range system.Segments {
			for _, station := range system.Segments[i].Stations {
				out = append(out, entheses.Vessel{Mm: station.Centre.Mm, RadiusMm: station.RadiusMm})
			}
		}
	}
	return out
}

func (s *Server) measureEntheses(ctx context.Context, collection, key string, options entheses.Options) (*dicomAnalysed[entheses.Entheses], dicomEnthesesKnown, error) {
	known := dicomEnthesesKnown{}
	a, err := analyseDicom(ctx, s, collection, key, dicomEnthesesAnalyser(options, &known), false)
	return a, known, err
}

func (s *Server) dicomEntheses(ctx context.Context, q *dicomEnthesesRequest) (*dicomEnthesesAnswer, error) {
	a, known, err := s.measureEntheses(ctx, q.Collection, q.Key, q.Options)
	if err != nil {
		return nil, err
	}
	return &dicomEnthesesAnswer{q.Collection, q.Key, a.date(), a.result, known, dicomAnalysisDisclaimer}, nil
}

func (s *Server) dicomEnthesesCompare(ctx context.Context, q *dicomEnthesesCompareRequest) (*dicomEnthesesComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[entheses.Entheses], error) {
		a, _, err := s.measureEntheses(ctx, q.Collection, key, q.Options)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	pair, _, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	return &dicomEnthesesComparison{pair, entheses.Compare(before.result, after.result), dicomAnalysisDisclaimer}, nil
}
