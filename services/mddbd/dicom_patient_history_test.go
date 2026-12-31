package main

import (
	"net/http"
	"slices"
	"testing"
)

// hisOne is the entry of a type and number, or fails.
func hisOne(t *testing.T, h *dicomPatientHistory, ref string) *dicomHistoryEntry {
	t.Helper()
	at := slices.IndexFunc(h.Entries, func(e dicomHistoryEntry) bool { return e.Ref == ref })
	if at < 0 {
		t.Fatalf("no entry %s in %s", ref, hisJSON(h.Entries))
	}
	return &h.Entries[at]
}

// hisFull has one of everything a history can show.
func hisFull(t *testing.T) (*Server, *dicomReviewAnswer) {
	t.Helper()
	s, a := hisServer(t)
	mask := revExtract(t, s, regLater, a.Mask.Key, &a.DenseFoci[0], "")
	hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave","side":"left","note":"NOTE by Dr Who","finding":"`+mask.Key+`"`)
	hisEvent(t, s, `"date":"2025-05","kind":"laboratory","test":"creatinine","value":88.4,"unit":"µmol/L"`)
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	expDecide(t, s, "focus-left-kidney-1-1-1", "rejected")
	expDecide(t, s, "density-liver", "relevant")
	expDecide(t, s, "conclusion-left-kidney", "written")
	expDecide(t, s, "something", "confirmed")
	m := dicomMeta{dicomMetaApprovedBy: {"alice"}, dicomMetaApprovedAt: {"1760000000"}, dicomMetaTextLanguage: {"en"}}
	for key, status := range map[string]string{"/explanations/1": dicomExplanationDraft, "/explanations/1/approved": dicomExplanationApproved} {
		if _, err := s.putExplanation(t.Context(), "docs", expStudy, expStudy+key, status, m, "x"); err != nil {
			t.Fatal(err)
		}
	}
	hisPost[dicomHypothesesResponse](t, s, "hypotheses", hisFocus(t, a)+`,"store":true`+hisSettings(hisFactors+hisRemains), http.StatusOK)
	return s, a
}

func TestDicomHistoryShowsEverythingInOrder(t *testing.T) {
	s, _ := hisFull(t)
	h := hisGet[*dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)
	days := -1
	for i, e := range h.Entries {
		if e.DaysFromFirst == nil || *e.DaysFromFirst < days || i > 0 && *e.DaysSincePrevious != *e.DaysFromFirst-days {
			t.Errorf("entry %d: %s", i, hisJSON(e))
		}
		days = *e.DaysFromFirst
	}
	if h.StudiesTotal != 2 || h.Disclaimer != dicomHistoryDisclaimer || len(h.Entries) != 10 {
		t.Errorf("%s", hisJSON(h))
	}
	study := hisOne(t, h, "study1")
	if study.Date != revFirst || study.Study.Modality != "CT" || len(study.Study.Series) != 1 || study.Study.Series[0].Analyses[0].State != dicomStateNotAnalysed {
		t.Errorf("%s", hisJSON(study))
	}
	if e := hisOne(t, h, "event1"); e.Event.FindingRef != "finding1" || e.Event.Note != "NOTE by Dr Who" || e.Event.CreatedBy != "alice" || *e.DaysFromFirst != 50 {
		t.Errorf("%s", hisJSON(e))
	}
	if e := hisOne(t, h, "event2"); e.Date != "2025-05" || e.DatePrecision != dicomPrecisionMonth || *e.DaysFromFirst != 111 || *e.Event.Value != 88.4 {
		t.Errorf("%s", hisJSON(e))
	}
	if e := hisOne(t, h, "explanation1"); e.Explanation.ApprovedBy != "alice" || e.Explanation.StudyRef != "study2" || e.Date != "2025-10-09" {
		t.Errorf("%s", hisJSON(e))
	}
	if e := hisOne(t, h, "conclusion1"); e.Conclusion.StudyRef != "study2" {
		t.Errorf("%s", hisJSON(e))
	}
	if e := hisOne(t, h, "calculation1"); e.Calculation.FindingRef != "finding1" || len(e.Calculation.Explanations) != 3 || e.Calculation.Statement == "" {
		t.Errorf("%s", hisJSON(e))
	}
	if len(h.Organs) != 1 || h.Organs[0].Organ != "leftKidney" || h.Organs[0].Dates[1].State != dicomStateMeasured || *h.Organs[0].Dates[1].VolumeMl < 100 {
		t.Errorf("%s", hisJSON(h.Organs))
	}
	if len(h.Findings) != 4 {
		t.Fatalf("%s", hisJSON(h.Findings))
	}
	stone := h.Findings[0]
	if stone.Dates[0].State != dicomClassDetected || stone.Dates[1].State != dicomClassDetected || len(stone.MaskKeys) != 1 || len(stone.DecisionRefs) != 1 || stone.Position == nil {
		t.Errorf("%s", hisJSON(stone))
	}
	if other := h.Findings[1]; other.Dates[0].State != "notRaised" || other.Dates[0].PeakHu == nil || other.Dates[0].MaxDiameterMm != nil {
		t.Errorf("%s", hisJSON(other))
	}
	if h.Findings[2].Kind != "liverDensity" || h.Findings[3].Kind != "denseFocus" || h.Findings[3].Dates[1].State != dicomStateNotAnalysed {
		t.Errorf("%s", hisJSON(h.Findings))
	}
	if d := hisOne(t, h, stone.DecisionRefs[0]); d.Decision.Status != "confirmed" || d.Decision.StudyRef != "study2" {
		t.Errorf("%s", hisJSON(d))
	}
}

