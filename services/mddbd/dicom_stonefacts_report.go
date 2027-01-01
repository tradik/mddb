package main

import (
	"context"
	"slices"
	"strings"

	"mddb/internal/reference"
	"mddb/internal/stonefacts"
)

// The part of a report about dense foci of the kidneys measured as possible
// stones, and the published values beside measurements.

// dicomReportStoneFacts is one focus. Finding is the ID of the finding, which has
// its place and the decision of the clinician.
type dicomReportStoneFacts struct {
	Finding  string               `json:"finding"`
	Organ    string               `json:"organ"`
	Measures []dicomReportMeasure `json:"measures"`
	// Third is the third of the kidney the focus lies in, empty when it is
	// not known.
	Third string `json:"third,omitempty"`
	// PlanningFactors set measurements beside marks, OutcomeEstimates are the rates
	// of success of published study groups.
	PlanningFactors  []stonefacts.Factor          `json:"planningFactors"`
	OutcomeEstimates []stonefacts.OutcomeEstimate `json:"outcomeEstimates"`
	// History has the changes over the dates up to that of the study.
	History   *dicomStoneHistory `json:"history,omitempty"`
	Notes     []string           `json:"notes,omitempty"`
	Statement string             `json:"statement"`

	centre dicomSeed
}

// dicomStoneHistory is a history a report can take the dates out of.
type dicomStoneHistory struct{ stonefacts.History }

// addStones comes after addFindings. A focus the clinician rejected is left out.
func (r *dicomReport) addStones(a *dicomReviewAnswer) {
	organ := dicomReportOrgans[a.Organ]
	for _, limit := range a.stoneLimits {
		r.Limits = appendNew(r.Limits, sentence("Dense foci of the "+organ+" "+limit))
	}
	for i := range a.DenseFoci {
		d := &a.DenseFoci[i]
		if d.StoneFactsReason != "" {
			r.Limits = appendNew(r.Limits, sentence("Dense foci of the "+organ+" were not measured as possible stones: "+d.StoneFactsReason))
		}
		if d.StoneFacts == nil || slices.ContainsFunc(r.Findings.Rejected, func(f dicomReportFinding) bool { return f.isFocus(organ, d.Centre) }) {
			continue
		}
		stone := newReportStone(organ, d)
		stone.History = a.stoneHistoryAt(d.Centre)
		r.StoneFacts = append(r.StoneFacts, stone)
	}
}

// stoneHistoryAt follows the focus at a place over the dates, nil when it was not
// followed.
func (a *dicomReviewAnswer) stoneHistoryAt(centre dicomSeed) (out *dicomStoneHistory) {
	for n := range a.FocusHistory {
		h := &a.FocusHistory[n]
		if !h.has(a.Key, centre) {
			continue
		}
		if followed := stoneHistory(h.Dates, a.StudyDate); followed != nil {
			out = &dicomStoneHistory{*followed}
		}
	}
	return out
}

func newReportStone(organ string, d *dicomDenseFocus) dicomReportStoneFacts {
	f, l := d.StoneFacts, dicomMeasures{}
	l.addMeasured("stoneLargestDiameterMm", "", &f.Size.LargestDiameterMm)
	l.addMeasured("stoneVolumeMm3", "", &f.Size.VolumeMm3)
	l.addMeasured("stoneEllipsoidVolumeMm3", "", &f.Size.EllipsoidVolumeMm3)
	l.addMeasured("stoneMeanHu", "", &f.Density.MeanHu)
	l.addMeasured("stoneCoreHu", "", f.Density.CoreHu)
	l.addMeasured("stoneMaxHu", "", &f.Density.MaxHu)
	l.addMeasured("skinDistanceMm", "", f.SkinDistance.MeanMm)
	l.add("skinDistanceSpreadMm", f.SkinDistance.SpreadMm, nil)
	out := dicomReportStoneFacts{
		Organ: organ, Measures: l, Third: f.Position.Third, PlanningFactors: f.PlanningFactors, OutcomeEstimates: f.OutcomeEstimates,
		Statement: f.Statement, centre: d.Centre,
	}
	if f.Density.Saturated {
		out.Notes = append(out.Notes, "Voxels of the focus are at the end of the scale of the scan, so it can be denser than measured.")
	}
	if len(f.Position.ThirdsPossible) > 1 {
		out.Notes = append(out.Notes, "Within the error the focus lies in the "+strings.Join(f.Position.ThirdsPossible, " or ")+" third of the kidney.")
	}
	return out
}

func (f *dicomReportFinding) isFocus(organ string, centre dicomSeed) bool {
	return f.Organ == organ && f.Kind == dicomDecisionKinds[decisionFocus] && f.Place != nil && f.Place.Centre == centre
}

// has says that the history holds the focus of a series at a place.
func (h *dicomFocusHistory) has(series string, centre dicomSeed) bool {
	return slices.ContainsFunc(h.Dates, func(seen dicomFocusAtDate) bool {
		return seen.SeriesKey == series && seen.Focus != nil && seen.Focus.Centre == centre
	})
}

// nameStones comes after the findings are numbered.
func (r *dicomReport) nameStones() {
	for i := range r.StoneFacts {
		r.StoneFacts[i].Finding = r.focusAt(r.StoneFacts[i].Organ, r.StoneFacts[i].centre)
	}
}

// stonesForPatient keeps the foci a clinician confirmed. The rates of study groups
// and the marks for planning go to the model only when the clinician asks for them:
// a patient can take a rate for a promise.
func (r *dicomReport) stonesForPatient(estimates bool) {
	r.StoneFacts = slices.DeleteFunc(r.StoneFacts, func(f dicomReportStoneFacts) bool {
		return !slices.ContainsFunc(r.Findings.Confirmed, func(c dicomReportFinding) bool { return c.ID == f.Finding })
	})
	if estimates {
		return
	}
	for i := range r.StoneFacts {
		f := &r.StoneFacts[i]
		f.PlanningFactors, f.OutcomeEstimates, f.Statement = nil, nil, ""
	}
}

// deidentify leaves the time before the scan where a date was. withoutDates has put
// it there, in words made for a sentence.
func (h *dicomStoneHistory) deidentify() {
	if h == nil {
		return
	}
	short := func(texts ...*string) {
		for _, text := range texts {
			*text = strings.TrimPrefix(*text, dicomTimeOf)
		}
	}
	for i := range h.Dates {
		short(&h.Dates[i].Date)
	}
	for i := range h.Intervals {
		short(&h.Intervals[i].From, &h.Intervals[i].To)
	}
	if h.Overall != nil {
		short(&h.Overall.From, &h.Overall.To)
	}
	for _, list := range [][]string{h.Absent, h.Ambiguous, h.NotAssessed} {
		for i := range list {
			short(&list[i])
		}
	}
}

// sectionReferences holds an analysis of a series against published values.
func (s *Server) sectionReferences(ctx context.Context, collection string, r *dicomReport, series string, result any) ([]reference.Assessment, error) {
	doc, err := s.loadDicomSeriesDoc(ctx, collection, series)
	if err != nil {
		return nil, err
	}
	return s.analysisReferences(ctx, &dicomAnalysisTarget{Collection: collection, Key: series}, r.asked, doc.Meta, result)
}
