package main

import (
	"mddb/internal/hypotheses"
	"mddb/internal/stats"
)

// The answer of GET /v1/dicom/history.

type dicomPatientHistory struct {
	// Collection and SubjectID are absent from a de-identified answer.
	Collection   string `json:"collection,omitempty"`
	SubjectID    string `json:"subjectId,omitempty"`
	Deidentified bool   `json:"deidentified"`
	// StudiesTotal counts the studies, Truncated says that the oldest are left
	// out.
	StudiesTotal int  `json:"studiesTotal"`
	Truncated    bool `json:"truncated"`
	// Entries are in order of date, the oldest first; those without a date come
	// first.
	Entries  []dicomHistoryEntry   `json:"entries"`
	Organs   []dicomHistoryOrgan   `json:"organs"`
	Findings []dicomHistoryFinding `json:"findings"`
	// Patient is absent for an MCP client that may not have facts about patients.
	Patient *dicomHistoryPatient `json:"patient,omitempty"`

	Disclaimer string `json:"disclaimer"`
}

// dicomHistoryEntry is one thing that happened. The field named like Type has the
// rest of it.
type dicomHistoryEntry struct {
	Type string `json:"type"`
	// Ref names the entry within the answer.
	Ref string `json:"ref"`
	// Date is YYYY-MM-DD, or shorter for an event with a DatePrecision of month or
	// year, whose days count from the first day it can have been.
	Date              string `json:"date,omitempty"`
	DatePrecision     string `json:"datePrecision,omitempty"`
	DaysFromFirst     *int   `json:"daysFromFirst,omitempty"`
	DaysSincePrevious *int   `json:"daysSincePrevious,omitempty"`

	Study       *dicomHistoryStudy       `json:"study,omitempty"`
	Event       *dicomHistoryEvent       `json:"event,omitempty"`
	Decision    *dicomHistoryDecision    `json:"decision,omitempty"`
	Conclusion  *dicomHistoryConclusion  `json:"conclusion,omitempty"`
	Explanation *dicomHistoryExplanation `json:"explanation,omitempty"`
	Calculation *dicomHistoryCalculation `json:"calculation,omitempty"`

	day string // Date, or the first day it can mean
}

type dicomHistoryStudy struct {
	Key      string               `json:"key,omitempty"`
	Modality string               `json:"modality,omitempty"`
	BodyPart string               `json:"bodyPart,omitempty"`
	Series   []dicomHistorySeries `json:"series"`
}

type dicomHistorySeries struct {
	Key        string `json:"key,omitempty"`
	Modality   string `json:"modality,omitempty"`
	BodyPart   string `json:"bodyPart,omitempty"`
	SliceCount int    `json:"sliceCount"`
	HasPixels  bool   `json:"hasPixels"`
	// Analyses are those of the spine, the aorta and the body.
	Analyses []dicomHistoryAnalysis `json:"analyses"`
}

type dicomHistoryAnalysis struct {
	// Analysis is spine, aorta or body, State measured or notAnalysed.
	Analysis string                `json:"analysis"`
	State    string                `json:"state"`
	Measures []dicomHistoryMeasure `json:"measures,omitempty"`
}

// dicomHistoryMeasure is a measurement under the name it has in a report.
type dicomHistoryMeasure struct {
	Name        string             `json:"name"`
	Value       float64            `json:"value"`
	Unit        string             `json:"unit,omitempty"`
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
}

// dicomHistoryEvent is a clinical event (dicom_events.go).
type dicomHistoryEvent struct {
	Key                       string   `json:"key,omitempty"`
	Kind                      string   `json:"kind"`
	Side                      string   `json:"side,omitempty"`
	Organ                     string   `json:"organ,omitempty"`
	FindingRef                string   `json:"findingRef,omitempty"`
	ClearedConfirmedByImaging string   `json:"clearedConfirmedByImaging,omitempty"`
	Test                      string   `json:"test,omitempty"`
	Value                     *float64 `json:"value,omitempty"`
	Unit                      string   `json:"unit,omitempty"`
	// StudyRef and EventRef name what the entry belongs to.
	StudyRef    string            `json:"studyRef,omitempty"`
	EventRef    string            `json:"eventRef,omitempty"`
	Examination string            `json:"examination,omitempty"`
	Items       []dicomResultItem `json:"items,omitempty"`
	// Finding, Conclusion, Note, CreatedBy and Attachments are absent from a
	// de-identified answer.
	Conclusion string `json:"conclusion,omitempty"`
	Finding    string `json:"finding,omitempty"`
	Note       string `json:"note,omitempty"`
	CreatedBy  string `json:"createdBy,omitempty"`
	// AttachmentCount stays where Attachments are left out.
	AttachmentCount int               `json:"attachmentCount,omitempty"`
	Attachments     []dicomAttachment `json:"attachments,omitempty"`
}

