package main

import (
	"net/http"
	"strings"
	"testing"

	"mddb/internal/segment"
)

func TestHistoryAndCardHaveDecisionsAboutPlaces(t *testing.T) {
	s := bellyServer(t)
	defer fullResults(t, drawnBelly{drawnTrunk: drawnTrunk{fat: 40}}.series().header.Cols)()
	if rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/82&measureMissing=true", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", bellyAfter)
	if err != nil {
		t.Fatal(err)
	}
	type want struct{ status, analysis, state, name string }
	wanted := map[string]want{} // by key
	for kind, places := range dicomMarkPlaces {
		result, _ := s.latestAnalysis("docs", d, kind)
		if result == nil || len(places(result)) == 0 {
			continue
		}
		first := places(result)[0]
		wanted[decide(t, s, bellyAfter, kind, first, "confirmed")] = want{"confirmed", kind, "listed", first.name}
	}
	if len(wanted) < 3 {
		t.Fatalf("only %d analyses list places", len(wanted))
	}
	gone := dicomMarkPlace{"possible Dr Who", segment.Point{Slice: 90, Row: 1, Column: 1}}
	wanted[decide(t, s, bellyAfter, dicomAnalysisWall, gone, "rejected")] = want{"rejected", "wall", "notListed", ""}
	// Nobody measured the series of this study again.
	dicomAnalyses.forget("")
	const other = "dicom/83/1"
	drawnBelly{drawnTrunk{fat: 40, plain: true}, 18, 20, 7, true}.store(t, s, other, "2025-06-09")
	wanted[decide(t, s, other, dicomAnalysisBowel, gone, "confirmed")] = want{"confirmed", "bowel", "notAnalysed", ""}

	const subject = "S9"
	card := hisGet[dicomPatientCard](t, s, "card", "subjectId="+subject, http.StatusOK)
	history := hisGet[dicomPatientHistory](t, s, "history", "subjectId="+subject, http.StatusOK)
	for name, list := range map[string][]dicomHistoryEntry{"card": card.Decisions, "history": history.ofType(dicomEntryDecision)} {
		if len(list) != len(wanted) {
			t.Errorf("%s: %d decisions of %d", name, len(list), len(wanted))
		}
		for _, e := range list {
			v := e.Decision
			if got := (want{v.Status, v.Place.Analysis, v.Place.State, v.Place.Name}); got != wanted[v.Key] || v.StudyRef == "" || v.FindingRef != "" || e.Date == "" {
				t.Errorf("%s, %s: %+v, want %+v", name, v.Key, got, wanted[v.Key])
			}
		}
	}
	bare := hisJSON(hisGet[dicomPatientCard](t, s, "card", "deidentify=true&subjectId="+subject, http.StatusOK).Decisions)
	if strings.Contains(bare, "findings/") || strings.Contains(strings.ToLower(bare), "who") || !strings.Contains(bare, `"notListed"`) {
		t.Errorf("without identification: %s", bare)
	}
}
