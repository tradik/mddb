package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/stats"
	"mddb/internal/storage"
)

// facServer has the two studies of evtServer; the files of the later one state
// facts about the patient.
func facServer(t *testing.T) *Server {
	t.Helper()
	s := evtServer(t)
	doc, err := s.loadDocByRef("docs", "dicom/"+revSecond, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaPatientSex], doc.Meta[dicomMetaPatientAgeBand] = []string{"F"}, []string{"40-44"}
	doc.Meta[dicomMetaPatientWeight], doc.Meta[dicomMetaPatientHeight] = []string{"71.3"}, []string{"1.68"}
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, doc.ContentMD, doc.Meta)
	return s
}

func facSet(t *testing.T, s *Server, facts string, status int) dicomFactList {
	t.Helper()
	return hisPost[dicomFactList](t, s, "facts/set", `"subjectId":"S1","facts":[`+facts+`]`, status)
}

func facOne(t *testing.T, list []dicomFactEntry, fact, source string) dicomFactEntry {
	t.Helper()
	i := slices.IndexFunc(list, func(f dicomFactEntry) bool { return f.Fact == fact && f.Source == source })
	if i < 0 {
		t.Fatalf("no %s from %s in %+v", fact, source, list)
	}
	return list[i]
}

func TestDicomFactsAreKeptWithSourceAndVersions(t *testing.T) {
	s := facServer(t)
	made := facSet(t, s, `{"fact":"patientBirthYear","value":1980},{"fact":"patientSex","answer":"M"},{"fact":"spleenRemoved","answer":"yes","year":2015},
		{"fact":"patientWeightKg","date":"`+revSecond+`","value":80.04}`, http.StatusOK)
	if len(made.Facts) != 8 || len(made.Kinds) != len(dicomFactKinds) {
		t.Fatalf("%+v", made.Facts)
	}
	weight := facOne(t, made.Facts, dicomMetaPatientWeight, dicomSourceClinician)
	if *weight.Value != 80 || weight.CreatedBy != "alice" || weight.CreatedAt == 0 || weight.ChangedAt != 0 || strings.Contains(weight.Key, "S1") {
		t.Errorf("%+v", weight)
	}
	stated := facOne(t, made.Facts, dicomMetaPatientWeight, dicomSourceDicom)
	if *stated.Value != 71.3 || stated.StudyKey != "dicom/"+revSecond || stated.Key != "" || stated.Date != revSecond {
		t.Errorf("%+v", stated)
	}

	// The same value changes nothing, another one keeps the version before.
	same := facSet(t, s, `{"fact":"patientWeightKg","date":"`+revSecond+`","value":80}`, http.StatusOK)
	if got := facOne(t, same.Facts, dicomMetaPatientWeight, dicomSourceClinician); got.ChangedAt != 0 {
		t.Errorf("%+v", got)
	}
	facSet(t, s, `{"fact":"patientWeightKg","date":"`+revSecond+`","value":81}`, http.StatusOK)
	list := hisGet[dicomFactList](t, s, "facts", "subjectId=S1&history=true", http.StatusOK)
	changed := facOne(t, list.Facts, dicomMetaPatientWeight, dicomSourceClinician)
	if *changed.Value != 81 || changed.ChangedBy != "alice" || changed.CreatedAt != weight.CreatedAt || len(changed.Versions) != 1 || *changed.Versions[0].Value != 80 {
		t.Errorf("%+v", changed)
	}
	if doc, err := s.loadDocByRef("docs", weight.Key, dicomDocumentLang); err != nil || strings.Contains(doc.ContentMD, "80") {
		t.Errorf("%+v %v", doc, err)
	}
	hisPost[dicomEntryDeleted](t, s, "facts/delete", `"key":"`+weight.Key+`"`, http.StatusOK)
	hisPost[map[string]any](t, s, "facts/delete", `"key":"`+weight.Key+`"`, http.StatusNotFound)
	hisPost[map[string]any](t, s, "facts/delete", `"key":"dicom/`+revFirst+`"`, http.StatusNotFound)
}

