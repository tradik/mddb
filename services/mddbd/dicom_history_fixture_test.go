package main

import (
	"context"
	"net/http"
	"testing"

	json "mddb/internal/jsonx"
)

var hisFirstStudy = "dicom/" + revFirst

// hisFactors are the inputs of a clinician that make the calculation complete.
const hisFactors = `"priorResidual":{"value":0.4,"low":0.2,"high":0.6},"priorCleared":{"value":0.5},"priorUntouched":{"value":0.1},` +
	`"fragmentStays":{"low":0.7,"high":0.9,"value":0.8},"newAtPlace":{"value":0.3},"calcificationStays":{"value":0.9}`

// hisServer is expServer with a study document for the first date too.
func hisServer(t *testing.T) (*Server, *dicomReviewAnswer) {
	t.Helper()
	s, _, answer := expServer(t)
	addTestDoc(t, s, "docs", hisFirstStudy, dicomDocumentLang, "A study.", map[string][]string{
		metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyUID: {"2.25.6"}, dicomMetaStudyDate: {revFirst}, dicomMetaModality: {"CT"},
	})
	return s, answer
}

func hisJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func hisPost[T any](t *testing.T, s *Server, path, fields string, status int) T {
	t.Helper()
	return mskDecode[T](t, mskCall(t, s, "/v1/dicom/"+path, "application/json", `{"collection":"docs",`+fields+`}`), status)
}

func hisGet[T any](t *testing.T, s *Server, path, query string, status int) T {
	t.Helper()
	w := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/"+path+"?collection=docs&"+query, nil, nil)
	return mskDecode[T](t, w, status)
}

func hisEvent(t *testing.T, s *Server, fields string) dicomEvent {
	t.Helper()
	return hisPost[dicomEvent](t, s, "events/add", `"subjectId":"S1",`+fields, http.StatusCreated)
}

// hisFocus names the stone that both dates show.
func hisFocus(t *testing.T, a *dicomReviewAnswer) string {
	t.Helper()
	for _, h := range a.FocusHistory {
		if h.Dates[0].Focus != nil && h.Dates[1].Focus != nil {
			return `"subjectId":"S1","focus":{"mask":"` + a.Mask.Key + `","centre":` + hisJSON(h.Dates[1].Focus.Centre) + `}`
		}
	}
	t.Fatal("no focus is seen at both dates")
	return ""
}

// outputHistory adds to the phantoms of outputOrgans what clinicians enter about
// their first subject.
func outputHistory(t *testing.T, s *Server) func() {
	t.Helper()
	undo := outputOrgans(t, s)
	if events, err := s.eventsOf("docs", "S1"); err != nil || len(events) > 0 {
		return undo
	}
	ctx := context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
	outputStudy(t, s, "2024-07-10", "S1")
	value, low := 88.4, 60.0
	for _, f := range []dicomEventFields{
		{Date: "2025-02", Kind: "shockWave", Side: "left", ClearedConfirmedByImaging: "unknown"},
		{Date: "2024-03-01", Kind: "ureteroscopy", Organ: "gallbladder"},
		{Date: "2025-03-01", Kind: "laboratory", Organ: "kidney", Test: "creatinine", Value: &value, Unit: "µmol/L", Note: "seen by Dr Who",
			Finding: serKey + "/masks/left-kidney-focus-1"},
		{Date: "2025-03-02", Kind: "result", Study: expStudy, Finding: outputKidney + "-focus-1", Examination: "blood", Conclusion: "seen by Dr Who", Items: []dicomResultItem{
			{Name: "creatinine", Value: &value, Unit: "µmol/L", Low: &low, High: &value, Flag: "normal"}, {Name: "Dr Who", Text: "Dr Who", RangeText: "Dr Who"}}},
	} {
		made, err := s.dicomEventAdd(ctx, &dicomEventAddRequest{Collection: "docs", SubjectID: "S1", dicomEventFields: f})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.dicomAttachmentAdd(ctx, &dicomAttachmentAddRequest{Collection: "docs", Event: made.Key, Name: "of Dr Who.pdf", kind: dicomTypePDF, data: []byte(attPDF)}); err != nil {
			t.Fatal(err)
		}
		note := &dicomEventAddRequest{Collection: "docs", SubjectID: "S1", dicomEventFields: dicomEventFields{Date: "2025-04", Kind: "note", Event: made.Key, Organ: "leftKidney", Note: "seen by Dr Who"}}
		if _, err := s.dicomEventAdd(ctx, note); err != nil {
			t.Fatal(err)
		}
	}
	outputFacts(t, s, "S1", facAll)
	addTestDoc(t, s, "docs", regLater+"/findings/conclusion", dicomDocumentLang, "x", map[string][]string{
		metaKind: {dicomKindFinding}, metaParent: {regLater}, dicomMetaSubjectID: {"S1"}, dicomMetaReviewStatus: {"written"},
	})
	m := dicomMeta{dicomMetaApprovedBy: {"alice"}, dicomMetaApprovedAt: {"1760000000"}, dicomMetaTextLanguage: {"en"}}
	if _, err := s.putExplanation(ctx, "docs", expStudy, expStudy+"/explanations/1/approved", dicomExplanationApproved, m, "x"); err != nil {
		t.Fatal(err)
	}
	ask := &dicomHypothesesRequest{}
	if err := json.Unmarshal([]byte(`{"collection":"docs","subjectId":"S1","store":true,"focus":{"mask":"`+outputKidney+`-focus-1"},"settings":{"factors":{`+
		hisFactors+`,"fragmentRemains":{"value":0.7}}}}`), ask); err != nil || ask.validate() != nil {
		t.Fatal(err)
	}
	if _, err := s.dicomHypotheses(ctx, ask); err != nil {
		t.Fatal(err)
	}
	return undo
}

