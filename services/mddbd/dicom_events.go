package main

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"mddb/internal/hypotheses"
	"mddb/internal/locate"
)

// Clinical events: what happened to a subject outside the scans, as a clinician
// enters it. dicom_events_store.go keeps them, dicom_events_rest.go serves them.

// The kinds of an event beside the treatments of package hypotheses.
const (
	dicomEventSymptom    = "symptom"
	dicomEventProcedure  = "procedure"
	dicomEventLaboratory = "laboratory"
	dicomEventMedication = "medication"
	dicomEventDiagnosis  = "diagnosisByClinician"
	dicomEventOther      = "other"
)

// How exactly the date of an event is known.
const (
	dicomPrecisionDay   = "day"
	dicomPrecisionMonth = "month"
	dicomPrecisionYear  = "year"
)

const (
	dicomEventMaxNote   = 2000 // characters
	dicomEventFirstYear = 1900
	dicomSideLeft       = "left"
	dicomSideRight      = "right"
	dicomSideBoth       = "both"
)

var (
	// dicomStoneEvents are those the comparison of explanations reads.
	dicomStoneEvents = []string{hypotheses.EventShockWave, hypotheses.EventUreteroscopy, hypotheses.EventPercutaneous,
		hypotheses.EventSpontaneousPassage, hypotheses.EventNone}
	dicomTreatments = dicomStoneEvents[:3]
	dicomEventKinds = append(slices.Clone(dicomStoneEvents), dicomEventSymptom, dicomEventProcedure, dicomEventLaboratory,
		dicomEventMedication, dicomEventDiagnosis, dicomEventOther, dicomEventNote, dicomEventResult)
	dicomEventSides = []string{dicomSideLeft, dicomSideRight, dicomSideBoth}
	// dicomEventOrgans are the organs the server finds, and others by name.
	dicomEventOrgans = append(func() (names []string) {
		for _, organ := range locate.Organs() {
			names = append(names, string(organ))
		}
		return names
	}(), "kidney", "ureter", "bladder", "aorta", "spine", "lung", "heart", "bowel", "other")
	// dicomEventTests are what a laboratory value is of. The list keeps typed text
	// out of what is given on without the note.
	dicomEventTests = []string{"creatinine", "egfr", "urea", "uricAcid", "calcium", "phosphate", "magnesium", "sodium", "potassium",
		"parathyroidHormone", "vitaminD", "crp", "leukocytes", "haemoglobin", "glucose", "bilirubin", "alt", "ast", "psa",
		"urinePh", "urineVolume", "urineCalcium", "urineOxalate", "urineCitrate", "urineUricAcid", "urineSodium", "stoneAnalysis", "other"}
	dicomEventUnits = []string{"mg/dL", "g/dL", "g/L", "mg/L", "µg/L", "ng/L", "ng/mL", "pg/mL", "mmol/L", "µmol/L", "nmol/L", "pmol/L",
		"mEq/L", "U/L", "IU/L", "10^9/L", "mL/min", "mL/min/1.73m2", "mg/24h", "g/24h", "mmol/24h", "L/24h", "mL/24h", "%", "1"}
	dicomEventDate = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2})?)?$`)
)

// dicomEventFields are what the clinician enters.
type dicomEventFields struct {
	// Date is YYYY-MM-DD, or YYYY-MM or YYYY when no more is known.
	Date string `json:"date"`
	Kind string `json:"kind"`
	Side string `json:"side,omitempty"`
	// Organ is one of dicomEventOrgans.
	Organ string `json:"organ,omitempty"`
	// Finding is the key of a finding or a mask the event belongs to.
	Finding string `json:"finding,omitempty"`
	// Study and Event are the keys of what the entry belongs to: a note made after a
	// scan or a procedure names it here.
	Study string `json:"study,omitempty"`
	Event string `json:"event,omitempty"`
	// ClearedConfirmedByImaging is yes, no or unknown: a scan after a treatment
	// showed no stone.
	ClearedConfirmedByImaging string `json:"clearedConfirmedByImaging,omitempty"`
	// Test, Value and Unit are a laboratory value.
	Test  string   `json:"test,omitempty"`
	Value *float64 `json:"value,omitempty"`
	Unit  string   `json:"unit,omitempty"`
	// Examination is one of dicomExaminations; a result has Items, a Conclusion, or
	// both.
	Examination string            `json:"examination,omitempty"`
	Items       []dicomResultItem `json:"items,omitempty"`
	Conclusion  string            `json:"conclusion,omitempty"`
	// Note is free text and may name a person.
	Note string `json:"note,omitempty"`
}

// checkPicked refuses a value that is not in the list of its field.
func (f *dicomEventFields) checkPicked() error {
	for _, field := range []struct {
		name, value string
		allowed     []string
		needed      bool
	}{
		{"kind", f.Kind, dicomEventKinds, true},
		{"side", f.Side, dicomEventSides, false},
		{"organ", f.Organ, dicomEventOrgans, false},
		{"clearedConfirmedByImaging", f.ClearedConfirmedByImaging, []string{hypotheses.ClearedYes, hypotheses.ClearedNo, hypotheses.ClearedUnknown}, false},
		{"test", f.Test, dicomEventTests, f.Kind == dicomEventLaboratory},
		{"unit", f.Unit, dicomEventUnits, f.Value != nil},
		{"examination", f.Examination, dicomExaminations, f.Kind == dicomEventResult},
	} {
		if (field.needed || field.value != "") && !slices.Contains(field.allowed, field.value) {
			return dicomInvalid("%s must be one of %s", field.name, strings.Join(field.allowed, ", "))
		}
	}
	return nil
}

// check refuses fields that say nothing or contradict each other.
func (f *dicomEventFields) check() error {
	from, _, precision := dicomEventPeriod(f.Date)
	if precision == "" || from.Year() < dicomEventFirstYear || from.After(time.Now().UTC().AddDate(0, 0, 1)) {
		return dicomInvalid("date must be a past date, written YYYY-MM-DD, YYYY-MM or YYYY")
	}
	if err := f.checkPicked(); err != nil {
		return err
	}
	if (f.Test != "" || f.Value != nil || f.Unit != "") && f.Kind != dicomEventLaboratory {
		return dicomInvalid("test, value and unit belong to the kind %s", dicomEventLaboratory)
	}
	if f.ClearedConfirmedByImaging != "" && !slices.Contains(dicomStoneEvents[:4], f.Kind) {
		return dicomInvalid("clearedConfirmedByImaging belongs to a treatment or a passage")
	}
	if organSide := dicomOrganSide(f.Organ); organSide != "" && f.Side != "" && f.Side != organSide {
		return dicomInvalid("side and organ contradict each other")
	}
	if err := checkDicomLength("note", f.Note, dicomEventMaxNote); err != nil {
		return err
	}
	if f.Note = cleanModelText(f.Note); f.Note == "" && f.Kind == dicomEventNote {
		return dicomInvalid("a note needs a text in note")
	}
	return cmp.Or(f.checkResult(), checkDicomText("finding", f.Finding, dicomMaxMaskKeyLength, false),
		checkDicomText("study", f.Study, dicomMaxKeyLength, false), checkDicomText("event", f.Event, dicomMaxKeyLength, false))
}

// dicomEventPeriod is the first and the last day an entered date can mean.
// precision is empty for one that cannot be read.
func dicomEventPeriod(date string) (from, to time.Time, precision string) {
	if !dicomEventDate.MatchString(date) {
		return from, to, ""
	}
	layout, years, months := time.DateOnly, 0, 0
	switch precision = dicomPrecisionDay; len(date) {
	case len("2006"):
		layout, precision, years = "2006", dicomPrecisionYear, 1
	case len("2006-01"):
		layout, precision, months = "2006-01", dicomPrecisionMonth, 1
	}
	from, err := time.Parse(layout, date)
	if err != nil {
		return from, to, ""
	}
	if to = from; precision != dicomPrecisionDay {
		to = from.AddDate(years, months, -1)
	}
	return from, to, precision
}

// dicomOrganSide is the side of an organ of a pair, empty for others.
func dicomOrganSide(organ string) string {
	if !slices.Contains(locate.Organs(), locate.Organ(organ)) {
		return ""
	}
	switch {
	case strings.HasPrefix(organ, dicomSideLeft):
		return dicomSideLeft
	case strings.HasPrefix(organ, dicomSideRight):
		return dicomSideRight
	}
	return ""
}

// dicomOtherSide is the same organ on the other side, empty for one that is no
// pair.
func dicomOtherSide(organ string) string {
	switch side := dicomOrganSide(organ); side {
	case dicomSideLeft:
		return dicomSideRight + strings.TrimPrefix(organ, side)
	case dicomSideRight:
		return dicomSideLeft + strings.TrimPrefix(organ, side)
	}
	return ""
}

// dicomEventRecord is the entry as it is stored. Every change is a revision of
// the document.
type dicomEventRecord struct {
	dicomEventFields

	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	ChangedBy string `json:"changedBy,omitempty"`
	ChangedAt int64  `json:"changedAt,omitempty"`
}

// dicomEvent is an event in an answer.
type dicomEvent struct {
	Key       string `json:"key"`
	SubjectID string `json:"subjectId"`
	// DatePrecision is day, month or year.
	DatePrecision string `json:"datePrecision"`
	// CreatedBy and ChangedBy are user names, absent on a server without
	// authentication; the times are in Unix seconds.
	dicomEventRecord

	// Revision names this version; send it with a change to have the change
	// refused when somebody else was faster.
	Revision string `json:"revision"`
	// Attachments are the files added to it (dicom_attachments.go).
	Attachments []dicomAttachment `json:"attachments,omitempty"`
	// Versions are the earlier ones, the latest first; only with history=true.
	Versions []dicomEventRecord `json:"versions,omitempty"`
}

// compareEvents orders by the first day an event can have happened on, then
// key.
func compareEvents(a, b dicomEvent) int {
	return cmp.Or(strings.Compare(a.firstDay(), b.firstDay()), strings.Compare(a.Key, b.Key))
}

func (e *dicomEvent) firstDay() string {
	from, _, _ := dicomEventPeriod(e.Date)
	return from.Format(time.DateOnly)
}
