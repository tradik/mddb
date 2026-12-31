package main

import (
	"context"
	"fmt"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/hypotheses"
	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/stats"
	"mddb/internal/storage"
)

// What a calculation starts from: the followed focus at each date, the events a
// clinician entered, and how far the focus lies from where it was before the
// treatment.

// dicomEvidenceMaxEvents is how many events are looked at, the latest ones.
const dicomEvidenceMaxEvents = 50

// Why an event is not used.
const (
	dicomEventOtherOrgan = "otherOrgan"
	dicomEventOtherSide  = "otherSide"
	dicomEventOtherFocus = "otherFocus"
)

type dicomEvidence struct {
	Dates  []dicomEvidenceDate  `json:"dates"`
	Events []dicomEvidenceEvent `json:"events"`
	// DisplacementMm is the distance from the last place before the treatment to
	// the current one; null when one of them is not known.
	DisplacementMm *measured.Value `json:"displacementMm"`
	// MatchMm is how far apart two places may lie to be followed as one.
	MatchMm float64  `json:"matchMm"`
	Notes   []string `json:"notes"`
}

type dicomEvidenceDate struct {
	StudyDate string `json:"studyDate,omitempty"`
	// DaysBeforeLast counts back from the last of the dates.
	DaysBeforeLast int    `json:"daysBeforeLast"`
	MaskKey        string `json:"maskKey,omitempty"`
	// State is detected, raisedDensity, notRaised or notAssessable, the last for
	// Reason.
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// CentreMm is the place in the scan of this date, of a detected focus.
	CentreMm   *register.Vec    `json:"centreMm,omitempty"`
	FalseMarks *stats.Frequency `json:"falseMarks,omitempty"`
}

// dicomEvidenceEvent is an event as the calculation takes it.
type dicomEvidenceEvent struct {
	Key string `json:"key,omitempty"`
	// Date is as entered, UsedDate the day counted with.
	Date                      string `json:"date,omitempty"`
	UsedDate                  string `json:"usedDate,omitempty"`
	DatePrecision             string `json:"datePrecision"`
	DaysBeforeLast            int    `json:"daysBeforeLast"`
	Kind                      string `json:"kind"`
	ClearedConfirmedByImaging string `json:"clearedConfirmedByImaging,omitempty"`
	// Used is false for an event of another organ, side or focus, for Reason.
	Used   bool   `json:"used"`
	Reason string `json:"reason,omitempty"`
}

// input is the evidence as the package takes it. Notes of events stay here.
func (e *dicomEvidence) input() hypotheses.Evidence {
	in := hypotheses.Evidence{DisplacementMm: e.DisplacementMm, MatchMm: e.MatchMm}
	for i := range e.Dates {
		d := &e.Dates[i]
		in.Sightings = append(in.Sightings, hypotheses.Sighting{Date: d.StudyDate, State: d.State, FalseMarks: d.FalseMarks})
	}
	for i := range e.Events {
		if v := &e.Events[i]; v.Used {
			in.Events = append(in.Events, hypotheses.Event{Date: v.UsedDate, Kind: v.Kind, ClearedConfirmedByImaging: v.ClearedConfirmedByImaging})
		}
	}
	return in
}

func (e *dicomEvidence) deidentify() {
	for i := range e.Dates {
		e.Dates[i].StudyDate, e.Dates[i].MaskKey = "", ""
	}
	for i := range e.Events {
		e.Events[i].Key, e.Events[i].Date, e.Events[i].UsedDate = "", "", ""
	}
}

func (s *Server) gatherEvidence(ctx context.Context, q *dicomHypothesesRequest, studies []storage.Doc, k *dicomKeptReview, h *dicomFocusHistory) (*dicomEvidence, error) {
	now, err := s.stateOfSubject(q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	if now.laterMask(k.mask.Label, h.Dates[len(h.Dates)-1].StudyDate) {
		return nil, errDicomLaterDate
	}
	e := &dicomEvidence{MatchMm: review.MatchMm, Notes: []string{}}
	places := e.addDates(h)
	if unread := len(studies) - len(h.Dates); unread > 0 {
		e.Notes = append(e.Notes, fmt.Sprintf("Studies of this subject without a usable mask of the organ, which are not used: %d.", unread))
	}
	if err := e.addEvents(now.events, k.organ, now.foci); err != nil {
		return nil, err
	}
	e.displace(places)
	return e, ctx.Err()
}

// addDates takes over what each date shows and returns the places by date, nil
// where the focus was not detected.
func (e *dicomEvidence) addDates(h *dicomFocusHistory) (places []*dicomSharedPlace) {
	last := h.Dates[len(h.Dates)-1].StudyDate
	for i := range h.Dates {
		at := &h.Dates[i]
		if at.StudyDate == "" {
			e.Notes = append(e.Notes, "A scan without a date is not used.")
			continue
		}
		d := dicomEvidenceDate{StudyDate: at.StudyDate, DaysBeforeLast: derefInt(daysBetween(at.StudyDate, last), 0), MaskKey: at.MaskKey, State: at.Classification, Reason: at.Reason}
		var place *dicomSharedPlace
		if at.Classification == dicomClassDetected {
			d.CentreMm, place = &at.Focus.CentreMm, at.shared
		}
		if at.Place != nil && at.Place.ExpectedFalseMarkRate != nil {
			d.FalseMarks = &at.Place.ExpectedFalseMarkRate.Frequency
		}
		e.Dates, places = append(e.Dates, d), append(places, place)
	}
	return places
}

func (d *dicomEvidenceDate) assessed() bool { return d.State != hypotheses.StateNotAssessable }

func (e *dicomEvidence) lastAssessed() *dicomEvidenceDate {
	for i := range slices.Backward(e.Dates) {
		if e.Dates[i].assessed() {
			return &e.Dates[i]
		}
	}
	return nil
}

// displace measures from the last place before the treatment to the current one.
// A place is known where the focus was detected.
func (e *dicomEvidence) displace(places []*dicomSharedPlace) {
	last := e.lastAssessed()
	if last == nil {
		return
	}
	treated := ""
	for i := range e.Events {
		if v := &e.Events[i]; v.treats() && v.UsedDate < last.StudyDate {
			treated = max(treated, v.UsedDate)
		}
	}
	var before, now *dicomSharedPlace
	for i := range e.Dates {
		if places[i] != nil && e.Dates[i].StudyDate <= treated { // a scan of the day was made to plan it
			before = places[i]
		}
		if &e.Dates[i] == last {
			now = places[i]
		}
	}
	if before == nil || now == nil {
		return
	}
	e.DisplacementMm = new(measured.New(register.Distance(before.at, now.at), 1,
		measured.Even(stats.SourceRegistration, before.residualMm), measured.Even(stats.SourceRegistration, now.residualMm),
		measured.Even(stats.SourceVoxel, before.halfVoxelMm), measured.Even(stats.SourceVoxel, now.halfVoxelMm)).NotBelow(0))
}