func TestDicomFactsAreChecked(t *testing.T) {
	s := facServer(t)
	soon := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	for facts, want := range map[string]string{
		``:                          "facts must have",
		`{"fact":"KOWALSKA"}`:       "fact must be one of",
		`{"fact":"patientHeightM"}`: "needs the day",
		`{"fact":"patientHeightM","value":1.7,"date":"2024-05"}`:                                       "needs the day",
		`{"fact":"patientHeightM","value":1.7,"date":"` + soon + `"}`:                                  "needs the day",
		`{"fact":"patientHeightM","value":170,"date":"2024-05-01"}`:                                    "from 0.2 to 2.6",
		`{"fact":"patientHeightM","answer":"tall","date":"2024-05-01"}`:                                "must be a number",
		`{"fact":"patientBirthYear","value":2980}`:                                                     "must be a number",
		`{"fact":"patientBirthYear","value":1980,"date":"1980-05-01"}`:                                 "has no date",
		`{"fact":"patientBirthYear","value":1980,"year":1980}`:                                         "year is for",
		`{"fact":"diabetes","answer":"yes","year":1200}`:                                               "year is for",
		`{"fact":"diabetes","answer":"yes","year":9000}`:                                               "year is for",
		`{"fact":"diabetes","answer":"KOWALSKA"}`:                                                      "yes, no, unknown",
		`{"fact":"diabetes","value":1}`:                                                                "yes, no, unknown",
		`{"fact":"diabetes","answer":"no"},{"fact":"diabetes","answer":"yes"}`:                         "given twice",
		strings.TrimSuffix(strings.Repeat(`{"fact":"diabetes","answer":"no"},`, dicomFactsMax+1), ","): "facts must have",
	} {
		refused := hisPost[map[string]any](t, s, "facts/set", `"subjectId":"S1","facts":[`+facts+`]`, http.StatusBadRequest)
		if text, _ := refused["error"].(string); !strings.Contains(text, want) || strings.Contains(text, "KOWALSKA") {
			t.Errorf("%.80s: %v", facts, refused)
		}
	}
	hisPost[map[string]any](t, s, "facts/set", `"facts":[]`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "facts/delete", `"key":""`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "facts/set", `"subjectId":"S9","facts":[{"fact":"diabetes","answer":"no"}]`, http.StatusNotFound)
	hisGet[map[string]any](t, s, "facts", "subjectId=S9", http.StatusNotFound)
	hisGet[map[string]any](t, s, "facts", "subjectId=S1&history=2", http.StatusBadRequest)
	hisGet[map[string]any](t, s, "facts/needed", "", http.StatusBadRequest)
	hisGet[map[string]any](t, s, "facts/needed", "subjectId=S9", http.StatusNotFound)
}

func TestDicomFactsNeeded(t *testing.T) {
	s := facServer(t)
	need := func(fact string) *dicomFactNeeded {
		list := hisGet[dicomFactsNeeded](t, s, "facts/needed", "subjectId=S1", http.StatusOK).Needed
		if i := slices.IndexFunc(list, func(n dicomFactNeeded) bool { return n.Fact == fact }); i >= 0 {
			return &list[i]
		}
		return nil
	}
	// The files of one study state the weight, and the height of an adult holds for
	// the other one too.
	weight := need(dicomMetaPatientWeight)
	if weight == nil || len(weight.Studies) != 1 || weight.Studies[0] != (dicomFactStudy{"dicom/" + revFirst, revFirst}) ||
		!slices.Contains(weight.Unlocks, "bodySurfaceAreaM2") || slices.Contains(weight.Unlocks, "muscleIndex") {
		t.Errorf("%+v", weight)
	}
	if need(dicomMetaPatientHeight) != nil || need(dicomMetaPatientSex) != nil || need(dicomFactWaist) != nil {
		t.Error("a fact is asked for that is known or optional")
	}
	if n := need("diabetes"); n == nil || n.Studies != nil || n.Unlocks == nil || len(n.Unlocks) != 0 || n.Question == "" {
		t.Errorf("%+v", n)
	}
	facSet(t, s, `{"fact":"diabetes","answer":"unknown"},{"fact":"patientWeightKg","value":70,"date":"`+revFirst+`"}`, http.StatusOK)
	if need("diabetes") != nil || need(dicomMetaPatientWeight) != nil {
		t.Error("a fact is asked for again")
	}
}

