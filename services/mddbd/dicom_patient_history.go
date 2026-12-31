package main

import (
	"context"
	"net/http"
)

// GET /v1/dicom/history and the dicom_history tool: one subject's studies,
// findings, decisions and clinical events in order of time. It measures nothing:
// it shows what is stored or still kept in memory, and says what nobody has
// analysed yet.

// The values of dicomHistoryEntry.Type.
const (
	dicomEntryStudy       = "study"
	dicomEntryEvent       = "event"
	dicomEntryDecision    = "decision"
	dicomEntryConclusion  = "conclusion"
	dicomEntryExplanation = "explanation"
	dicomEntryCalculation = "calculation"
)

// The states of something at a date, beside those of the place of a focus.
const (
	dicomStateMeasured    = "measured"
	dicomStateStale       = "stale" // the series changed after the outline was made
	dicomStateNotAnalysed = "notAnalysed"
)

const dicomHistoryDisclaimer = "What is stored and entered about this patient, for a clinician to assess. " +
	"Not analysed means that there is no measurement yet; it says nothing about what the scan shows."

type dicomHistoryRequest struct {
	Collection string `json:"collection"`
	SubjectID  string `json:"subjectId"`
	// Deidentify leaves out the subject, keys, dates, names of users and notes,
	// and counts days from the first entry.
	Deidentify *bool `json:"deidentify,omitempty"`
}

func (q *dicomHistoryRequest) collectionName() string { return q.Collection }
func (*dicomHistoryRequest) action() string           { return "history" }
func (q *dicomHistoryRequest) validate() error        { return checkDicomSubjectOf(q.Collection, q.SubjectID) }

func (s *Server) handleDicomHistory(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomHistoryRequest, *dicomPatientHistory]{
		method: http.MethodGet, run: s.dicomPatientHistory, write: writeDicomJSON[*dicomPatientHistory],
		decode: decodeDicomHistory,
	})
}

func decodeDicomHistory(r *http.Request) (*dicomHistoryRequest, error) {
	query := r.URL.Query()
	deidentify, err := dicomFlag(query, "deidentify")
	return &dicomHistoryRequest{query.Get("collection"), query.Get("subjectId"), &deidentify}, err
}

func (s *Server) dicomPatientHistory(ctx context.Context, q *dicomHistoryRequest) (*dicomPatientHistory, error) {
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	b, err := s.newHistoryBuilder(ctx, q, studies)
	if err != nil {
		return nil, err
	}
	b.addStudies(ctx)
	b.addOrgans()
	b.addPatient()
	b.addFollowed(ctx)
	b.addFocusMasks()
	b.addDecisions()
	b.addPlaces()
	b.addTexts()
	b.addEvents()
	b.addCalculations()
	b.inOrder()
	if q.Deidentify != nil && *q.Deidentify {
		b.out.deidentify(studies)
	}
	return b.out, ctx.Err()
}
