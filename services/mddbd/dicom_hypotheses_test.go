package main

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/hypotheses"
	"mddb/internal/phantom"
	"mddb/internal/register"
)

const hisRemains = `,"fragmentRemains":{"value":0.7}`

func hisSettings(factors string) string { return `,"settings":{"factors":{` + factors + `}}` }

func TestDicomHypothesesFromScansAndEvents(t *testing.T) {
	s, a := hisServer(t)
	hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave","side":"left","note":"NOTE by Dr Who","clearedConfirmedByImaging":"no"`)
	focus := hisFocus(t, a)
	r := hisPost[dicomHypothesesResponse](t, s, "hypotheses", focus+`,"text":true,"lang":"pl","store":true`+hisSettings(hisFactors+hisRemains), http.StatusOK)
	if r.Result.Status != hypotheses.StatusCalculated || r.Result.Statement != hypotheses.Statement || !strings.Contains(r.Text, hypotheses.Statement) || r.Stored == nil || r.Stored.CreatedBy != "alice" {
		t.Errorf("%+v %+v", r.Result, r.Stored)
	}
	if d := r.Evidence.DisplacementMm; d == nil || d.Value > 1 || d.Uncertainty.Low != 0 || len(d.Uncertainty.Sources) != 4 {
		t.Errorf("%+v", d)
	}
	if len(r.Evidence.Dates) != 2 || r.Evidence.Dates[0].DaysBeforeLast != 181 || r.Evidence.Dates[1].State != dicomClassDetected || !r.Evidence.Events[0].Used {
		t.Errorf("%+v", r.Evidence)
	}
	noneOf(t, "the answer", hisJSON(r), "NOTE")

	open := hisPost[dicomHypothesesResponse](t, s, "hypotheses", focus, http.StatusOK)
	if open.Result.Status != hypotheses.StatusNeedsInput || len(open.Result.Missing) == 0 || open.Stored != nil || open.Text != "" || open.Settings.Factors == nil {
		t.Errorf("%+v", open)
	}
	// The other focus was not there before the treatment.
	for _, h := range a.FocusHistory {
		if h.Dates[0].Focus == nil {
			other := `"subjectId":"S1","focus":{"mask":"` + a.Mask.Key + `","centre":` + hisJSON(h.Dates[1].Focus.Centre) + `}`
			if got := hisPost[dicomHypothesesResponse](t, s, "hypotheses", other, http.StatusOK); got.Result.Status != hypotheses.StatusNotApplicable || len(got.Result.Reasons) == 0 || got.Evidence.DisplacementMm != nil {
				t.Errorf("%+v", got.Result)
			}
		}
	}
	apart := hisPost[dicomHypothesesResponse](t, s, "hypotheses", focus+`,"store":true,"deidentify":true`, http.StatusOK)
	noneOf(t, "without identification", hisJSON(apart), expSecrets...)
	if !apart.Deidentified || apart.Evidence.Events[0].DaysBeforeLast != 131 {
		t.Errorf("%+v", apart)
	}
}