func facEntry(source, study, fact, date string, value float64) dicomFactEntry {
	return dicomFactEntry{Source: source, StudyKey: study, dicomFactRecord: dicomFactRecord{dicomFactValue: dicomFactValue{Fact: fact, Date: date, Value: &value}}}
}

func TestDicomPersonAtAStudy(t *testing.T) {
	const at, study = "2024-06-01", "dicom/1"
	clinician := func(fact, date string, value float64) dicomFactEntry {
		return facEntry(dicomSourceClinician, "", fact, date, value)
	}
	files := func(study, fact, date string, value float64) dicomFactEntry {
		return facEntry(dicomSourceDicom, study, fact, date, value)
	}
	const weight, height = dicomMetaPatientWeight, dicomMetaPatientHeight
	for name, c := range map[string]struct {
		facts  []dicomFactEntry
		fact   string
		want   float64 // 0 for none
		source string
		differ bool
		old    bool // outside the window
	}{
		"the clinician wins":         {[]dicomFactEntry{files(study, weight, at, 70), clinician(weight, "2024-05-01", 72)}, weight, 72, dicomSourceClinician, true, false},
		"both say the same":          {[]dicomFactEntry{files(study, weight, at, 70), clinician(weight, at, 70)}, weight, 70, dicomSourceClinician, false, false},
		"an old entry does not":      {[]dicomFactEntry{files(study, weight, at, 70), clinician(weight, "2020-05-01", 72)}, weight, 70, dicomSourceDicom, false, false},
		"the nearest":                {[]dicomFactEntry{clinician(weight, "2024-03-01", 72), clinician(weight, "2024-06-20", 73), clinician(weight, "2024-01-20", 74)}, weight, 73, dicomSourceClinician, false, false},
		"another study in time":      {[]dicomFactEntry{files("dicom/2", weight, "2024-07-01", 75)}, weight, 75, dicomSourceDicom, false, false},
		"no entry near":              {[]dicomFactEntry{clinician(weight, "2020-05-01", 72)}, weight, 72, dicomSourceClinician, false, true},
		"entered and stated, old":    {[]dicomFactEntry{files("dicom/2", weight, "2022-05-01", 75), clinician(weight, "2020-05-01", 72)}, weight, 72, dicomSourceClinician, true, true},
		"a date nobody knows":        {[]dicomFactEntry{files("dicom/2", weight, "", 75)}, weight, 0, "", false, false},
		"height of an adult":         {[]dicomFactEntry{clinician(height, "2010-05-01", 1.7)}, height, 1.7, dicomSourceClinician, false, false},
		"height of an adult by year": {[]dicomFactEntry{clinician(dicomFactBirthYear, "", 1980), clinician(height, "2010-05-01", 1.7)}, height, 1.7, dicomSourceClinician, false, false},
		"height of a child, too old": {[]dicomFactEntry{clinician(dicomFactBirthYear, "", 2000), clinician(height, "2010-05-01", 1.4)}, height, 1.4, dicomSourceClinician, false, true},
		"height of a child, near":    {[]dicomFactEntry{clinician(dicomFactBirthYear, "", 2012), clinician(height, "2024-05-01", 1.5)}, height, 1.5, dicomSourceClinician, false, false},
	} {
		got := personAt(c.facts, study, at).facts[c.fact]
		switch {
		case (got == nil) != (c.want == 0):
			t.Errorf("%s: %+v", name, got)
		case got != nil && (*got.Value != c.want || got.Source != c.source || (got.StatedInFiles != nil) != c.differ || got.OutsideWindow != c.old || (got.Warning != "") != c.old):
			t.Errorf("%s: %+v", name, got)
		}
	}
	if p := personAt([]dicomFactEntry{clinician(dicomFactBirthYear, "", 1980)}, study, at); p.ageBand != "40-44" {
		t.Errorf("age band %q", p.ageBand)
	}
	band := dicomFactEntry{Source: dicomSourceDicom, StudyKey: study, dicomFactRecord: dicomFactRecord{dicomFactValue: dicomFactValue{Fact: dicomMetaPatientAgeBand, Answer: "50-54"}}}
	if p := personAt([]dicomFactEntry{band}, study, at); p.ageBand != "50-54" {
		t.Errorf("age band %q", p.ageBand)
	}
	// Of a study without a date only what its own files state is used.
	if p := personAt([]dicomFactEntry{files(study, weight, "", 70), clinician(weight, at, 80), clinician(dicomFactBirthYear, "", 1980)}, study, ""); *p.number(weight) != 70 || p.ageBand != "" {
		t.Errorf("%+v", p.facts[weight])
	}
}

