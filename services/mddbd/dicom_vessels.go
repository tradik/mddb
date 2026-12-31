package main

import (
	"context"
	"net/http"

	"mddb/internal/vessels"
)

// POST /v1/dicom/vessels and /v1/dicom/vessels/compare: the branches of the
// aorta, the vena cava with its branches and the portal system in a CT series
// (package vessels).

type dicomVesselsRequest struct {
	dicomAnalysisTarget

	Options vessels.Options `json:"options,omitzero"`
	// StoreMasks stores the lumen of each system, the vena cava, the calcium and
	// every place to review as masks of the series.
	StoreMasks bool `json:"storeMasks,omitempty"`
}

func (*dicomVesselsRequest) action() string { return dicomAnalysisVessels }

type dicomVesselsAnswer struct {
	Collection string           `json:"collection"`
	Key        string           `json:"key"`
	StudyDate  string           `json:"studyDate"`
	Vessels    *vessels.Vessels `json:"vessels"`
	dicomVesselsKnown
	// Masks are the stored ones, absent without storeMasks.
	Masks      *dicomVesselsMasks `json:"masks,omitempty"`
	Disclaimer string             `json:"disclaimer"`
}

// dicomVesselsKnown says what was known about the series before.
type dicomVesselsKnown struct {
	// OrgansUsed are the kidneys, the liver and the spleen with a mask. They give
	// branches their names.
	OrgansUsed []string `json:"organsUsed"`
	SpineUsed  bool     `json:"spineUsed"`
}

// dicomVesselsMasks are keys. One of nothing is absent.
type dicomVesselsMasks struct {
	Arterial string `json:"arterial,omitempty"`
	Venous   string `json:"venous,omitempty"`
	Portal   string `json:"portal,omitempty"`
	VenaCava string `json:"venaCava,omitempty"`
	Calcium  string `json:"calcium,omitempty"`
	// Places are those in placesToReview, by their number counted from 0.
	Places []dicomWallMask `json:"places"`
}

type dicomVesselsCompareRequest struct {
	dicomAnalysisPair

	Options vessels.Options `json:"options,omitzero"`
	// CompareOptions.IntervalDays is always taken from the dates of the studies.
	CompareOptions vessels.CompareOptions `json:"compareOptions,omitzero"`
}

func (*dicomVesselsCompareRequest) action() string { return dicomAnalysisVessels + ".compare" }

type dicomVesselsComparison struct {
	dicomPairAnswer

	Comparison *vessels.Comparison `json:"comparison"`
	Disclaimer string              `json:"disclaimer"`
}

// The spine of each series may have to be measured first.
const dicomVesselsAnalyses = 2

func (s *Server) handleDicomVessels(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, dicomVesselsAnalyses, s.dicomVessels)
}

func (s *Server) handleDicomVesselsCompare(w http.ResponseWriter, r *http.Request) {
	serveAnalysis(s, w, r, 2*dicomVesselsAnalyses, s.dicomVesselsCompare)
}

// measureVessels measures the spine first, which gives the aorta its levels.
func (s *Server) measureVessels(ctx context.Context, collection, key string, options vessels.Options, store bool) (*dicomAnalysed[vessels.Vessels], dicomVesselsKnown, error) {
	known := dicomVesselsKnown{OrgansUsed: []string{}}
	if err := s.mayStoreParts(ctx, collection, store); err != nil {
		return nil, known, err
	}
	if err := s.spineFirst(ctx, collection, key); err != nil {
		return nil, known, err
	}
	a, err := analyseDicom(ctx, s, collection, key, dicomVesselsAnalyser(options, &known), store)
	if err == nil && store {
		err = s.dropOldParts(collection, key, dicomMaskOfVessels, a.masks)
	}
	return a, known, err
}

func (s *Server) dicomVessels(ctx context.Context, q *dicomVesselsRequest) (*dicomVesselsAnswer, error) {
	a, known, err := s.measureVessels(ctx, q.Collection, q.Key, q.Options, q.StoreMasks)
	if err != nil {
		return nil, err
	}
	answer := &dicomVesselsAnswer{
		Collection: q.Collection, Key: q.Key, StudyDate: a.date(), Vessels: a.result, dicomVesselsKnown: known, Disclaimer: dicomAnalysisDisclaimer,
	}
	if q.StoreMasks {
		answer.Masks = vesselsMaskKeys(q.Key, a)
	}
	return answer, nil
}

func vesselsMaskKeys(seriesKey string, a *dicomAnalysed[vessels.Vessels]) *dicomVesselsMasks {
	key := storedPartKeys(seriesKey, a.masks)
	out := &dicomVesselsMasks{
		key(vesselsPart(vessels.Arterial)), key(vesselsPart(vessels.Venous)), key(vesselsPart(vessels.Portal)),
		key(vesselsPart(vesselsCava)), key(vesselsPart(vesselsCalcium)), []dicomWallMask{},
	}
	for i := range a.result.PlacesToReview {
		if at := key(vesselsPlacePart(i)); at != "" {
			out.Places = append(out.Places, dicomWallMask{i, at})
		}
	}
	return out
}

func (s *Server) dicomVesselsCompare(ctx context.Context, q *dicomVesselsCompareRequest) (*dicomVesselsComparison, error) {
	before, after, err := analysePair(&q.dicomAnalysisPair, func(key string) (*dicomAnalysed[vessels.Vessels], error) {
		a, _, err := s.measureVessels(ctx, q.Collection, key, q.Options, false)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	pair, days, err := comparedPair(&q.dicomAnalysisPair, before, after)
	if err != nil {
		return nil, err
	}
	q.CompareOptions.IntervalDays = float64(derefInt(days, 0))
	comparison, err := vessels.Compare(before.result, after.result, q.CompareOptions)
	if err != nil {
		return nil, dicomAnalysisError(err)
	}
	return &dicomVesselsComparison{pair, comparison, dicomAnalysisDisclaimer}, nil
}
