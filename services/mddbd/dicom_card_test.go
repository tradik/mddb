package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// carServer has two studies with a treatment, results and notes about them.
func carServer(t *testing.T) (s *Server, treatment dicomEvent) {
	t.Helper()
	s = evtServer(t)
	study := `"study":"dicom/` + revSecond + `"`
	treatment = hisEvent(t, s, `"date":"2025-02-01","kind":"shockWave","side":"left"`)
	hisEvent(t, s, `"date":"2025-02-02","kind":"note","note":"slept well, says Dr Who","event":"`+treatment.Key+`"`)
	hisEvent(t, s, `"date":"2025-07-01","kind":"note","note":"after the scan",`+study)
	hisEvent(t, s, `"date":"2025-07-02","kind":"note","note":"about nothing"`)
	hisEvent(t, s, `"date":"2025-02-03","kind":"result","examination":"stoneComposition","event":"`+treatment.Key+`","conclusion":"mixed, says Dr Who","items":[
		{"name":"calciumOxalate","value":80,"unit":"%"},{"name":"Dr  Who\tcrystals","value":20,"unit":"parts"},{"name":"struvite","text":"none","rangeText":"none","flag":"normal"}]`)
	hisEvent(t, s, `"date":"2024","kind":"laboratory","test":"creatinine","value":80,"unit":"µmol/L"`)
	hisEvent(t, s, `"date":"2025-07-03","kind":"result","examination":"blood",`+study+`,"items":[{"name":"Creatinine","value":95.5,"unit":"µmol/L","low":60,"high":90,"flag":"high"},{"name":"creatinine","value":1.1,"unit":"mg/dL"}]`)
	return s, treatment
}

func TestDicomCardSortsTheHistory(t *testing.T) {
	s, _ := carServer(t)
	facSet(t, s, `{"fact":"patientSex","answer":"F"},{"fact":"diabetes","answer":"no"}`, http.StatusOK)
	card := hisGet[dicomPatientCard](t, s, "card", "subjectId=S1", http.StatusOK)
	if len(card.Studies) != 2 || len(card.Events) != 1 || len(card.Notes) != 1 || len(card.Results) != 2 || len(card.Facts) != 1 || len(card.Flags) != 1 {
		t.Fatalf("%s", hisJSON(card))
	}
	last := card.Studies[1]
	if len(last.Notes) != 1 || last.Notes[0].Event.Note != "after the scan" || len(last.ResultRefs) != 1 || last.Ref != "study2" {
		t.Errorf("%s", hisJSON(last))
	}
	if treated := card.Events[0]; len(treated.Notes) != 1 || len(treated.ResultRefs) != 1 || treated.ResultRefs[0] != card.Results[1].Entries[0].Ref {
		t.Errorf("%s", hisJSON(treated))
	}
	blood, stone := card.Results[0], card.Results[1]
	if blood.Examination != "blood" || len(blood.Series) != 2 || len(blood.Series[0].Points) != 2 || blood.Series[0].Points[1].Value != 95.5 || blood.Series[0].Points[1].Flag != "high" {
		t.Errorf("%s", hisJSON(blood))
	}
	if stone.Examination != dicomExaminationStone || len(stone.Series) != 2 || stone.Series[1].Name != "Dr Who crystals" || stone.Entries[0].Event.Conclusion == "" {
		t.Errorf("%s", hisJSON(stone))
	}

	hidden := hisGet[dicomPatientCard](t, s, "card", "subjectId=S1&deidentify=true", http.StatusOK)
	noneOf(t, "de-identified", hisJSON(hidden), "Dr Who", "after the scan", "about nothing", "2025-", "alice", "dicom/", "S1", "parts", "none")
	if stone := hidden.Results[1]; len(stone.Series) != 2 || stone.Series[1].Name != "other" || stone.Series[1].Points[0].Value != 20 || stone.Series[1].Points[0].DaysFromFirst == nil {
		t.Errorf("%s", hisJSON(stone))
	}
	hisGet[map[string]any](t, s, "card", "subjectId=S9", http.StatusNotFound)
	hisGet[map[string]any](t, s, "card", "subjectId=S1&deidentify=perhaps", http.StatusBadRequest)
}

// The measurements of each study are on the card too.
func TestDicomCardHasTheMeasurements(t *testing.T) {
	s, a := hisServer(t)
	revAsk(t, s, regLater, a.Mask.Key, "") // the fixture may answer from an earlier one
	facSet(t, s, facAll, http.StatusOK)
	card := hisGet[dicomPatientCard](t, s, "card", "subjectId=S1", http.StatusOK)
	last := card.Studies[len(card.Studies)-1]
	if len(last.Organs) == 0 || last.Organs[0].VolumeMl == nil || len(last.Findings) == 0 || len(last.Derived) == 0 || last.PatientAgeBand != "45-49" {
		t.Errorf("%s", hisJSON(last))
	}
}

