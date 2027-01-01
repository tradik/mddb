package main

import (
	"slices"
	"strings"
	"time"
)

// Facts about a patient that a reader of measurements needs, such as the height
// or a removed spleen. A clinician enters them; the sex, the age band, the weight
// and the height can also come from the files (dicom_demographics.go). Both are
// kept, and what the clinician entered is used (dicom_facts_person.go).

// dicomFactKind describes a fact. A new one needs a row in dicomFactKinds and
// nothing else.
type dicomFactKind struct {
	Fact     string `json:"fact"`
	Question string `json:"question"`
	Unit     string `json:"unit,omitempty"`
	// Dated: it changes, and every entry has the day it was taken.
	Dated bool `json:"dated"`
	// MaxDays is how far from a study an entry may lie to be used without a warning.
	MaxDays int `json:"maxDays,omitempty"`
	// Low and High limit a number; Answers are the values of any other fact.
	Low     float64  `json:"low,omitempty"`
	High    float64  `json:"high,omitempty"`
	Answers []string `json:"answers,omitempty"`
	// HasYear: the year it happened may be given.
	HasYear bool `json:"hasYear"`
	// Optional facts are not asked for.
	Optional bool `json:"optional"`

	digits int
}

const (
	dicomFactBirthYear = "patientBirthYear"
	dicomFactWaist     = "patientWaistCm"

	dicomFactYes     = "yes"
	dicomFactNo      = "no"
	dicomFactUnknown = "unknown"

	// dicomFactNearDays: a weight says little about a scan made half a year later.
	dicomFactNearDays = 180
	// dicomAdultAge: until then the height changes like the weight.
	dicomAdultAge = 20
)

func dicomFactFlag(fact, question string) dicomFactKind {
	return dicomFactKind{Fact: fact, Question: question, Answers: []string{dicomFactYes, dicomFactNo, dicomFactUnknown}, HasYear: true}
}

// dicomFactKinds has every fact. The limits are those of the import.
var dicomFactKinds = []dicomFactKind{
	{Fact: dicomMetaPatientSex, Question: "Sex (F, M, or O for other)", Answers: dicomSexes},
	{Fact: dicomFactBirthYear, Question: "Year of birth", Low: dicomEventFirstYear, High: 9999},
	{Fact: dicomMetaPatientHeight, Question: "Height", Unit: "m", Dated: true, Low: 0.2, High: 2.6, digits: 2},
	{Fact: dicomMetaPatientWeight, Question: "Weight", Unit: "kg", Dated: true, MaxDays: dicomFactNearDays, Low: 0.3, High: 400, digits: 1},
	{Fact: dicomFactWaist, Question: "Waist circumference", Unit: "cm", Dated: true, MaxDays: dicomFactNearDays, Low: 20, High: 300, digits: 1, Optional: true},
	dicomFactFlag("singleKidney", "Does the patient have a single kidney?"),
	dicomFactFlag("kidneySurgery", "Was a kidney operated on?"),
	dicomFactFlag("gallbladderRemoved", "Was the gallbladder removed?"),
	dicomFactFlag("spleenRemoved", "Was the spleen removed?"),
	dicomFactFlag("spineSurgery", "Was the spine operated on, or are there implants in it?"),
	dicomFactFlag("vascularGraft", "Is there a graft or a stent in the aorta or the iliac arteries?"),
	dicomFactFlag("stoneDisease", "Is stone disease known?"),
	dicomFactFlag("diabetes", "Is diabetes known?"),
	dicomFactFlag("longTermSteroids", "Are or were steroids taken for a long time?"),
	{Fact: "smoking", Question: "Does the patient smoke? The year is that of stopping", Answers: []string{"never", "former", "current", dicomFactUnknown}, HasYear: true},
}

func dicomFactKindOf(fact string) *dicomFactKind {
	if i := slices.IndexFunc(dicomFactKinds, func(k dicomFactKind) bool { return k.Fact == fact }); i >= 0 {
		return &dicomFactKinds[i]
	}
	return nil
}

// dicomFactValue is a fact as it is entered.
type dicomFactValue struct {
	Fact string `json:"fact"`
	// Date is the day a dated fact was taken, YYYY-MM-DD.
	Date string `json:"date,omitempty"`
	// A fact has a Value, a number in the unit of its kind, or an Answer.
	Value  *float64 `json:"value,omitempty"`
	Answer string   `json:"answer,omitempty"`
	Year   *int     `json:"year,omitempty"`
}

// dicomUnknownFact refuses a name that is no fact.
func dicomUnknownFact() error {
	names := make([]string, len(dicomFactKinds))
	for i := range dicomFactKinds {
		names[i] = dicomFactKinds[i].Fact
	}
	return dicomInvalid("fact must be one of %s", strings.Join(names, ", "))
}

// check refuses what the kind does not allow, and rounds the value.
func (v *dicomFactValue) check() error {
	kind := dicomFactKindOf(v.Fact)
	if kind == nil {
		return dicomUnknownFact()
	}
	today := time.Now().UTC().AddDate(0, 0, 1)
	day, _, precision := dicomEventPeriod(v.Date)
	switch {
	case kind.Dated && (precision != dicomPrecisionDay || day.Year() < dicomEventFirstYear || day.After(today)):
		return dicomInvalid("%s needs the day it was taken in date, written YYYY-MM-DD and not in the future", kind.Fact)
	case !kind.Dated && v.Date != "":
		return dicomInvalid("%s has no date", kind.Fact)
	case v.Year != nil && (!kind.HasYear || *v.Year < dicomEventFirstYear || *v.Year > today.Year()):
		return dicomInvalid("year is for something that happened to the patient, from %d to this year", dicomEventFirstYear)
	case len(kind.Answers) > 0:
		if v.Value != nil || !slices.Contains(kind.Answers, v.Answer) {
			return dicomInvalid("the answer of %s must be one of %s", kind.Fact, strings.Join(kind.Answers, ", "))
		}
		return nil
	}
	high := kind.High
	if kind.Fact == dicomFactBirthYear {
		high = float64(today.Year())
	}
	if v.Answer != "" || v.Value == nil || !(*v.Value >= kind.Low && *v.Value <= high) {
		return dicomInvalid("the value of %s must be a number from %s to %s", kind.Fact, dicomNumber(kind.Low), dicomNumber(high))
	}
	v.Value = new(roundTo(*v.Value, kind.digits))
	return nil
}

// The values of dicomFactEntry.Source.
const (
	dicomSourceClinician = "clinician"
	dicomSourceDicom     = "dicom"
)

// dicomAuthor is who entered something and when. The names are absent on a
// server without authentication; the times are in Unix seconds.
type dicomAuthor struct {
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	ChangedBy string `json:"changedBy,omitempty"`
	ChangedAt int64  `json:"changedAt,omitempty"`
}

// dicomFactRecord is a fact as it is stored.
type dicomFactRecord struct {
	dicomFactValue
	dicomAuthor
}

// dicomFactEntry is a fact in an answer.
type dicomFactEntry struct {
	// Source is clinician, or dicom for what the files of StudyKey state.
	Source   string `json:"source"`
	Key      string `json:"key,omitempty"`
	StudyKey string `json:"studyKey,omitempty"`
	dicomFactRecord

	// Versions are the earlier ones, the latest first; only with history=true.
	Versions []dicomFactRecord `json:"versions,omitempty"`
}