func TestDicomHypothesesOfAStoredFocus(t *testing.T) {
	s, a := hisServer(t)
	mask := revExtract(t, s, regLater, a.Mask.Key, &a.DenseFoci[0], "")
	r := hisPost[dicomHypothesesResponse](t, s, "hypotheses", `"subjectId":"S1","focus":{"mask":"`+mask.Key+`"}`, http.StatusOK)
	if r.Focus.Mask != a.Mask.Key || r.Focus.Centre != a.DenseFoci[0].Centre || r.Focus.Organ != "leftKidney" {
		t.Errorf("%+v", r.Focus)
	}
	if err := s.deleteDocumentInternal("docs", a.Mask.Key, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	hisPost[map[string]any](t, s, "hypotheses", `"subjectId":"S1","focus":{"mask":"`+mask.Key+`"}`, http.StatusNotFound)
}

func TestDicomHypothesesRefusals(t *testing.T) {
	s, a := hisServer(t)
	focus := hisFocus(t, a)
	for _, c := range []struct {
		fields string
		status int
		want   string
	}{
		{`"subjectId":"S1"`, http.StatusBadRequest, "missing focus.mask"},
		{`"focus":{"mask":"m"}`, http.StatusBadRequest, "missing subjectId"},
		{focus + `,"scenario":"none"`, http.StatusBadRequest, "no such scenario"},
		{focus + `,"lang":"` + strings.Repeat("x", 36) + `"`, http.StatusBadRequest, "lang is longer"},
		{`"subjectId":"S1","focus":{"mask":"m","denseMinHu":1}`, http.StatusBadRequest, "denseMinHu must"},
		{`"subjectId":"S1","focus":{"mask":"` + a.Mask.Key + `"}`, http.StatusBadRequest, "missing focus.centre"},
		{`"subjectId":"S1","focus":{"mask":"` + a.Mask.Key + `","centre":{"slice":1,"row":1,"column":1}}`, http.StatusConflict, "no dense focus is followed"},
		{`"subjectId":"S9","focus":{"mask":"m"}`, http.StatusNotFound, "no study of this subject"},
		{`"subjectId":"S1","focus":{"mask":"m"}`, http.StatusNotFound, "no such mask"},
		{`"subjectId":"S2",` + strings.TrimPrefix(focus, `"subjectId":"S1",`), http.StatusConflict, "not of this subject"},
	} {
		if c.want == "not of this subject" {
			outputStudy(t, s, "2020-01-01", "S2")
		}
		refused := hisPost[map[string]any](t, s, "hypotheses", c.fields, c.status)
		if text, _ := refused["error"].(string); !strings.Contains(text, c.want) {
			t.Errorf("%s: %v", c.fields, refused)
		}
	}
	hisEvent(t, s, `"date":"2025","kind":"percutaneous"`)
	if refused := hisPost[map[string]any](t, s, "hypotheses", focus, http.StatusUnprocessableEntity); refused["reason"] != "eventDatePrecision" {
		t.Errorf("%v", refused)
	}
	events, _ := s.eventsOf("docs", "S1")
	hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+events[0].Key+`"`, http.StatusOK)
	hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave"`)
	refused := hisPost[map[string]any](t, s, "hypotheses", focus+hisSettings(`"priorResidual":{"value":2}`), http.StatusBadRequest)
	if refused["reason"] != "settings" {
		t.Errorf("%v", refused)
	}
	none := `"priorResidual":{"value":0},"priorCleared":{"value":1},"priorUntouched":{"value":0},"fragmentStays":{"value":0},"newAtPlace":{"value":0},"calcificationStays":{"value":0},"fragmentRemains":{"value":0}`
	if refused := hisPost[map[string]any](t, s, "hypotheses", focus+hisSettings(none), http.StatusUnprocessableEntity); refused["reason"] != "evidence" {
		t.Errorf("%v", refused)
	}
	s.Mode = ModeRead
	hisPost[dicomHypothesesResponse](t, s, "hypotheses", focus, http.StatusOK)
	hisPost[map[string]any](t, s, "hypotheses", focus+`,"store":true`, http.StatusForbidden)
}