func TestDicomDerivedValues(t *testing.T) {
	const at = "2024-06-01"
	in := func(name, organ string, value float64, bound bool) dicomMeasuredInput {
		m := newMeasure(name, value, stats.Combine(2, stats.Term{Source: "test", PlusMinus: value / 10}))
		m.At = organ
		return dicomMeasuredInput{m, bound}
	}
	measured := []dicomMeasuredInput{in("volumeMl", "liver", 1500, false), in("volumeMl", "spleen", 200, false), in("aortaMaxMm", "", 36, false),
		in("muscleCm2", "", 144.5, false), in("visceralFatCm2", "", 100, true)}
	clinician := func(fact, date string, value float64) dicomFactEntry {
		return facEntry(dicomSourceClinician, "", fact, date, value)
	}
	born, height, weight := clinician(dicomFactBirthYear, "", 1980), clinician(dicomMetaPatientHeight, "2023-01-01", 1.7), clinician(dicomMetaPatientWeight, at, 76.5)

	values, missing := personAt([]dicomFactEntry{born, height, weight}, "", at).derive(measured)
	if len(missing) != 0 {
		t.Errorf("missing %v", missing)
	}
	got := map[string]dicomDerived{}
	for _, v := range values {
		got[strings.TrimSpace(v.Name+" "+v.At)] = v
	}
	// √(170 · 76.5 / 3600) = 1.9007 m²; 1.7² = 2.89 m².
	for name, want := range map[string]float64{
		"ageYears": 44, "bodyMassIndex": 26.5, "bodySurfaceAreaM2": 1.9, "organVolumeIndex liver": 789.2, "organVolumeIndex spleen": 105.2,
		"aortaSurfaceIndex": 18.9, "aortaHeightIndex": 21.2, "muscleIndex": 50, "visceralFatIndex": 34.6,
	} {
		if v, ok := got[name]; !ok || v.Value != want || v.Unit != dicomReportCatalog[v.Name].unit || v.Formula == "" {
			t.Errorf("%s: %+v, want %g", name, v, want)
		}
	}
	if len(values) != 9 {
		t.Errorf("%d values", len(values))
	}
	if v := got["ageYears"]; v.Uncertainty.PlusMinus != 1 {
		t.Errorf("%+v", v)
	}
	muscle := got["muscleIndex"]
	if muscle.Uncertainty.PlusMinus != 5 || muscle.LowerBound || !got["visceralFatIndex"].LowerBound || len(muscle.Inputs) != 2 ||
		muscle.Inputs[0].Kind != dicomInputStated || muscle.Inputs[0].Source != dicomSourceClinician || *muscle.Inputs[0].MeasuredDaysFromStudy != -517 ||
		muscle.Inputs[1].Kind != dicomInputMeasured || muscle.Inputs[1].Value != 144.5 {
		t.Errorf("%+v", muscle)
	}

	values, missing = personAt([]dicomFactEntry{height}, "", at).derive(measured)
	if len(values) != 3 || !slices.Equal(missing[dicomFactBirthYear], []string{dicomDerivedAge}) ||
		!slices.Equal(missing[dicomMetaPatientWeight], []string{"bodyMassIndex", "bodySurfaceAreaM2", "organVolumeIndex", "aortaSurfaceIndex"}) {
		t.Errorf("%+v %v", values, missing)
	}
	limits := missingFacts(missing)
	if len(limits) != 2 || limits[0] != "Not calculated, because the report needs patientBirthYear: ageYears." {
		t.Errorf("%q", limits)
	}
	// A year of birth after the study gives no age.
	if values, _ = personAt([]dicomFactEntry{clinician(dicomFactBirthYear, "", 2025)}, "", at).derive(nil); len(values) != 0 {
		t.Errorf("%+v", values)
	}
}