// dicomHistoryDecision is what a clinician decided on that day, about the finding
// FindingRef names or about Place.
type dicomHistoryDecision struct {
	Key string `json:"key,omitempty"`
	// Status is confirmed or rejected.
	Status     string             `json:"status"`
	StudyRef   string             `json:"studyRef,omitempty"`
	FindingRef string             `json:"findingRef,omitempty"`
	Place      *dicomHistoryPlace `json:"place,omitempty"`
	DecidedBy  string             `json:"decidedBy,omitempty"`
}

// dicomHistoryPlace is a place an analysis of a whole series listed for review.
type dicomHistoryPlace struct {
	Analysis string `json:"analysis"`
	// State is listed, notListed when the kept result has no such place any more, or
	// notAnalysed without a kept result.
	State string `json:"state"`
	// Name is the kind of a listed place, and what tells it from others there.
	Name string `json:"name,omitempty"`
}

// dicomHistoryConclusion refers to a conclusion, whose text is in its document.
type dicomHistoryConclusion struct {
	Key      string `json:"key,omitempty"`
	StudyRef string `json:"studyRef,omitempty"`
}

// dicomHistoryExplanation refers to an approved explanation for the patient.
type dicomHistoryExplanation struct {
	Key        string `json:"key,omitempty"`
	StudyRef   string `json:"studyRef,omitempty"`
	Language   string `json:"language,omitempty"`
	ApprovedBy string `json:"approvedBy,omitempty"`
}

// dicomHistoryCalculation is a stored comparison of explanations.
type dicomHistoryCalculation struct {
	Key          string              `json:"key,omitempty"`
	StudyRef     string              `json:"studyRef,omitempty"`
	FindingRef   string              `json:"findingRef,omitempty"`
	Organ        string              `json:"organ"`
	Scenario     string              `json:"scenario"`
	Status       string              `json:"status"`
	Explanations []dicomHistoryShare `json:"explanations"`
	Outdated     []string            `json:"outdated"`
	Statement    string              `json:"statement"`
	CreatedBy    string              `json:"createdBy,omitempty"`
}

type dicomHistoryShare struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	hypotheses.Share
}

// dicomHistoryOrgan is an organ over the studies.
type dicomHistoryOrgan struct {
	Organ string             `json:"organ"`
	Dates []dicomHistorySize `json:"dates"`
}

type dicomHistorySize struct {
	dicomHistoryAt

	// State is measured, stale or notAnalysed.
	State   string `json:"state"`
	MaskKey string `json:"maskKey,omitempty"`
	// Incomplete: the scan ends inside the organ.
	Incomplete bool     `json:"incomplete,omitempty"`
	VolumeMl   *float64 `json:"volumeMl,omitempty"`
	MeanHu     *float64 `json:"meanHu,omitempty"`
	// Uncertainty is that of volumeMl and meanHu.
	Uncertainty dicomErrors `json:"uncertainty,omitempty"`
}

// dicomHistoryAt says at which study something was seen.
type dicomHistoryAt struct {
	StudyRef      string `json:"studyRef"`
	StudyDate     string `json:"studyDate,omitempty"`
	DaysFromFirst *int   `json:"daysFromFirst,omitempty"`
}

// dicomHistoryFinding is a finding over the studies.
type dicomHistoryFinding struct {
	Ref string `json:"ref"`
	// Kind is denseFocus, densityArea, unusualRegion or liverDensity.
	Kind  string `json:"kind"`
	Organ string `json:"organ,omitempty"`
	// Position is that of a dense focus in its organ.
	Position *dicomFocusPlace `json:"position,omitempty"`
	// MaskKeys are the masks the focus is stored as.
	MaskKeys []string `json:"maskKeys,omitempty"`
	// DecisionRefs are the entries with the decisions about it.
	DecisionRefs []string             `json:"decisionRefs"`
	Dates        []dicomHistoryAtDate `json:"dates"`

	keys []string // of everything that names this finding
}

type dicomHistoryAtDate struct {
	dicomHistoryAt

	// State is detected, raisedDensity, notRaised, notAssessable, for Reason, or
	// notAnalysed.
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Centre is where it lies, or would lie, in SeriesKey.
	SeriesKey     string     `json:"seriesKey,omitempty"`
	Centre        *dicomSeed `json:"centre,omitempty"`
	MaxDiameterMm *float64   `json:"maxDiameterMm,omitempty"`
	VolumeMm3     *float64   `json:"volumeMm3,omitempty"`
	CoreHu        *float64   `json:"coreHu,omitempty"`
	// PeakHu is the highest average over 2 mm at the place.
	PeakHu      *float64    `json:"peakHu,omitempty"`
	Uncertainty dicomErrors `json:"uncertainty,omitempty"`
	// FalseMarks is how often other places of the organ are as dense.
	FalseMarks *stats.Frequency `json:"falseMarks,omitempty"`
}
