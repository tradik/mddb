package main

import (
	"context"
	"net/http"
)

// GET /v1/dicom/card: the history of a subject (dicom_patient_history.go) sorted by
// what it is about, so that a reader finds what was seen, done and noted at a
// study in one place. It holds nothing the history does not.

type dicomCardRequest struct{ dicomHistoryRequest }

func (*dicomCardRequest) action() string { return "card" }

// dicomPatientCard refers to its own parts by the refs of the history: study1,
// event2, finding1.
type dicomPatientCard struct {
	// Collection and SubjectID are absent from a de-identified card.
	Collection   string `json:"collection,omitempty"`
	SubjectID    string `json:"subjectId,omitempty"`
	Deidentified bool   `json:"deidentified"`
	StudiesTotal int    `json:"studiesTotal"`
	Truncated    bool   `json:"truncated"`
	// Facts are numbers and the sex, Flags what is answered with yes, no or unknown.
	Facts    []dicomHistoryFact    `json:"facts"`
	Flags    []dicomHistoryFact    `json:"flags"`
	Studies  []dicomCardStudy      `json:"studies"`
	Findings []dicomHistoryFinding `json:"findings"`
	// Events are what happened outside the scans, Results other examinations.
	Events  []dicomCardEvent   `json:"events"`
	Results []dicomCardResults `json:"results"`
	// Notes belong neither to a study nor to an event of the card.
	Notes        []dicomHistoryEntry `json:"notes"`
	Decisions    []dicomHistoryEntry `json:"decisions"`
	Conclusions  []dicomHistoryEntry `json:"conclusions"`
	Explanations []dicomHistoryEntry `json:"explanations"`
	Calculations []dicomHistoryEntry `json:"calculations"`
	Disclaimer   string              `json:"disclaimer"`
}

type dicomCardStudy struct {
	dicomHistoryEntry

	PatientAgeBand string             `json:"patientAgeBand,omitempty"`
	Derived        []dicomDerived     `json:"derived"`
	MissingFacts   []string           `json:"missingFacts,omitempty"`
	Organs         []dicomCardOrgan   `json:"organs"`
	Findings       []dicomCardFinding `json:"findings"`
	// Notes were made after this study, ResultRefs name the results for it.
	Notes      []dicomHistoryEntry `json:"notes"`
	ResultRefs []string            `json:"resultRefs"`
}

type dicomCardOrgan struct {
	Organ string `json:"organ"`
	dicomHistorySize
}

type dicomCardFinding struct {
	Ref   string `json:"ref"`
	Kind  string `json:"kind"`
	Organ string `json:"organ,omitempty"`
	dicomHistoryAtDate
}

// dicomCardEvent is an event or a result with what was entered about it.
type dicomCardEvent struct {
	dicomHistoryEntry

	Notes      []dicomHistoryEntry `json:"notes"`
	ResultRefs []string            `json:"resultRefs"`
}

func (s *Server) handleDicomCard(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomCardRequest, *dicomPatientCard]{
		method: http.MethodGet, run: s.dicomCard, write: writeDicomJSON[*dicomPatientCard],
		decode: func(r *http.Request) (*dicomCardRequest, error) {
			history, err := decodeDicomHistory(r)
			return &dicomCardRequest{*history}, err
		},
	})
}

func (s *Server) dicomCard(ctx context.Context, q *dicomCardRequest) (*dicomPatientCard, error) {
	history, err := s.dicomPatientHistory(ctx, &q.dicomHistoryRequest)
	if err != nil {
		return nil, err
	}
	return newDicomCard(history), nil
}

