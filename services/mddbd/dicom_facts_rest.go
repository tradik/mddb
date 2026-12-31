package main

import "net/http"

// The routes of facts about a patient: GET /v1/dicom/facts lists them,
// GET /v1/dicom/facts/needed says which are missing, POST /v1/dicom/facts/set and
// /delete change them and need write permission. No MCP tool changes them.

// dicomFactsMax is how many facts one request can set.
const dicomFactsMax = 50

type dicomFactsRequest struct {
	Collection, SubjectID string
	// History adds the earlier versions of each fact.
	History bool
}

type dicomFactList struct {
	Collection string           `json:"collection"`
	SubjectID  string           `json:"subjectId"`
	Facts      []dicomFactEntry `json:"facts"`
	// Kinds are the facts that can be entered.
	Kinds []dicomFactKind `json:"kinds"`
}

type dicomFactsNeededRequest struct{ Collection, SubjectID string }

type dicomFactsSetRequest struct {
	Collection string           `json:"collection"`
	SubjectID  string           `json:"subjectId"`
	Facts      []dicomFactValue `json:"facts"`
}

type dicomFactDeleteRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

func (q *dicomFactsRequest) collectionName() string       { return q.Collection }
func (q *dicomFactsNeededRequest) collectionName() string { return q.Collection }
func (q *dicomFactsSetRequest) collectionName() string    { return q.Collection }
func (q *dicomFactDeleteRequest) collectionName() string  { return q.Collection }

func (*dicomFactsRequest) action() string       { return "facts" }
func (*dicomFactsNeededRequest) action() string { return "facts.needed" }
func (*dicomFactsSetRequest) action() string    { return "facts.set" }
func (*dicomFactDeleteRequest) action() string  { return "facts.delete" }

func (q *dicomFactsRequest) validate() error { return checkDicomSubjectOf(q.Collection, q.SubjectID) }

func (q *dicomFactsNeededRequest) validate() error {
	return checkDicomSubjectOf(q.Collection, q.SubjectID)
}

func (q *dicomFactDeleteRequest) validate() error { return checkDicomSeries(q.Collection, q.Key) }

func (q *dicomFactsSetRequest) validate() error {
	if err := checkDicomSubjectOf(q.Collection, q.SubjectID); err != nil {
		return err
	}
	if len(q.Facts) == 0 || len(q.Facts) > dicomFactsMax {
		return dicomInvalid("facts must have 1 to %d entries", dicomFactsMax)
	}
	seen := map[string]bool{}
	for i := range q.Facts {
		if err := q.Facts[i].check(); err != nil {
			return err
		}
		of := q.Facts[i].Fact + "/" + q.Facts[i].Date
		if seen[of] {
			return dicomInvalid("%s is given twice", q.Facts[i].Fact)
		}
		seen[of] = true
	}
	return nil
}

func (s *Server) handleDicomFacts(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomFactsRequest, *dicomFactList]{
		method: http.MethodGet, run: s.dicomFacts, write: writeDicomJSON[*dicomFactList],
		decode: func(r *http.Request) (*dicomFactsRequest, error) {
			query := r.URL.Query()
			history, err := dicomFlag(query, "history")
			return &dicomFactsRequest{query.Get("collection"), query.Get("subjectId"), history}, err
		},
	})
}

func (s *Server) handleDicomFactsNeeded(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomFactsNeededRequest, *dicomFactsNeeded]{
		method: http.MethodGet, run: s.dicomFactsNeeded, write: writeDicomJSON[*dicomFactsNeeded],
		decode: func(r *http.Request) (*dicomFactsNeededRequest, error) {
			query := r.URL.Query()
			return &dicomFactsNeededRequest{query.Get("collection"), query.Get("subjectId")}, nil
		},
	})
}

func (s *Server) handleDicomFactsSet(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomFactsSet, writeDicomJSON[*dicomFactList])
}

func (s *Server) handleDicomFactDelete(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomFactDelete, writeDicomJSON[*dicomEntryDeleted])
}