func TestDicomResultsAreChecked(t *testing.T) {
	s, treatment := carServer(t)
	note := hisGet[dicomEventList](t, s, "events", "subjectId=S1&kind=note", http.StatusOK).Events[0].Key
	items := strings.Repeat(`{"name":"a","value":1},`, dicomResultMaxItems) + `{"name":"a","value":1}`
	long := strings.Repeat("ż", dicomResultMaxText+1)
	for fields, says := range map[string]string{
		`"kind":"note"`:                         "needs a text",
		`"kind":"result"`:                       "examination must be one of",
		`"kind":"result","examination":"blood"`: "items or a conclusion",
		`"kind":"other","conclusion":"x"`:       "belong to the kind result",
		`"kind":"result","examination":"blood","items":[` + items + `]`:                                                                          "at most 100",
		`"kind":"result","examination":"blood","items":[{"value":1}]`:                                                                            "needs a name",
		`"kind":"result","examination":"blood","items":[{"name":"a"}]`:                                                                           "a value or a text",
		`"kind":"result","examination":"blood","items":[{"name":"a","value":1,"low":2,"high":1}]`:                                                "low is above high",
		`"kind":"result","examination":"blood","items":[{"name":"a","value":1,"flag":"bad"}]`:                                                    "flag must be one of",
		`"kind":"result","examination":"blood","items":[{"name":"` + long + `","value":1}]`:                                                      "longer than 200",
		`"kind":"result","examination":"blood","conclusion":"` + strings.Repeat("x", 5001) + `"`:                                                 "longer than 5000",
		`"kind":"result","examination":"blood","conclusion":"x","study":"dicom/none"`:                                                            "not a study of this subject",
		`"kind":"note","note":"x","event":"dicom/events/none"`:                                                                                   "not an event or a result",
		`"kind":"note","note":"x","event":"` + note + `"`:                                                                                        "not an event or a result",
		`"kind":"result","examination":"blood","items":[` + strings.Repeat(`{"name":"`+long[2:]+`","value":1},`, 99) + `{"name":"a","value":1}]`: "longer than 30000 bytes",
	} {
		if got := hisPost[map[string]any](t, s, "events/add", `"subjectId":"S1","date":"2025-01-01",`+fields, http.StatusBadRequest); !strings.Contains(got["error"].(string), says) {
			t.Errorf("%.80s: %v", fields, got)
		}
	}
	same := `"key":"` + treatment.Key + `","date":"2025-01-01","kind":"shockWave",`
	hisPost[map[string]any](t, s, "events/update", same+`"event":"`+treatment.Key+`"`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "events/update", same+`"study":"dicom/none"`, http.StatusBadRequest)
	hisGet[map[string]any](t, s, "events", "subjectId=S1&kind=all", http.StatusBadRequest)
	evtBreak(t, s, treatment.Key)
	hisPost[map[string]any](t, s, "events/add", `"subjectId":"S1","date":"2025-01-01","kind":"note","note":"x","event":"`+treatment.Key+`"`, http.StatusInternalServerError)
}

func TestDicomResultWords(t *testing.T) {
	one, two := 1.5, 2.0
	for want, item := range map[string]dicomResultItem{
		"a: 1.5 g/L, stated range 1.5 to 2, marked low by the laboratory": {Name: "a", Value: &one, Unit: "g/L", Low: &one, High: &two, Flag: "low"},
		"a: 2, stated range from 1.5":                                     {Name: "a", Value: &two, Low: &one},
		"a: 2, stated range up to 2":                                      {Name: "a", Value: &two, High: &two},
		"a: none, stated range none":                                      {Name: "a", Text: "none", RangeText: "none"},
	} {
		if got := item.words(); got != want {
			t.Errorf("%q", got)
		}
	}
	for want, test := range map[string]string{"stoneComposition": "stoneAnalysis", "urine": "urinePh", "other": "other", "blood": "crp"} {
		if got := examinationOf(dicomEventLaboratory, "", test); got != want {
			t.Errorf("%s: %s", test, got)
		}
	}
}

