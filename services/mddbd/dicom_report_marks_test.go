package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp"
	"mddb/internal/segment"
	"mddb/internal/wall"
)

// decide stores what a clinician decided about a place of a result, with the key the
// viewer gives it.
func decide(t *testing.T, s *Server, series, analysis string, place dicomMarkPlace, status string) string {
	t.Helper()
	c := place.centre
	key := series + "/findings/" + analysis + "-" + keyPart(place.name+" of the test") + centrePlace(dicomSeed{int(c.Slice + 0.5), int(c.Row + 0.5), int(c.Column + 0.5)})
	addTestDoc(t, s, "docs", key, dicomDocumentLang, "note", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {series}, dicomMetaReviewStatus: {status}})
	return key
}

// decidedPlace lets alice decide about a place of fullWall. Only the write of a
// known user gives a decision its author.
func decidedPlace(t *testing.T, s *Server) {
	t.Helper()
	place := dicomMarkPlaces[dicomAnalysisWall](fullWall(true))[0]
	c := place.centre
	at := centrePlace(dicomSeed{int(c.Slice + 0.5), int(c.Row + 0.5), int(c.Column + 0.5)})
	decPut(t, s, "alice", "/v1/add", trunkAfter+"/findings/"+dicomAnalysisWall+"-"+keyPart(place.name)+at, "confirmed", "")
}

func TestReportReadsDecisionsAboutPlaces(t *testing.T) {
	s := bellyServer(t)
	defer fullResults(t, drawnBelly{drawnTrunk: drawnTrunk{fat: 40}}.series().header.Cols)()
	report := func(more string) dicomReport {
		t.Helper()
		return mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/82&measureMissing=true"+more, nil, nil), http.StatusOK)
	}
	r := report("")
	if r.Wall == nil || r.Bowel == nil || r.Wall.Decisions != nil {
		t.Fatalf("%+v", r)
	}
	walls, bowels := dicomMarkPlaces[dicomAnalysisWall], dicomMarkPlaces[dicomAnalysisBowel]
	d, err := s.openDicomSeries(t.Context(), "docs", bellyAfter)
	if err != nil {
		t.Fatal(err)
	}
	measured := func(kind string) any { result, _ := s.latestAnalysis("docs", d, kind); return result }
	first := walls(measured(dicomAnalysisWall))[0]
	key := decide(t, s, bellyAfter, dicomAnalysisWall, first, "confirmed")
	gone := first
	gone.centre.Slice += 40
	decide(t, s, bellyAfter, dicomAnalysisWall, gone, "confirmed")
	decide(t, s, bellyAfter, dicomAnalysisBowel, bowels(measured(dicomAnalysisBowel))[0], "rejected")
	decide(t, s, bellyAfter, "area", first, "confirmed") // of a review: not about this place
	open := first
	open.centre.Slice += 80
	decide(t, s, bellyAfter, dicomAnalysisWall, open, "candidate") // nothing is decided yet
	if d, err = s.openDicomSeries(t.Context(), "docs", bellyBefore); err != nil {
		t.Fatal(err)
	}
	decide(t, s, bellyBefore, dicomAnalysisWall, walls(measured(dicomAnalysisWall))[0], "rejected")

	r = report("&deidentify=false")
	if got := r.Wall.Decisions; len(got) != 1 || got[0].Status != "confirmed" || got[0].DecisionKey != key || got[0].DecidedAt == "" || strings.HasPrefix(got[0].Place, "To review") || got[0].Place == "" {
		t.Errorf("%+v", got)
	}
	if got := r.Bowel.Decisions; len(got) != 1 || got[0].Status != "rejected" {
		t.Errorf("%+v", got)
	}
	notes := strings.Join(r.Wall.Notes, "\n")
	wants(t, notes, "Confirmed by a clinician on ", "but no longer listed at that place")
	if n := strings.Count(notes, "Confirmed by a clinician on "); n != 2 || !strings.Contains(notes, dicomToReview) {
		t.Errorf("%d confirmed in %s", n, notes)
	}
	dates := r.Wall.OverTime.Dates
	if len(dates) != 2 || !strings.HasPrefix(dates[0].ToReview[0], "Rejected by a clinician on ") || !strings.HasPrefix(dates[1].ToReview[0], "Confirmed by a clinician on ") ||
		strings.Contains(dates[0].ToReview[1], "clinician") {
		t.Errorf("%+v", dates)
	}

	r = report("&deidentify=true")
	if got := r.Wall.Decisions; len(got) != 1 || got[0].DecisionKey != "" || got[0].DecidedAt != "" || got[0].DecidedBy != "" || got[0].Status != "confirmed" {
		t.Errorf("without identifiers: %+v", got)
	}

	cmpBreakDoc(t, s, key, dicomDocumentLang)
	study, err := s.loadDocByRef("docs", "dicom/82", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.addAnalyses(t.Context(), "docs", &dicomReport{}, study, nil); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("a decision that cannot be read: %v", err)
	}
}

// The key is the one the viewer gives a decision about a part of the midline.
func TestMarksOfTheMidline(t *testing.T) {
	d := &dicomDecisions{list: []*dicomDecision{{key: "a/findings/wall-midlineseparation-midlineaboveumbilicus-l3-33-20-31", confirmed: true}}}
	if got := d.marks(dicomAnalysisWall, "a", fullWall(false)); len(got) != 3 || got[0] != nil || got[1] != nil || got[2] == nil {
		t.Errorf("%+v", got)
	}
}

func TestMarksOfOtherAnalyses(t *testing.T) {
	d := &dicomDecisions{}
	if got := d.marks(dicomAnalysisBody, "a", &bodycomp.Body{}); got != nil {
		t.Errorf("%+v", got)
	}
	if got := d.marks(dicomAnalysisWall, "a", nil); got != nil {
		t.Errorf("%+v", got)
	}
	if got := d.marks(dicomAnalysisVessels, "a", fullVessels(true)); len(got) == 0 || slices.ContainsFunc(got, func(d *dicomDecision) bool { return d != nil }) {
		t.Errorf("%+v", got)
	}
	r := &dicomReport{Wall: &dicomReportSection{Decisions: []dicomMarkDecision{{Place: "a", DecidedBy: "alice"}}}}
	if r.withoutPerson(); r.Wall.Decisions[0].DecidedBy != "" {
		t.Error("the user name is left")
	}
	s := bellyServer(t)
	closeStorage(t, s, "docs")
	if _, err := s.markDecisions("docs", []dicomAnalysedStudy{{from: map[string]string{dicomAnalysisWall: bellyAfter}}}); err == nil {
		t.Error("decisions of a closed database")
	}
}

// A slice that holds no whole contour stays without a number at reduced resolution.
func TestReducedContourKeepsItsSlices(t *testing.T) {
	w := &wall.Wall{Contour: []wall.Ring{{Slice: new(3)}, {}}}
	(&dicomAnalysisInput{reduce: segment.Reduce{InPlane: 1, Slices: 2}}).restore(w)
	if got := w.Contour; got[0].Slice == nil || *got[0].Slice != 7 || got[1].Slice != nil {
		t.Errorf("%+v", got)
	}
}