func newDicomCard(h *dicomPatientHistory) *dicomPatientCard {
	c := &dicomPatientCard{
		Collection: h.Collection, SubjectID: h.SubjectID, Deidentified: h.Deidentified, StudiesTotal: h.StudiesTotal, Truncated: h.Truncated,
		Facts: []dicomHistoryFact{}, Flags: []dicomHistoryFact{}, Studies: []dicomCardStudy{}, Findings: h.Findings, Events: []dicomCardEvent{},
		Notes: h.entered(func(v *dicomHistoryEvent) bool {
			return v.Kind == dicomEventNote && v.StudyRef == "" && v.EventRef == ""
		}),
		Results:     h.results(),
		Decisions:   h.ofType(dicomEntryDecision),
		Conclusions: h.ofType(dicomEntryConclusion), Explanations: h.ofType(dicomEntryExplanation), Calculations: h.ofType(dicomEntryCalculation),
		Disclaimer: h.Disclaimer,
	}
	for _, f := range h.Patient.Facts {
		if kind := dicomFactKindOf(f.Fact); kind != nil && kind.HasYear {
			c.Flags = append(c.Flags, f)
		} else {
			c.Facts = append(c.Facts, f)
		}
	}
	for _, e := range h.ofType(dicomEntryStudy) {
		c.Studies = append(c.Studies, h.cardStudy(e))
	}
	for _, e := range h.entered(func(v *dicomHistoryEvent) bool { return !aboutResults(v.Kind) }) {
		c.Events = append(c.Events, h.cardEvent(e))
	}
	return c
}

func (h *dicomPatientHistory) ofType(entry string) []dicomHistoryEntry {
	return h.pick(func(e *dicomHistoryEntry) bool { return e.Type == entry })
}

// entered are the entries of clinicians that fit.
func (h *dicomPatientHistory) entered(fits func(*dicomHistoryEvent) bool) []dicomHistoryEntry {
	return h.pick(func(e *dicomHistoryEntry) bool { return e.Event != nil && fits(e.Event) })
}

func (h *dicomPatientHistory) pick(fits func(*dicomHistoryEntry) bool) []dicomHistoryEntry {
	out := []dicomHistoryEntry{}
	for i := range h.Entries {
		if fits(&h.Entries[i]) {
			out = append(out, h.Entries[i])
		}
	}
	return out
}

// about are the notes and the refs of the results that belong to something.
func (h *dicomPatientHistory) about(belongs func(*dicomHistoryEvent) bool) (notes []dicomHistoryEntry, results []string) {
	results = []string{}
	for _, e := range h.entered(func(v *dicomHistoryEvent) bool { return v.Kind != dicomEventNote && aboutResults(v.Kind) && belongs(v) }) {
		results = append(results, e.Ref)
	}
	return h.entered(func(v *dicomHistoryEvent) bool { return v.Kind == dicomEventNote && belongs(v) }), results
}

func (h *dicomPatientHistory) cardEvent(e dicomHistoryEntry) dicomCardEvent {
	notes, results := h.about(func(v *dicomHistoryEvent) bool { return v.EventRef == e.Ref })
	return dicomCardEvent{e, notes, results}
}

func (h *dicomPatientHistory) cardStudy(e dicomHistoryEntry) dicomCardStudy {
	out := dicomCardStudy{dicomHistoryEntry: e, Derived: []dicomDerived{}, Organs: []dicomCardOrgan{}, Findings: []dicomCardFinding{}}
	out.Notes, out.ResultRefs = h.about(func(v *dicomHistoryEvent) bool { return v.StudyRef == e.Ref })
	for i := range h.Patient.Studies {
		if p := &h.Patient.Studies[i]; p.StudyRef == e.Ref {
			out.PatientAgeBand, out.Derived, out.MissingFacts = p.PatientAgeBand, p.Derived, p.MissingFacts
		}
	}
	for i := range h.Organs {
		for _, d := range h.Organs[i].Dates {
			if d.StudyRef == e.Ref {
				out.Organs = append(out.Organs, dicomCardOrgan{h.Organs[i].Organ, d})
			}
		}
	}
	for i := range h.Findings {
		f := &h.Findings[i]
		for _, d := range f.Dates {
			if d.StudyRef == e.Ref {
				out.Findings = append(out.Findings, dicomCardFinding{f.Ref, f.Kind, f.Organ, d})
			}
		}
	}
	return out
}
