package main

import (
	"net/http"
	"strings"
	"testing"
)

// What a clinician entered goes before what the files state, wherever a height or a
// weight is used, and the answer says where it is from.
func TestDicomBodyUsesEnteredFacts(t *testing.T) {
	s := trunkServer(t)
	outputFacts(t, s, "S7", `{"fact":"patientHeightM","date":"2024-02-01","value":1.71},{"fact":"patientWeightKg","date":"2024-01-20","value":77.5}`)
	b := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`"`)
	if b.Stated == nil || *b.Stated.WeightKg != 77.5 || *b.Stated.HeightM != 1.71 || len(b.Stated.Facts) != 2 {
		t.Fatalf("%s", hisJSON(b.Stated))
	}
	for _, f := range b.Stated.Facts {
		if f.Source != dicomSourceClinician || f.Date == "" || f.MeasuredDaysFromStudy == nil || f.StatedInFiles == nil {
			t.Errorf("%s", hisJSON(f))
		}
	}
	for _, key := range []string{trunkBefore, trunkAfter} {
		anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+key+`"`)
	}
	c := anaAsk[dicomBodyComparison](t, s, "body/compare", trunkPair)
	if c.StatedBefore == nil || *c.StatedBefore.WeightKg != 77.5 || c.StatedAfter == nil || *c.StatedAfter.HeightM != 1.71 {
		t.Errorf("%s %s", hisJSON(c.StatedBefore), hisJSON(c.StatedAfter))
	}
	evtBreak(t, s, facOne(t, hisGet[dicomFactList](t, s, "facts", "subjectId=S7", http.StatusOK).Facts, dicomMetaPatientWeight, dicomSourceClinician).Key)
	for path, body := range map[string]string{"body": `"key":"` + trunkBefore + `"`, "body/compare": trunkPair} {
		if rec := anaCall(t, s, path, body); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s with a fact that cannot be read: %d", path, rec.Code)
		}
	}
}

func TestDicomOldWeightIsUsedWithAWarning(t *testing.T) {
	s, _ := hisServer(t)
	facSet(t, s, strings.Replace(facAll, "2025-01-20", "2020-01-20", 1), http.StatusOK)
	r := repOf(t, s, "")
	var weight *dicomUsedFact
	for i := range r.Patient.Facts {
		if r.Patient.Facts[i].Fact == dicomMetaPatientWeight {
			weight = &r.Patient.Facts[i]
		}
	}
	if weight == nil || !weight.OutsideWindow || *weight.MeasuredDaysFromStudy >= -dicomFactNearDays || !strings.Contains(strings.Join(r.Limits, "\n"), weight.Warning) {
		t.Fatalf("%s %q", hisJSON(weight), r.Limits)
	}
	allOf(t, "text", r.text(), "too far from it to rely on", "body mass index")
	outside := 0
	for _, v := range r.Patient.Derived {
		for _, in := range v.Inputs {
			if in.OutsideWindow {
				outside++
			}
		}
	}
	if outside == 0 {
		t.Error("no calculated value says that its weight is old")
	}
	allOf(t, "needed", hisJSON(hisGet[dicomFactsNeeded](t, s, "facts/needed", "subjectId=S1", http.StatusOK)), `"fact":"patientWeightKg"`)
	r.withoutPatient()
	noneOf(t, "without the patient", strings.Join(r.Limits, "\n"), "weight")
}

// 1.68 m and 76.5 kg go out as 1.7 m and 75 kg, wherever they are.
func TestDicomSizesAreRoundedWithoutIdentification(t *testing.T) {
	s, _ := hisServer(t)
	facSet(t, s, strings.Replace(facAll, `"value":1.7`, `"value":1.68`, 1)+`,{"fact":"patientWaistCm","date":"2025-01-20","value":88}`, http.StatusOK)
	r := repOf(t, s, "&deidentify=true")
	if *r.Study.PatientHeightM != 1.7 || *r.Study.PatientWeightKg != 75 {
		t.Errorf("%s", hisJSON(r.Study))
	}
	for name, text := range map[string]string{
		"report": hisJSON(r.Patient), "report text": r.text(),
		"history": hisJSON(hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1&deidentify=true", http.StatusOK).Patient),
		"card":    hisJSON(hisGet[dicomPatientCard](t, s, "card", "subjectId=S1&deidentify=true", http.StatusOK)),
	} {
		noneOf(t, name, text, "1.68", "76.5", `"value":88`)
	}
	allOf(t, "the derived values stay", hisJSON(r.Patient.Derived), "bodyMassIndex", `"value":27.1`)
	small, other, tall := 1.0, 1.23, 1.98
	for name, c := range map[string]struct {
		fact     string
		in, want *float64
	}{"an infant": {dicomMetaPatientWeight, &small, new(5.0)}, "another fact": {"smoking", &other, &other}, "none": {dicomMetaPatientHeight, nil, nil}, "tall": {dicomMetaPatientHeight, &tall, new(2.0)}} {
		if got := coarseSize(c.fact, c.in); (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %v", name, hisJSON(got))
		}
	}
	f := &dicomUsedFact{dicomFactValue: dicomFactValue{Fact: dicomMetaPatientWeight, Value: &small}, StatedInFiles: &dicomStatedValue{Value: new(76.5)}}
	if f.deidentify(); *f.StatedInFiles.Value != 75 {
		t.Errorf("%s", hisJSON(f))
	}
}

// An entry about a focus of the first scan is in the report of the second one, which
// shows the same focus: by its mask and by the decision about it.
func TestDicomEntryOfAnEarlierFocus(t *testing.T) {
	s, a := hisServer(t)
	var earlier *dicomFocusAtDate
	for i := range a.FocusHistory {
		if d := a.FocusHistory[i].Dates; d[0].Focus != nil && d[1].Focus != nil {
			earlier = &d[0]
		}
	}
	if earlier == nil {
		t.Fatal("no focus is seen at both dates")
	}
	mask := revExtract(t, s, earlier.SeriesKey, earlier.MaskKey, earlier.Focus, "").Key
	decision := earlier.SeriesKey + "/findings/focus" + centrePlace(earlier.Focus.Centre)
	decPut(t, s, "alice", "/v1/add", decision, "confirmed", "")
	for _, key := range []string{mask, decision} {
		hisEvent(t, s, `"date":"2025-08-04","kind":"note","finding":"`+key+`","note":"the same place"`)
	}
	r := repOf(t, s, "")
	if len(r.Entered) != 2 || r.Entered[0].Finding == "" || r.Entered[0].Finding != r.Entered[1].Finding {
		t.Errorf("%s", hisJSON(r.Entered))
	}
}
