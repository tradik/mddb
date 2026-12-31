package hypotheses

import (
	"errors"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/stats"
)

func TestNotApplicable(t *testing.T) {
	for want, change := range map[string]func(*Evidence){
		"no treatment":     func(e *Evidence) { e.Events = []Event{{Date: "2023-01-01", Kind: EventNone}} },
		"ureteroscopy":     func(e *Evidence) { e.Events = append(e.Events, Event{Date: "2024-01-01", Kind: EventUreteroscopy}) },
		"not detected":     func(e *Evidence) { e.Sightings[3].State = StateNotRaised },
		"no focus was":     func(e *Evidence) { e.Sightings[1].State = StateNotRaised },
		"is not known":     func(e *Evidence) { e.DisplacementMm = nil },
		"9.0 mm apart":     func(e *Evidence) { e.DisplacementMm = &measured.Value{Value: 9} },
		"more than the 1.": func(e *Evidence) { e.MatchMm = 1 },
		"at the last date": func(e *Evidence) { e.Sightings = nil },
	} {
		e := followed()
		change(&e)
		r := evaluated(t, Scenarios()[0], e, Settings{})
		if r.Status != StatusNotApplicable || !strings.Contains(strings.Join(r.Reasons, "; "), want) || len(r.Hypotheses) != 0 {
			t.Errorf("%s: %+v", want, r)
		}
		if got := Missing(Scenarios()[0], e, Settings{}); len(got) != 0 {
			t.Errorf("%s: %v", want, got)
		}
		if text := RenderText(*r, "en"); !strings.Contains(text, want) || !strings.Contains(text, Statement) {
			t.Error(text)
		}
	}
}

func TestEvidenceErrors(t *testing.T) {
	for name, change := range map[string]func(*Evidence){
		"date":         func(e *Evidence) { e.Sightings[0].Date = "10.01.2021" },
		"order":        func(e *Evidence) { e.Sightings[0].Date = "2025-01-01" },
		"state":        func(e *Evidence) { e.Sightings[0].State = "seen" },
		"false marks":  func(e *Evidence) { e.Sightings[0].FalseMarks = &stats.Frequency{Rate: 2} },
		"displacement": func(e *Evidence) { e.DisplacementMm.Value = -1 },
		"match":        func(e *Evidence) { e.MatchMm = -1 },
		"event date":   func(e *Evidence) { e.Events[0].Date = "" },
		"event kind":   func(e *Evidence) { e.Events[0].Kind = "other" },
		"cleared":      func(e *Evidence) { e.Events[0].ClearedConfirmedByImaging = "maybe" },
	} {
		e := followed()
		change(&e)
		if _, err := Evaluate(Scenarios()[0], e, entered()); !errors.Is(err, ErrEvidence) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A later passage of a stone is no treatment, and what was entered but is not
// calculated is said.
func TestNotes(t *testing.T) {
	e := followed()
	e.Events[0].ClearedConfirmedByImaging = ClearedYes
	e.Events = append(e.Events, Event{Date: "2024-01-01", Kind: EventSpontaneousPassage})
	far := measured.New(6, 1, measured.Even("registration", 2))
	e.DisplacementMm = &far
	if r := evaluated(t, Scenarios()[0], e, entered()); len(r.Notes) != 3 || r.YearsSinceTreatment != 3.77 {
		t.Errorf("%+v", r)
	}
	e = followed()
	e.Sightings = e.Sightings[1:]
	if r := evaluated(t, Scenarios()[0], e, entered()); len(r.Notes) != 0 {
		t.Errorf("%+v", r.Notes)
	}
}
