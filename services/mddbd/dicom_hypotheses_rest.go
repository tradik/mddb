package main

import (
	"context"
	"net/http"
	"slices"
	"time"

	"mddb/internal/hypotheses"
)

// The routes of the comparison of explanations: POST /v1/dicom/hypotheses works
// one out and stores it on request, GET /v1/dicom/hypotheses/stored lists the
// stored ones, and GET /v1/dicom/hypotheses/scenarios says what can be asked.

type dicomStoredHypothesesRequest struct {
	Collection, SubjectID string
	// Key narrows the list to one calculation.
	Key string
}

type dicomStoredHypotheses struct {
	Collection string                  `json:"collection"`
	SubjectID  string                  `json:"subjectId"`
	Hypotheses []dicomStoredHypothesis `json:"hypotheses"`
}

// dicomScenariosRequest is empty: the scenarios are the same for everybody.
type dicomScenariosRequest struct{}

type dicomScenarios struct {
	Scenarios []hypotheses.Scenario `json:"scenarios"`
	Statement string                `json:"statement"`
	Method    string                `json:"method"`
}

func (q *dicomStoredHypothesesRequest) collectionName() string { return q.Collection }
func (*dicomStoredHypothesesRequest) action() string           { return "hypotheses.stored" }
func (q *dicomStoredHypothesesRequest) validate() error {
	if err := checkDicomSubjectOf(q.Collection, q.SubjectID); err != nil {
		return err
	}
	return checkDicomText("key", q.Key, dicomMaxMaskKeyLength, false)
}

func (*dicomScenariosRequest) collectionName() string { return "" }
func (*dicomScenariosRequest) action() string         { return "hypotheses.scenarios" }
func (*dicomScenariosRequest) validate() error        { return nil }

func (s *Server) handleDicomHypotheses(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(dicomSegmentDeadline + dicomSegmentAnswerTime))
	r.Body = http.MaxBytesReader(w, r.Body, dicomEventMaxBody)
	serveDicom(s, w, r, dicomEndpoint[*dicomHypothesesRequest, *dicomHypothesesResponse]{
		method: http.MethodPost, run: s.dicomHypotheses, write: writeDicomJSON[*dicomHypothesesResponse],
		decode: func(r *http.Request) (*dicomHypothesesRequest, error) {
			req := &dicomHypothesesRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

func (s *Server) handleDicomStoredHypotheses(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomStoredHypothesesRequest, *dicomStoredHypotheses]{
		method: http.MethodGet, run: s.dicomStoredHypotheses, write: writeDicomJSON[*dicomStoredHypotheses],
		decode: func(r *http.Request) (*dicomStoredHypothesesRequest, error) {
			query := r.URL.Query()
			return &dicomStoredHypothesesRequest{query.Get("collection"), query.Get("subjectId"), query.Get("key")}, nil
		},
	})
}

func (s *Server) dicomStoredHypotheses(ctx context.Context, q *dicomStoredHypothesesRequest) (*dicomStoredHypotheses, error) {
	if _, err := s.subjectStudies(ctx, q.Collection, q.SubjectID); err != nil {
		return nil, err
	}
	list, err := s.hypothesesOf(q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	if q.Key != "" {
		list = slices.DeleteFunc(list, func(h dicomStoredHypothesis) bool { return h.Key != q.Key })
	}
	return &dicomStoredHypotheses{q.Collection, q.SubjectID, list}, nil
}

func (s *Server) handleDicomScenarios(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomScenariosRequest, *dicomScenarios]{
		method: http.MethodGet, anyCollection: true, write: writeDicomJSON[*dicomScenarios],
		decode: func(*http.Request) (*dicomScenariosRequest, error) { return &dicomScenariosRequest{}, nil },
		run: func(context.Context, *dicomScenariosRequest) (*dicomScenarios, error) {
			return &dicomScenarios{hypotheses.Scenarios(), hypotheses.Statement, hypotheses.Method}, nil
		},
	})
}