// The followed foci are kept, and used only while masks, pixels and dates are
// the same.
func TestDicomFollowedFociAreKept(t *testing.T) {
	s, a := hisServer(t)
	q := usualReview("docs", regLater, a.Mask.Key)
	ask := func() *dicomKeptReview {
		t.Helper()
		kept, err := s.followedFoci(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		return kept
	}
	one := ask()
	if ask() != one || !one.usual {
		t.Error("the review was made again")
	}
	// A place where the focus was not found is known as well.
	for i := range one.histories {
		if at := &one.histories[i].Dates[0]; at.Focus == nil {
			if voxel, _, _, known := at.place(); !known || voxel != at.Place.Centre {
				t.Errorf("%+v", at)
			}
		}
	}
	if _, _, _, known := (&dicomFocusAtDate{}).place(); known {
		t.Error("a place at a date that shows none")
	}
	revStore(t, s, "dicom/80/1", "2025-09-10", phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 3))
	outputStudy(t, s, "2025-09-10", "S1")
	if ask() == one {
		t.Error("a later date was not seen")
	}
	if refused := hisPost[dicomHypothesesResponse](t, s, "hypotheses", hisFocus(t, a), http.StatusOK); refused.Evidence.Dates[2].DaysBeforeLast != 0 {
		t.Errorf("%+v", refused.Evidence)
	}
	q.Mask = "dicom/none"
	if _, err := s.followedFoci(t.Context(), q); err == nil {
		t.Error("a mask that is not there")
	}
	q.Mask = a.Mask.Key
	dicomAnalyses.forget("")
	doc, err := s.loadDocByRef("docs", a.Mask.Key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	digest := doc.Meta[dicomMetaSeriesDigest]
	doc.Meta[dicomMetaSeriesDigest] = []string{"old"}
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, doc.ContentMD, doc.Meta)
	hisPost[map[string]any](t, s, "hypotheses", hisFocus(t, a), http.StatusConflict) // the images were replaced
	doc.Meta[dicomMetaSeriesDigest] = digest
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, doc.ContentMD, doc.Meta)
	unseen := &dicomKeptReview{mask: one.mask, histories: []dicomFocusHistory{{Dates: []dicomFocusAtDate{{MaskKey: one.mask.Key}}}}}
	if unseen.nearest(register.Vec{}) != nil {
		t.Error("a focus at a date that shows no place")
	}
	if _, err := s.followedFoci(cancelledContext(t), q); err == nil {
		t.Error("a review of a caller who left")
	}
	// Every place taken.
	if err := dicomSegmentPlaces.Acquire(t.Context(), dicomMaxSegments); err != nil {
		t.Fatal(err)
	}
	wait := dicomSegmentWait
	dicomSegmentWait = 1
	_, err = s.followedFoci(t.Context(), q)
	dicomSegmentPlaces.Release(dicomMaxSegments)
	if !errors.Is(err, errDicomSegmentBusy) {
		t.Errorf("%v", err)
	}
	// All memory in use.
	if err := dicomMaskMemory.Acquire(t.Context(), dicomMaskMemoryBytes); err != nil {
		t.Fatal(err)
	}
	_, err = s.followedFoci(t.Context(), q)
	dicomMaskMemory.Release(dicomMaskMemoryBytes)
	dicomSegmentWait = wait
	if err == nil {
		t.Error("a review without memory")
	}
	closeStorage(t, s, "docs")
	if _, err := s.reviewedDates(t.Context(), "docs", &one.mask); err == nil {
		t.Error("dates of a closed store")
	}
	if err := s.keepReview(t.Context(), q, &dicomReviewed{mask: &one.mask}, "", nil); err == nil {
		t.Error("kept a review of a closed store")
	}
}

func TestDicomStoredHypotheses(t *testing.T) {
	s, a := hisServer(t)
	event := hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave","side":"left"`)
	ask := hisFocus(t, a) + `,"store":true` + hisSettings(hisFactors+hisRemains)
	made := hisPost[dicomHypothesesResponse](t, s, "hypotheses", ask, http.StatusOK)
	second := hisPost[dicomHypothesesResponse](t, s, "hypotheses", ask, http.StatusOK)
	list := func(query string) []dicomStoredHypothesis {
		t.Helper()
		return hisGet[dicomStoredHypotheses](t, s, "hypotheses/stored", "subjectId=S1"+query, http.StatusOK).Hypotheses
	}
	if all := list(""); len(all) != 2 || all[0].StudyKey != expStudy || len(all[0].Outdated) != 0 || all[0].Recalculated || hisJSON(all[0].Result) != hisJSON(made.Result) {
		t.Fatalf("%+v", all)
	}
	// The text was altered: the result comes from the stored inputs.
	doc, err := s.loadDocByRef("docs", second.Stored.Key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, strings.ReplaceAll(doc.ContentMD, "0.", "0.9"), doc.Meta)
	one := list("&key=" + second.Stored.Key)
	if len(one) != 1 || !one[0].Recalculated || hisJSON(one[0].Result) != hisJSON(second.Result) {
		t.Errorf("%+v", one)
	}
	hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+event.Key+`"`, http.StatusOK)
	revStore(t, s, "dicom/80/1", "2025-09-10", phantom.Plain(), -90, [3]float64{})
	if got := strings.Join(list("")[0].Outdated, " "); got != "laterScan events" {
		t.Errorf("%q", got)
	}
	if err := s.deleteDocumentInternal("docs", a.Mask.Key, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(list("")[0].Outdated, " "); got != "mask events" {
		t.Errorf("%q", got)
	}
	hisGet[map[string]any](t, s, "hypotheses/stored", "subjectId=S9", http.StatusNotFound)
	hisGet[map[string]any](t, s, "hypotheses/stored", "", http.StatusBadRequest)
	// What another version stored about a scenario this one does not know.
	doc.Meta[dicomMetaClinicalRecord] = []string{strings.ReplaceAll(first(doc.Meta[dicomMetaClinicalRecord]), "focusAtTreatedStone", "gone")}
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, "x", doc.Meta)
	hisGet[map[string]any](t, s, "hypotheses/stored", "subjectId=S1", http.StatusInternalServerError)
	evtBreak(t, s, doc.Key)
	hisGet[map[string]any](t, s, "hypotheses/stored", "subjectId=S1", http.StatusInternalServerError)
}

