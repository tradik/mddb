package main

import (
	"net/http"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/spine"
)

func TestReportReadsDecisionsAboutSpineAndAorta(t *testing.T) {
	s := trunkServer(t)
	report := func() dicomReport {
		t.Helper()
		return mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72&measureMissing=true&deidentify=false", nil, nil), http.StatusOK)
	}
	report()
	d, err := s.openDicomSeries(t.Context(), "docs", trunkAfter)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for kind, status := range map[string]string{dicomAnalysisSpine: "confirmed", dicomAnalysisAorta: "rejected"} {
		result, _ := s.latestAnalysis("docs", d, kind)
		places := dicomMarkPlaces[kind](result)
		if len(places) < 2 {
			t.Fatalf("%s lists %d places", kind, len(places))
		}
		keys[kind] = decide(t, s, trunkAfter, kind, places[1], status)
	}
	r := report()
	for kind, section := range map[string]*dicomReportSection{dicomAnalysisSpine: r.Spine, dicomAnalysisAorta: r.Aorta} {
		if got := section.Decisions; len(got) != 1 || got[0].DecisionKey != keys[kind] {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}

// Two limits at one place have a decision each, in the order of the marks.
func TestLimitsAtOnePlaceStayApart(t *testing.T) {
	at := spine.Place{}
	at.Voxel.Slice, at.Voxel.Row, at.Voxel.Column = 10.5, 20.4, 30
	sp := &spine.Spine{LevelsToReview: []spine.Review{
		{Kind: spine.KindDisc, Label: "L4/L5", Measurement: spine.MeasureDiscHeight, Centre: at}, {Kind: spine.KindDisc, Label: "L4/L5", Measurement: spine.MeasureGas, Centre: at},
	}}
	a := &aorta.Aorta{PlacesToReview: []aorta.Review{
		{Kind: aorta.KindDiameter, Measurement: aorta.MeasureDiameter, Centre: at}, {Kind: aorta.KindWidening, Measurement: aorta.MeasureRatio, Centre: at},
	}}
	d := &dicomDecisions{list: []*dicomDecision{
		{key: "a/findings/spine-disc-discgasml-l4-l5-11-20-30", confirmed: true}, {key: "a/findings/aorta-" + keyPart(aorta.KindWidening+" "+aorta.MeasureRatio) + "-aorta-at-l3-11-20-30"},
	}}
	for kind, result := range map[string]any{dicomAnalysisSpine: sp, dicomAnalysisAorta: a} {
		if got := d.marks(kind, "a", result); len(got) != 2 || got[0] != nil || got[1] == nil {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}