func TestDicomFactsOfABrokenStore(t *testing.T) {
	s := facServer(t)
	made := facSet(t, s, `{"fact":"diabetes","answer":"no"}`, http.StatusOK)
	key := facOne(t, made.Facts, "diabetes", dicomSourceClinician).Key
	evtBreak(t, s, key)
	hisGet[map[string]any](t, s, "facts", "subjectId=S1", http.StatusInternalServerError)
	hisGet[map[string]any](t, s, "facts/needed", "subjectId=S1", http.StatusInternalServerError)
	hisGet[map[string]any](t, s, "history", "subjectId=S1", http.StatusInternalServerError)
	hisPost[map[string]any](t, s, "facts/set", `"subjectId":"S1","facts":[{"fact":"diabetes","answer":"yes"}]`, http.StatusInternalServerError)
	study, err := s.loadDocByRef("docs", "dicom/"+revFirst, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.addPatient("docs", newDicomReport(study), study); err == nil {
		t.Error("a report without the facts it could not read")
	}
	if err := s.setFact(cancelledContext(t), "docs", []storage.Doc{*study}, key, dicomFactValue{Fact: "diabetes", Answer: "no"}); err == nil {
		t.Error("a fact for a caller who left")
	}
	// An earlier version that cannot be read.
	addTestDoc(t, s, "docs", key, dicomDocumentLang, "x", map[string][]string{
		metaKind: {dicomKindFact}, dicomMetaSubjectID: {"S1"}, dicomMetaClinicalRecord: {`{"fact":"diabetes","answer":"no"}`}})
	hisGet[map[string]any](t, s, "facts", "subjectId=S1&history=true", http.StatusInternalServerError)
}

// facAll are facts of every sort for the subject of hisServer.
const facAll = `{"fact":"patientBirthYear","value":1980},{"fact":"patientSex","answer":"F"},{"fact":"spleenRemoved","answer":"no"},{"fact":"stoneDisease","answer":"yes","year":2012},` +
	`{"fact":"patientHeightM","date":"2020-02-03","value":1.7},{"fact":"patientWeightKg","date":"2025-01-20","value":76.5}`

func TestDicomReportAndHistoryUseFacts(t *testing.T) {
	s, _ := hisServer(t)
	before := repOf(t, s, "")
	if before.Patient == nil || len(before.Patient.Derived) != 0 || !slices.ContainsFunc(before.Limits, func(l string) bool {
		return strings.HasPrefix(l, dicomLimitNoFact+dicomMetaPatientHeight+": bodyMassIndex, bodySurfaceAreaM2, organVolumeIndex")
	}) {
		t.Errorf("%+v %q", before.Patient, before.Limits)
	}
	facSet(t, s, facAll, http.StatusOK)

	r := repOf(t, s, "")
	if r.Study.PatientSex != "F" || r.Study.PatientAgeBand != "45-49" || *r.Study.PatientHeightM != 1.7 || len(r.Patient.Facts) != 6 {
		t.Errorf("%+v %+v", r.Study, r.Patient.Facts)
	}
	names := func(list []dicomDerived) (out []string) {
		for _, v := range list {
			out = append(out, strings.TrimSpace(v.Name+" "+v.At))
		}
		return out
	}
	if got := names(r.Patient.Derived); !slices.Contains(got, "ageYears") || !slices.Contains(got, "organVolumeIndex left kidney") {
		t.Errorf("%v", got)
	}
	allOf(t, "text", r.text(), "\nPatient\n", "Is stone disease known? yes, 2012, from a clinician", "left kidney, volume over body surface area: ", " ml (measured)", "height 1.7 m (stated)", " days from the study")

	hidden := repOf(t, s, "&deidentify=true")
	text := hisJSON(hidden)
	if hidden.Study.PatientAgeBand != "45-49" || slices.Contains(names(hidden.Patient.Derived), "ageYears") || !slices.Contains(names(hidden.Patient.Derived), "bodyMassIndex") {
		t.Errorf("%+v", hidden.Patient)
	}
	noneOf(t, "de-identified report", text, "patientBirthYear", "1980", "2012", "2020-02-03", "2025-01-20")

	r.withoutPerson()
	noneOf(t, "report for a model", hisJSON(r), "patient\":", "bodyMassIndex", "patientHeightM", dicomLimitNoFact)

	h := hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)
	if len(h.Patient.Facts) != 6 || len(h.Patient.Studies) != 2 || h.Patient.Studies[1].PatientAgeBand != "45-49" || h.Patient.Facts[0].CreatedBy != "alice" ||
		!slices.Contains(names(h.Patient.Studies[1].Derived), "organVolumeIndex leftKidney") {
		t.Errorf("%+v", h.Patient)
	}
	h = hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1&deidentify=true", http.StatusOK)
	noneOf(t, "de-identified history", hisJSON(h.Patient), "patientBirthYear", "1980", "2012", "2020-02-03", "2025-01-20", "ageYears", "alice", "dicom/")
	if h.Patient.Facts[0].DaysFromFirst == nil && h.Patient.Facts[1].DaysFromFirst == nil {
		t.Errorf("%+v", h.Patient.Facts)
	}
	args := map[string]any{"collection": "docs", "subjectId": "S1", "deidentify": false}
	noneOf(t, "history over MCP", hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_history", args)["result"]), "patientHeightM", "stoneDisease", "bodyMassIndex")
	s.Dicom.McpIdentifiers = true
	allOf(t, "history over MCP with identifiers", hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_history", args)["result"]), "patientHeightM", "stoneDisease")
}

func TestDicomPatientText(t *testing.T) {
	value, other, days := 80.0, 71.3, 0
	w := &reportText{}
	w.patient(&dicomReportPatient{
		Facts: []dicomUsedFact{{dicomFactValue: dicomFactValue{Fact: "patientWeightKg", Value: &value}, Unit: "kg", Source: dicomSourceClinician, MeasuredDaysFromStudy: &days,
			StatedInFiles: &dicomStatedValue{Value: &other}}},
		Derived: []dicomDerived{{Name: "muscleIndex", Value: 40, Unit: "cm2/m2", LowerBound: true, Formula: "area / height²"}},
	})
	allOf(t, "text", w.String(), "Weight: 80 kg, from a clinician; the files state 71.3 kg", "area of the muscles over the square of the height: 40 cm2/m2, at least; area / height²")
}