// A report has what was entered for its study, its organs and its findings.
func TestDicomReportShowsWhatWasEntered(t *testing.T) {
	s, a := hisServer(t)
	revExtract(t, s, regLater, a.Mask.Key, &a.DenseFoci[0], "")
	focus := a.Mask.Key + "-focus-1"
	hisEvent(t, s, `"date":"2025-08-01","kind":"result","examination":"stoneComposition","finding":"`+focus+`","items":[{"name":"calciumOxalate","value":80,"unit":"%"}]`)
	hisEvent(t, s, `"date":"2025-08-02","kind":"laboratory","organ":"kidney","side":"left","test":"creatinine","value":80,"unit":"µmol/L"`)
	hisEvent(t, s, `"date":"2025-08-03","kind":"note","study":"`+expStudy+`","note":"NOTE by XYLOPHONE"`)
	hisEvent(t, s, `"date":"2025-08-04","kind":"note","finding":"dicom/none","organ":"kidney","note":"of no part of it"`)
	hisEvent(t, s, `"date":"2025-08-05","kind":"symptom","organ":"leftKidney"`)
	get := func(more string) *dicomReport {
		t.Helper()
		return hisGet[*dicomReport](t, s, "report", "study="+expStudy+more, http.StatusOK)
	}
	r := get("")
	if len(r.Entered) != 3 || r.Entered[0].Finding == "" || r.Entered[1].Organ != "left kidney" || r.Entered[1].Items[0].Name != "creatinine" || r.Entered[2].Note == "" || *r.Entered[2].DaysFromStudy < 1 {
		t.Fatalf("%s", hisJSON(r.Entered))
	}
	allOf(t, "text", r.text(), "Entered by clinicians", "composition of a stone", "calciumOxalate: 80 %", "NOTE by XYLOPHONE")
	hidden := get("&deidentify=true")
	noneOf(t, "de-identified", hisJSON(hidden.Entered), "XYLOPHONE", "2025", "alice", "dicom/")
	if len(hidden.Entered) != 3 || *hidden.Entered[0].Items[0].Value != 80 {
		t.Errorf("%s", hisJSON(hidden.Entered))
	}
	args := map[string]any{"collection": "docs", "study": expStudy, "deidentify": false}
	noneOf(t, "a tool", hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_report", args)), "calciumOxalate", "XYLOPHONE")
	s.Dicom.McpIdentifiers = true
	allowed := hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_report", args))
	allOf(t, "with the setting on", allowed, "calciumOxalate")
	noneOf(t, "with the setting on", allowed, "XYLOPHONE")
	for _, tool := range []string{"search_documents", "list_revisions"} {
		args := map[string]any{"collection": "docs", "key": hisGet[dicomEventList](t, s, "events", "subjectId=S1&kind=note", http.StatusOK).Events[0].Key, "lang": dicomDocumentLang}
		noneOf(t, tool+" with the setting on", hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, tool, args)), "XYLOPHONE")
	}

	if id, err := s.reportedFinding("docs", &dicomReport{Findings: r.Findings}, focus); id != "" || err != nil {
		t.Errorf("a focus in the axes of another scan is %q: %v", id, err)
	}
	cmpBreakDoc(t, s, focus, dicomDocumentLang)
	if _, err := s.reportedFinding("docs", r, focus); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	if err := s.addEntered("docs", &dicomReport{Study: r.Study}); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	if err := s.addEntered("docs", &dicomReport{}); err != nil {
		t.Error(err)
	}
	evtBreak(t, s, hisGet[dicomEventList](t, s, "events", "subjectId=S1&kind=note", http.StatusOK).Events[0].Key)
	if err := s.addEntered("docs", &dicomReport{Study: r.Study}); err == nil {
		t.Error("a report without the entry it could not read")
	}
}

func TestDicomEntriesOverMCP(t *testing.T) {
	s, _ := carServer(t)
	call := func() string {
		t.Helper()
		return hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_history", map[string]any{"collection": "docs", "subjectId": "S1"}))
	}
	hidden := call()
	allOf(t, "without the setting", hidden, "shockWave")
	noneOf(t, "without the setting", hidden, "creatinine", "calciumOxalate", "Dr Who")
	s.Dicom.McpIdentifiers = true
	allowed := call()
	allOf(t, "with the setting", allowed, "creatinine", "calciumOxalate")
	noneOf(t, "with the setting", allowed, "Dr Who", "after the scan")
	if !slices.Contains(dicomEventKinds, dicomEventResult) {
		t.Error("no results")
	}
	h := &dicomPatientHistory{Entries: []dicomHistoryEntry{{Event: &dicomHistoryEvent{Kind: dicomEventNote}}, {DaysFromFirst: new(5), DaysSincePrevious: new(5)}, {DaysFromFirst: new(9), DaysSincePrevious: new(1)}}}
	if h.withoutPatient(); len(h.Entries) != 2 || h.Entries[0].DaysSincePrevious != nil || *h.Entries[1].DaysSincePrevious != 4 {
		t.Errorf("%s", hisJSON(h))
	}
}