func TestDicomHypothesesOfABrokenStore(t *testing.T) {
	s, a := hisServer(t)
	event := hisEvent(t, s, `"date":"2025-03-01","kind":"shockWave","side":"left"`)
	ask := hisFocus(t, a)
	stored := hisPost[dicomHypothesesResponse](t, s, "hypotheses", ask+`,"store":true`, http.StatusOK)
	k, err := s.followedFoci(t.Context(), usualReview("docs", regLater, a.Mask.Key))
	if err != nil {
		t.Fatal(err)
	}
	evtBreak(t, s, event.Key)
	hisPost[map[string]any](t, s, "hypotheses", ask, http.StatusInternalServerError)
	hisGet[map[string]any](t, s, "hypotheses/stored", "subjectId=S1", http.StatusInternalServerError)
	if err := s.deleteDocumentInternal("docs", event.Key, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	// The mask, the series or the study is gone before it is stored.
	answer := stored.dicomHypothesesAnswer
	answer.Evidence.Dates = append([]dicomEvidenceDate{}, answer.Evidence.Dates...)
	answer.Evidence.Dates[1].MaskKey = "dicom/none"
	if _, err := s.storeHypothesis(t.Context(), "docs", &answer, k); err == nil {
		t.Error("stored without a mask")
	}
	answer.Evidence.Dates = nil
	if _, err := s.storeHypothesis(t.Context(), "docs", &answer, k); err != nil {
		t.Error(err)
	}
	if _, err := s.studyOfSeries(t.Context(), "docs", "dicom/none"); err == nil {
		t.Error("a study of no series")
	}
	if err := s.deleteDocumentInternal("docs", expStudy, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	if _, err := s.storeHypothesis(t.Context(), "docs", &answer, k); err == nil {
		t.Error("stored without a study")
	}
	hisPost[map[string]any](t, s, "hypotheses", ask+`,"store":true`, http.StatusNotFound)
	closeStorage(t, s, "docs")
	if _, err := s.gatherEvidence(t.Context(), &dicomHypothesesRequest{dicomHypothesesAsk: dicomHypothesesAsk{Collection: "docs"}}, nil, k, &k.histories[0]); err == nil {
		t.Error("evidence of a closed store")
	}
	if _, err := s.hypothesesOf("docs", "S1"); err == nil {
		t.Error("calculations of a closed store")
	}
	if _, err := s.stateOfSubject("docs", "S1"); err == nil {
		t.Error("the state in a closed store")
	}
}

func TestDicomScenarios(t *testing.T) {
	s := dicomTestServer(t)
	got := hisGet[dicomScenarios](t, s, "hypotheses/scenarios", "", http.StatusOK)
	if len(got.Scenarios) == 0 || got.Statement != hypotheses.Statement || got.Method == "" {
		t.Errorf("%+v", got)
	}
	// An assumed input never comes with a number, in a field or in words.
	for _, f := range got.Scenarios[0].Factors {
		if f.Class == hypotheses.ClassAssumed && (len(f.Studies) > 0 || f.Hint == "" || strings.ContainsAny(f.Hint, "0123456789%")) {
			t.Errorf("%+v", f)
		}
	}
	if rec := owuiCall(s, nil, http.MethodGet, "/v1/dicom/hypotheses/scenarios", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func evdDates(at ...string) *dicomEvidence {
	e := &dicomEvidence{}
	for _, date := range at {
		date, state, _ := strings.Cut(date, " ")
		if state == "" {
			state = dicomClassDetected
		}
		e.Dates = append(e.Dates, dicomEvidenceDate{StudyDate: date, State: state, MaskKey: "m" + date, CentreMm: &register.Vec{}})
	}
	return e
}

func evdEvent(date, kind string) dicomEvent {
	return dicomEvent{dicomEventRecord: dicomEventRecord{dicomEventFields: dicomEventFields{Date: date, Kind: kind}}}
}

// The distance counts from the last place before the treatment, and not from the
// scan before the current one.
func TestDicomDisplacementSkipsScansAfterTheTreatment(t *testing.T) {
	place := func(x, half, residual float64) *dicomSharedPlace {
		return &dicomSharedPlace{register.Vec{x}, half, residual}
	}
	for _, c := range []struct {
		name  string
		dates []string
		at    []*dicomSharedPlace
		event string
		want  float64 // -1 for none
	}{
		{"three scans", []string{"2020-01-01", "2021-01-01", "2022-01-01", "2023-01-01"},
			[]*dicomSharedPlace{place(9, 1, 0), place(0, 0.5, 1), place(3, 1, 1), place(4, 0.5, 0)}, "2021-06-01", 4},
		{"the day of the treatment", []string{"2020-01-01", "2023-01-01"}, []*dicomSharedPlace{place(0, 0.5, 1), place(2, 0.5, 0)}, "2020-01-01", 2},
		{"not seen before", []string{"2020-01-01 notRaised", "2023-01-01"}, []*dicomSharedPlace{nil, place(2, 0.5, 0)}, "2021-01-01", -1},
		{"not seen now", []string{"2020-01-01", "2023-01-01 raisedDensity"}, []*dicomSharedPlace{place(2, 0.5, 0), nil}, "2021-01-01", -1},
		{"no treatment", []string{"2020-01-01", "2023-01-01"}, []*dicomSharedPlace{place(0, 0.5, 1), place(2, 0.5, 0)}, "2024-01-01", -1},
		{"nothing assessed", []string{"2020-01-01 notAssessable"}, []*dicomSharedPlace{nil}, "2019-01-01", -1},
	} {
		e := evdDates(c.dates...)
		if err := e.addEvents([]dicomEvent{evdEvent(c.event, "shockWave")}, "leftKidney", nil); err != nil {
			t.Fatal(err)
		}
		e.displace(c.at)
		switch {
		case (e.DisplacementMm == nil) != (c.want < 0):
			t.Errorf("%s: %+v", c.name, e.DisplacementMm)
		case c.want >= 0 && e.DisplacementMm.Value != c.want:
			t.Errorf("%s: %+v", c.name, e.DisplacementMm)
		}
		if c.name == "three scans" { // the residuals 1 and 0, half a voxel in each of the two scans
			if low := 4 - math.Sqrt(1+0.25+0.25); math.Abs(e.DisplacementMm.Uncertainty.Low-low) > 0.06 {
				t.Errorf("%+v, want %g", e.DisplacementMm.Uncertainty, low)
			}
		}
	}
}

func TestDicomEventsOfOtherPlacesAreNotUsed(t *testing.T) {
	foci := []dicomMaskInfo{{Key: "far", Focus: &dicomMaskFocus{ParentMask: "m2020-01-01", CentreMm: register.Vec{50}}},
		{Key: "near", Focus: &dicomMaskFocus{ParentMask: "m2020-01-01", CentreMm: register.Vec{1}}}}
	for _, c := range []struct{ focus, organ, side, finding, want string }{
		{"leftKidney", "", "", "", ""}, {"leftKidney", "", "left", "", ""}, {"leftKidney", "", "both", "", ""}, {"leftKidney", "kidney", "left", "", ""},
		{"leftKidney", "", "right", "", dicomEventOtherSide}, {"leftKidney", "rightKidney", "", "", dicomEventOtherSide},
		{"leftKidney", "ureter", "right", "", dicomEventOtherSide}, {"leftKidney", "gallbladder", "", "", dicomEventOtherOrgan},
		{"gallbladder", "", "", "", ""}, {"gallbladder", "gallbladder", "", "", ""}, {"gallbladder", "kidney", "left", "", dicomEventOtherOrgan},
		{"leftKidney", "", "", "far", dicomEventOtherFocus}, {"leftKidney", "", "", "near", ""}, {"leftKidney", "", "", "unknown", ""},
	} {
		e := evdDates("2020-01-01", "2022-01-01")
		v := evdEvent("2021-01-01", "shockWave")
		v.Organ, v.Side, v.Finding = c.organ, c.side, c.finding
		if err := e.addEvents([]dicomEvent{v, evdEvent("2021-02-01", "symptom")}, c.focus, foci); err != nil {
			t.Fatal(err)
		}
		if len(e.Events) != 1 || e.Events[0].Reason != c.want || e.Events[0].Used != (c.want == "") || len(e.input().Events) != map[bool]int{true: 1}[c.want == ""] {
			t.Errorf("%+v: %+v", c, e.Events)
		}
	}
}

// Which scan came first is not known when the treatment has only a month or a
// year and a scan lies in it.
func TestDicomTreatmentsNeedTheirDayNextToAScan(t *testing.T) {
	for _, c := range []struct {
		name    string
		dates   []string
		events  []string
		refused bool
		notes   int
	}{
		{"no scan in the year", []string{"2020-01-01", "2023-01-01"}, []string{"2021 shockWave"}, false, 1},
		{"a scan in the year", []string{"2020-01-01", "2021-05-05", "2023-01-01"}, []string{"2021 shockWave"}, true, 0},
		{"a scan that says nothing", []string{"2020-01-01", "2021-05-05 notAssessable", "2023-01-01"}, []string{"2021 shockWave"}, false, 1},
		{"a scan in the month", []string{"2020-01-01", "2021-05-05", "2023-01-01"}, []string{"2021-05 ureteroscopy"}, true, 0},
		{"the last scan in the year", []string{"2020-01-01", "2023-06-01"}, []string{"2023 shockWave"}, true, 0},
		{"another treatment later", []string{"2020-01-01", "2021-05-05", "2023-01-01"}, []string{"2021 shockWave", "2022-01-01 shockWave"}, false, 0},
		{"no treatment", []string{"2020-01-01", "2021-05-05"}, []string{"2021 none"}, false, 0},
		{"nothing assessed", []string{"2020-01-01 notAssessable"}, []string{"2020 shockWave"}, false, 0},
		{"no dates", nil, []string{"2020 shockWave"}, false, 0},
	} {
		e, events := evdDates(c.dates...), []dicomEvent{}
		for _, v := range c.events {
			date, kind, _ := strings.Cut(v, " ")
			events = append(events, evdEvent(date, kind))
		}
		err := e.addEvents(events, "leftKidney", nil)
		if (err != nil) != c.refused || len(e.Notes) != c.notes {
			t.Errorf("%s: %v %v", c.name, err, e.Notes)
		}
		if c.name == "no scan in the year" && e.Events[0].UsedDate != "2021-07-02" {
			t.Errorf("%+v", e.Events)
		}
	}
	e := &dicomEvidence{}
	if e.addDates(&dicomFocusHistory{Dates: []dicomFocusAtDate{{}}}); len(e.Notes) != 1 || len(e.Dates) != 0 {
		t.Errorf("%+v", e)
	}
}

// A review covers nine dates; what lies after them must not be passed over.
func TestDicomHypothesesRefuseAnEarlyMask(t *testing.T) {
	s, a := hisServer(t)
	k, err := s.followedFoci(t.Context(), usualReview("docs", regLater, a.Mask.Key))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.loadDocByRef("docs", a.Mask.Key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaStudyDate] = []string{"2030-01-01"}
	addTestDoc(t, s, "docs", "dicom/90/1/masks/left-kidney", dicomDocumentLang, "A mask.", doc.Meta)
	_, err = s.gatherEvidence(t.Context(), &dicomHypothesesRequest{dicomHypothesesAsk: dicomHypothesesAsk{Collection: "docs", SubjectID: "S1"}}, nil, k, &k.histories[0])
	if !errors.Is(err, errDicomLaterDate) {
		t.Errorf("%v", err)
	}
}