// The de-identified history, over REST and by default over MCP, has nothing that
// says who the patient is.
func TestDicomHistoryWithoutIdentification(t *testing.T) {
	s, _ := hisFull(t)
	h := hisGet[*dicomPatientHistory](t, s, "history", "subjectId=S1&deidentify=true", http.StatusOK)
	noneOf(t, "REST", hisJSON(h), expSecrets...)
	if !h.Deidentified || len(h.Entries) != 10 || *hisOne(t, h, "event1").DaysFromFirst != 50 || hisOne(t, h, "event1").Event.Kind != "shockWave" {
		t.Errorf("%s", hisJSON(h))
	}
	user := &JWTClaims{Username: "alice"}
	call := func(tool string, args map[string]any) string {
		args["collection"], args["subjectId"] = "docs", "S1"
		return hisJSON(mcpCallAs(s, user, tool, args)["result"])
	}
	allOf(t, "dicom_history", call("dicom_history", map[string]any{}), "shockWave", "finding1", dicomHistoryDisclaimer)
	noneOf(t, "dicom_history", call("dicom_history", map[string]any{}), expSecrets...)
	full := call("dicom_history", map[string]any{"deidentify": false})
	allOf(t, "with dates", full, revFirst)
	noneOf(t, "with dates", full, "NOTE", "Dr Who", "alice")
	focus := map[string]any{"mask": regLater + "/masks/left-kidney", "centre": hisCentre(h)}
	noneOf(t, "dicom_hypotheses", call("dicom_hypotheses", map[string]any{"focus": focus, "text": true}), expSecrets...)
	noneOf(t, "with dates", call("dicom_hypotheses", map[string]any{"focus": focus, "deidentify": false}), "NOTE", "Dr Who", "alice")
	if text := call("dicom_hypotheses", map[string]any{"focus": map[string]any{"mask": "none"}}); len(text) > 600 {
		t.Errorf("%s", text)
	}
	stored := func() int { list, _ := s.hypothesesOf("docs", "S1"); return len(list) }
	before := stored()
	call("dicom_hypotheses", map[string]any{"focus": focus, "store": true})
	if stored() != before {
		t.Error("a tool stored a calculation")
	}
	s.Dicom.McpIdentifiers = true
	allowed := call("dicom_history", map[string]any{"deidentify": false})
	allOf(t, "allowed", allowed, "alice")
	noneOf(t, "typed text", allowed, "NOTE", "Dr Who")
}

func hisCentre(h *dicomPatientHistory) map[string]any {
	c := h.Findings[0].Dates[1].Centre
	return map[string]any{"slice": c.Slice, "row": c.Row, "column": c.Column}
}

