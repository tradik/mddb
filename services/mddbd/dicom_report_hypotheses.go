package main

import (
	"cmp"
	"slices"
	"time"

	"mddb/internal/hypotheses"
)

// The stored comparisons of explanations in the report of a study. They are the
// clinician's calculations, so the form for a language model has none of them.

type dicomReportCalculation struct {
	// Finding is the ID of the finding in the report; absent when the report does
	// not list the focus.
	Finding string `json:"finding,omitempty"`
	Organ   string `json:"organ"`
	// Key, CalculatedBy and CalculatedAt are absent from a de-identified report.
	Key          string `json:"key,omitempty"`
	CalculatedBy string `json:"calculatedBy,omitempty"`
	CalculatedAt string `json:"calculatedAt,omitempty"`
	// Outdated says what changed since: mask, laterScan or events.
	Outdated []string           `json:"outdated"`
	Result   *hypotheses.Result `json:"result"`
}

// addHypotheses adds the latest applicable calculation about each focus of a
// study.
func (s *Server) addHypotheses(collection string, r *dicomReport) error {
	stored, err := s.hypothesesOf(collection, r.Study.SubjectID)
	if err != nil {
		return err
	}
	type about struct {
		mask, scenario string
		centre         dicomSeed
	}
	seen := map[about]bool{}
	for _, h := range slices.Backward(stored) { // the latest first
		of := about{h.Focus.Mask, h.Scenario, h.Focus.Centre}
		if h.StudyKey != r.Study.Key || seen[of] {
			continue
		}
		seen[of] = true
		if h.Result.Status == hypotheses.StatusNotApplicable {
			continue
		}
		organ := cmp.Or(dicomReportOrgans[h.Focus.Organ], h.Focus.Organ)
		r.Hypotheses = append(r.Hypotheses, dicomReportCalculation{
			Finding: r.focusAt(organ, h.Focus.Centre), Organ: organ, Key: h.Key, CalculatedBy: h.CreatedBy,
			CalculatedAt: time.Unix(h.CreatedAt, 0).UTC().Format(time.RFC3339), Outdated: h.Outdated, Result: h.Result,
		})
	}
	return nil
}

// focusAt is the ID of the dense focus of an organ at a place.
func (r *dicomReport) focusAt(organ string, centre dicomSeed) string {
	for _, list := range r.Findings.lists() {
		for i := range *list {
			if f := &(*list)[i]; f.isFocus(organ, centre) {
				return f.ID
			}
		}
	}
	return ""
}

// deidentifyHypotheses leaves out who calculated and when.
func (r *dicomReport) deidentifyHypotheses() {
	for i := range r.Hypotheses {
		c := &r.Hypotheses[i]
		c.Key, c.CalculatedBy, c.CalculatedAt = "", "", ""
	}
}

func (w *reportText) hypotheses(list []dicomReportCalculation) {
	for i := range list {
		c := &list[i]
		w.line(0, "\nCALCULATION ENTERED BY A CLINICIAN, %s", c.Organ)
		w.field(1, "finding", c.Finding)
		w.field(1, "calculated at", c.CalculatedAt)
		w.field(1, "changed since", textCodes(c.Outdated))
		w.line(0, "%s", hypotheses.RenderText(*c.Result, ""))
	}
}