// outputFacts enters facts, and changes one of them.
func outputFacts(t *testing.T, s *Server, subject, facts string) {
	t.Helper()
	ctx := context.WithValue(t.Context(), authContextKey, &JWTClaims{Username: "alice"})
	for _, last := range []string{"", `,{"fact":"diabetes","answer":"no"}`, `,{"fact":"diabetes","answer":"yes","year":2020}`} {
		ask := &dicomFactsSetRequest{}
		if err := json.Unmarshal([]byte(`{"collection":"docs","subjectId":"`+subject+`","facts":[`+facts+last+`]}`), ask); err != nil || ask.validate() != nil {
			t.Fatal(err)
		}
		if _, err := s.dicomFactsSet(ctx, ask); err != nil {
			t.Fatal(err)
		}
	}
}

// outputTrunkFacts adds facts that differ from what the files state.
func outputTrunkFacts(t *testing.T, s *Server) func() {
	t.Helper()
	undo := outputTrunk(t, s)
	outputFacts(t, s, "S7", `{"fact":"patientHeightM","date":"2024-02-01","value":1.71},{"fact":"patientWeightKg","date":"2025-01-02","value":77.5}`)
	return undo
}

// outputOld is a series of a subject whose weight was only taken years from it.
const outputOld = "dicom/78/1"

func outputOldWeight(t *testing.T, s *Server) func() {
	t.Helper()
	undo := outputTrunk(t, s)
	if _, err := s.loadDocByRef("docs", outputOld, dicomDocumentLang); err == nil {
		return undo
	}
	drawnTrunk{fat: 15, plain: true}.store(t, s, outputOld, "2022-01-05", "S9")
	trunkStudy(t, s, outputOld, "2022-01-05", "S9", "")
	trunkStudy(t, s, "dicom/79/1", "2023-01-05", "S9", "90")
	outputFacts(t, s, "S9", `{"fact":"patientWeightKg","date":"2020-01-02","value":77.5}`)
	return undo
}

// outputPlaces has a decision about a place in the abdominal wall.
func outputPlaces(t *testing.T, s *Server) func() {
	t.Helper()
	undoTrunk, undoResults := outputTrunk(t, s), fullResults(t, drawnTrunk{fat: 15}.series().header.Cols)
	decidedPlace(t, s)
	if _, err := s.dicomWall(t.Context(), &dicomWallRequest{dicomAnalysisTarget: dicomAnalysisTarget{"docs", trunkAfter}}); err != nil {
		t.Fatal(err)
	}
	return func() { undoResults(); undoTrunk() }
}

func outputHistoryCases() map[string][]outputCase {
	of := func(name string, args map[string]any) outputCase {
		args["collection"] = "docs"
		return outputCase{name: name, args: args, prepare: outputHistory, slow: true}
	}
	focus := map[string]any{"mask": outputKidney + "-focus-1"}
	var factors map[string]any
	_ = json.Unmarshal([]byte("{"+hisFactors+`,"fragmentRemains":{"value":0.7}}`), &factors)
	return map[string][]outputCase{
		"dicom_history": {of("all", map[string]any{"subjectId": "S1", "deidentify": false}), of("without identification", map[string]any{"subjectId": "S1"}),
			of("cut off", map[string]any{"subjectId": "of " + outputLiver}),
			{name: "analyses", args: map[string]any{"collection": "docs", "subjectId": "S7"}, prepare: outputTrunkFacts, slow: true},
			{name: "decisions about places", args: map[string]any{"collection": "docs", "subjectId": "S7", "deidentify": false}, prepare: outputPlaces, slow: true},
			{name: "an old weight", args: map[string]any{"collection": "docs", "subjectId": "S9"}, prepare: outputOldWeight, slow: true}},
		"dicom_body": {{name: "an old weight", args: map[string]any{"collection": "docs", "key": outputOld}, prepare: outputOldWeight, slow: true}},
		"dicom_hypotheses": {
			of("calculated", map[string]any{"subjectId": "S1", "focus": focus, "text": true, "deidentify": false, "settings": map[string]any{"factors": factors}}),
			of("needs input", map[string]any{"subjectId": "S1", "focus": focus}),
		},
		"dicom_report": {of("calculation", map[string]any{"study": expStudy, "deidentify": false}),
			{name: "facts", args: map[string]any{"collection": "docs", "study": "dicom/72", "deidentify": false}, prepare: outputTrunkFacts, slow: true},
			{name: "an old weight", args: map[string]any{"collection": "docs", "study": "dicom/78", "deidentify": false}, prepare: outputOldWeight, slow: true}},
	}
}

func cancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}
