package main

import (
	"net/http"
	"slices"
	"strings"
)

// The routes of clinical events: GET /v1/dicom/events lists those of a subject,
// POST /v1/dicom/events/add, /update and /delete change them and need write
// permission. No MCP tool changes them.

// dicomEventMaxBody is what the body of a request may have: the longest entry,
// escaped.
const dicomEventMaxBody = 256 << 10

type dicomEventsRequest struct {
	Collection, SubjectID string
	// History adds the earlier versions of each event.
	History bool
	// Kind leaves out the events of other kinds.
	Kind string
}

type dicomEventList struct {
	Collection string       `json:"collection"`
	SubjectID  string       `json:"subjectId"`
	Events     []dicomEvent `json:"events"`
}

type dicomEventAddRequest struct {
	Collection string `json:"collection"`
	SubjectID  string `json:"subjectId"`
	dicomEventFields
}

// dicomEventUpdateRequest replaces all fields of an event.
type dicomEventUpdateRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	// Revision is that of the version the change was made from; optional.
	Revision string `json:"revision,omitempty"`
	dicomEventFields
}

type dicomEventDeleteRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

func (q *dicomEventsRequest) collectionName() string      { return q.Collection }
func (q *dicomEventAddRequest) collectionName() string    { return q.Collection }
func (q *dicomEventUpdateRequest) collectionName() string { return q.Collection }
func (q *dicomEventDeleteRequest) collectionName() string { return q.Collection }

func (*dicomEventsRequest) action() string      { return "events" }
func (*dicomEventAddRequest) action() string    { return "events.add" }
func (*dicomEventUpdateRequest) action() string { return "events.update" }
func (*dicomEventDeleteRequest) action() string { return "events.delete" }

// checkDicomSubjectOf checks the two parameters that name a subject.
func checkDicomSubjectOf(collection, subjectID string) error {
	if collection == "" {
		return dicomInvalid("missing collection")
	}
	return checkDicomSubject(subjectID, "", "", false)
}

func (q *dicomEventsRequest) validate() error {
	if q.Kind != "" && !slices.Contains(dicomEventKinds, q.Kind) {
		return dicomInvalid("kind must be one of %s", strings.Join(dicomEventKinds, ", "))
	}
	return checkDicomSubjectOf(q.Collection, q.SubjectID)
}

func (q *dicomEventAddRequest) validate() error {
	if err := checkDicomSubjectOf(q.Collection, q.SubjectID); err != nil {
		return err
	}
	return q.check()
}

func (q *dicomEventUpdateRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	return q.check()
}

func (q *dicomEventDeleteRequest) validate() error { return checkDicomSeries(q.Collection, q.Key) }

func (s *Server) handleDicomEvents(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomEventsRequest, *dicomEventList]{
		method: http.MethodGet, run: s.dicomEvents, write: writeDicomJSON[*dicomEventList],
		decode: func(r *http.Request) (*dicomEventsRequest, error) {
			query := r.URL.Query()
			history, err := dicomFlag(query, "history")
			return &dicomEventsRequest{query.Get("collection"), query.Get("subjectId"), history, query.Get("kind")}, err
		},
	})
}

func (s *Server) handleDicomEventAdd(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomEventAdd, writeDicomCreated[*dicomEvent])
}

func (s *Server) handleDicomEventUpdate(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomEventUpdate, writeDicomJSON[*dicomEvent])
}

func (s *Server) handleDicomEventDelete(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomEventDelete, writeDicomJSON[*dicomEntryDeleted])
}