// Without a kept review only what is stored is shown, and nothing is measured.
func TestDicomHistoryMeasuresNothing(t *testing.T) {
	s, a := hisServer(t)
	revExtract(t, s, regLater, a.Mask.Key, &a.DenseFoci[0], "")
	dicomAnalyses.forget("")
	h := hisGet[*dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)
	if len(dicomAnalyses.kept) != 0 || len(h.Findings) != 1 || h.Findings[0].Organ != "leftKidney" ||
		h.Findings[0].Dates[0].State != dicomStateNotAnalysed || h.Findings[0].Dates[1].State != dicomClassDetected {
		t.Errorf("%s", hisJSON(h.Findings))
	}
	// The images were replaced, and the outline of the organ is gone.
	for _, mask := range []string{a.Mask.Key + "-focus-1", serKey + "/masks/left-kidney"} {
		doc, err := s.loadDocByRef("docs", mask, dicomDocumentLang)
		if err != nil {
			t.Fatal(err)
		}
		doc.Meta[dicomMetaSeriesDigest] = []string{"old"}
		addTestDoc(t, s, "docs", mask, dicomDocumentLang, doc.ContentMD, doc.Meta)
	}
	if err := s.deleteDocumentInternal("docs", a.Mask.Key, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	h = hisGet[*dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)
	if h.Findings[0].Dates[1].State != dicomStateStale || h.Findings[0].Organ != "" || h.Organs[0].Dates[0].State != dicomStateStale || h.Organs[0].Dates[1].State != dicomStateNotAnalysed {
		t.Errorf("%s", hisJSON(h))
	}
}

// A date the timeline leaves out has no place in the history of a focus.
func TestDicomHistoryOfAFocusBeyondTheStudies(t *testing.T) {
	b := &dicomHistoryBuilder{timeline: &dicomTimelineResponse{}, out: &dicomPatientHistory{}, studyOf: map[string]int{}}
	b.addHistory("leftKidney", &dicomFocusHistory{Dates: []dicomFocusAtDate{{SeriesKey: "gone"}}})
	if len(b.out.Findings) != 1 || len(b.out.Findings[0].Dates) != 0 || b.refOf("gone") != "" {
		t.Errorf("%s", hisJSON(b.out))
	}
}

func TestDicomHistoryShowsKeptAnalyses(t *testing.T) {
	defer fullTissue(0)()
	s := trunkServer(t)
	for _, kind := range []string{"spine", "aorta", "body", "wall", "bowel", "vessels", "appendix", "entheses"} {
		anaCall(t, s, kind, `"key":"`+trunkBefore+`"`)
	}
	h := hisGet[*dicomPatientHistory](t, s, "history", "subjectId=S7", http.StatusOK)
	for i, want := range []string{dicomStateMeasured, dicomStateNotAnalysed} {
		for _, a := range h.Entries[i].Study.Series[0].Analyses {
			if a.State != want || (len(a.Measures) > 0) != (want == dicomStateMeasured) {
				t.Errorf("%d: %s", i, hisJSON(a))
			}
		}
	}
	// A series without images has none.
	b := &dicomHistoryBuilder{s: s, collection: "docs"}
	if got := b.analyses(t.Context(), "dicom/none"); got[0].State != dicomStateNotAnalysed {
		t.Errorf("%+v", got)
	}
}

func TestDicomHistoryOfABrokenStore(t *testing.T) {
	s, a := hisServer(t)
	hisGet[map[string]any](t, s, "history", "subjectId=S9", http.StatusNotFound)
	hisGet[map[string]any](t, s, "history", "", http.StatusBadRequest)
	hisGet[map[string]any](t, s, "history", "subjectId=S1&deidentify=perhaps", http.StatusBadRequest)
	event := hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave"`)
	stored := hisPost[dicomHypothesesResponse](t, s, "hypotheses", hisFocus(t, a)+`,"store":true`, http.StatusOK).Stored
	evtBreak(t, s, stored.Key)
	hisGet[map[string]any](t, s, "history", "subjectId=S1", http.StatusInternalServerError)
	evtBreak(t, s, event.Key)
	hisGet[map[string]any](t, s, "history", "subjectId=S1", http.StatusInternalServerError)
	if _, err := s.newHistoryBuilder(cancelledContext(t), &dicomHistoryRequest{Collection: "docs", SubjectID: "S1"}, nil); err == nil {
		t.Error("a history for a caller who left")
	}
}

// The report of a study has the latest calculation about each focus, and the text
// for the patient is made without it.
func TestDicomReportShowsStoredHypotheses(t *testing.T) {
	s, a := hisFull(t)
	last := hisPost[dicomHypothesesResponse](t, s, "hypotheses", hisFocus(t, a)+`,"store":true`+hisSettings(hisFactors+hisRemains), http.StatusOK)
	for _, h := range a.FocusHistory { // one that does not apply
		if h.Dates[0].Focus == nil {
			hisPost[dicomHypothesesResponse](t, s, "hypotheses", `"subjectId":"S1","store":true,"focus":{"mask":"`+a.Mask.Key+`","centre":`+hisJSON(h.Dates[1].Focus.Centre)+`}`, http.StatusOK)
		}
	}
	report := hisGet[*dicomReport](t, s, "report", "study="+expStudy, http.StatusOK)
	if len(report.Hypotheses) != 1 || report.Hypotheses[0].Key != last.Stored.Key || report.Hypotheses[0].CalculatedBy != "alice" ||
		report.Hypotheses[0].Finding != report.Findings.Confirmed[0].ID {
		t.Fatalf("%s", hisJSON(report.Hypotheses))
	}
	apart := hisGet[*dicomReport](t, s, "report", "study="+expStudy+"&deidentify=true", http.StatusOK)
	noneOf(t, "without identification", hisJSON(apart), expSecrets...)
	if len(apart.Hypotheses) != 1 || apart.Hypotheses[0].Result.Statement != last.Result.Statement {
		t.Errorf("%s", hisJSON(apart.Hypotheses))
	}
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?format=text&collection=docs&study="+expStudy, nil, nil)
	allOf(t, "the text", rec.Body.String(), "CALCULATION ENTERED BY A CLINICIAN, left kidney", last.Result.Statement)
	if report.forModel(nil, false).Hypotheses != nil || report.focusAt("spleen", dicomSeed{}) != "" {
		t.Error("the language model gets the calculation")
	}
	closeStorage(t, s, "docs")
	if s.addHypotheses("docs", report) == nil {
		t.Error("read from a closed store")
	}
}
