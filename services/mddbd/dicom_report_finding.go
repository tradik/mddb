package main

import (
	"fmt"
	"slices"
	"strings"
)

// The part of a report about findings: what a review lists, with the decision of
// the clinician about it.

func (l *dicomMeasures) addFocusSize(f *dicomDenseFocus) {
	l.add("maxDiameterMm", &f.MaxDiameterMm, f.Uncertainty.MaxDiameterMm)
	l.add("volumeMm3", &f.VolumeMm3, f.Uncertainty.VolumeMm3)
	l.add("coreHu", &f.CoreHu, f.Uncertainty.CoreHu)
}

// addFindings adds every entry of a review.
func (r *dicomReport) addFindings(a *dicomReviewAnswer, decisions *dicomDecisions) {
	for i := range a.DenseFoci {
		r.put(a, decisions, a.reportFocus(&a.DenseFoci[i]))
	}
	for i := range a.FocusHistory {
		r.putSeenBefore(a, &a.FocusHistory[i])
	}
	if a.LiverDensity != nil {
		for _, low := range a.LiverDensity.Suggestions {
			f := dicomReportFinding{Kind: "liverDensity", Suggestion: low.Suggestion, Reasons: low.Reasons, kind: decisionLiver, Measures: []dicomReportMeasure{}}
			f.Meaning = dicomReportKinds[low.Suggestion]
			if low.Part != "" {
				f.at = "-" + strings.ReplaceAll(dicomReportPlaces[low.Part], " ", "-")
				f.Meaning += ", in the " + dicomReportPlaces[low.Part]
			}
			r.put(a, decisions, f)
		}
	}
	for i := range a.Candidates {
		r.put(a, decisions, a.reportArea(&a.Candidates[i]))
	}
	if a.Novelty != nil {
		for i := range a.Novelty.Regions {
			r.put(a, decisions, a.reportUnusual(&a.Novelty.Regions[i]))
		}
	}
}

// put adds a finding to the list its decision puts it in.
func (r *dicomReport) put(a *dicomReviewAnswer, decisions *dicomDecisions, f dicomReportFinding) {
	f.Organ = dicomReportOrgans[a.Organ]
	list := &r.Findings.Unconfirmed
	if made := decisions.about(a.Key, f.kind, f.at); made != nil {
		f.DecidedAt, f.DecidedBy, f.DecisionKey = made.at, made.by, made.key
		if list = &r.Findings.Rejected; made.confirmed {
			list = &r.Findings.Confirmed
		}
	}
	*list = append(*list, f)
}

func (a *dicomReviewAnswer) reportFocus(d *dicomDenseFocus) dicomReportFinding {
	var l dicomMeasures
	l.addFocusSize(d)
	l.addExtent(d.SizeMm, d.Uncertainty.SizeMm)
	l.addDensity(&d.Density, nil)
	l.addDeviation(&d.Deviation)
	for i := range l {
		if l[i].Name == "maxHu" {
			l[i] = l[i].against("denseMinHu", a.Rules.DenseMinHu)
		}
	}
	f := dicomReportFinding{
		Kind: "denseFocus", Suggestion: d.Suggestion, Meaning: dicomReportKinds[d.Suggestion], Reasons: d.Reasons, Confidence: new(d.Confidence),
		Place:    &dicomReportPlace{placeWords(d.Position.Third, d.Position.Region), d.Centre, d.CentreMm},
		Measures: l, kind: decisionFocus, at: centrePlace(d.Centre), seen: []dicomFocusSeen{{a.Key, d.Centre, d.CentreMm}},
	}
	at := slices.IndexFunc(a.FocusHistory, func(h dicomFocusHistory) bool {
		return h.has(a.Key, d.Centre)
	})
	if at >= 0 {
		f.OverTime, f.seen = a.reportHistory(&a.FocusHistory[at]), a.seenIn(&a.FocusHistory[at])
	}
	return f
}

// putSeenBefore adds a focus the scan does not show and an earlier one does.
func (r *dicomReport) putSeenBefore(a *dicomReviewAnswer, h *dicomFocusHistory) {
	var last *dicomDenseFocus
	for i := range h.Dates {
		d := &h.Dates[i]
		if d.SeriesKey == a.Key && d.Focus != nil {
			return
		}
		if d.StudyDate <= a.StudyDate && d.Focus != nil {
			last = d.Focus
		}
	}
	if last == nil {
		return // seen at a later date only
	}
	r.Findings.SeenBefore = append(r.Findings.SeenBefore, dicomReportFinding{
		Organ: dicomReportOrgans[a.Organ], Kind: "denseFocus", Suggestion: last.Suggestion, Meaning: dicomReportKinds[last.Suggestion],
		Measures: []dicomReportMeasure{}, OverTime: a.reportHistory(h), seen: a.seenIn(h),
	})
}

func (a *dicomReviewAnswer) reportArea(c *dicomReviewRegion) dicomReportFinding {
	var l dicomMeasures
	l.add("volumeMl", &c.VolumeMl, c.Uncertainty["volumeMl"])
	l.addDensity(&c.Density, c.Uncertainty["meanHu"])
	l.add("differenceHu", &c.DifferenceHu, nil)
	l = append(l, newMeasure("zOfArea", c.Z, nil).against("minZ", a.Rules.MinZ))
	l.addDeviation(&c.Deviation)
	return dicomReportFinding{
		Kind: "densityArea", Suggestion: c.Direction, Meaning: dicomReportKinds[c.Direction], Place: &dicomReportPlace{Centre: c.Centre, CentreMm: c.CentreMm},
		Measures: l, kind: decisionArea, at: centrePlace(c.Centre),
	}
}

func (a *dicomReviewAnswer) reportUnusual(u *dicomNoveltyRegion) dicomReportFinding {
	var l dicomMeasures
	l.add("volumeMl", &u.VolumeMl, nil)
	l = append(l, newMeasure("noveltyScore", u.Score, nil).against("minZ", a.Novelty.MinZ))
	if u.Density != nil {
		l.addDensity(u.Density, nil)
		l.addDeviation(u.Deviation)
	}
	return dicomReportFinding{
		Kind: "unusualRegion", Meaning: dicomReportKinds["unusual"], Place: &dicomReportPlace{Centre: u.Centre, CentreMm: u.CentreMm},
		Measures: l, UnlikeSets: u.FlaggedBy, Percentiles: u.Percentiles, kind: decisionUnusual, at: centrePlace(u.Centre),
	}
}

// lists are the findings in the order they are numbered in.
func (f *dicomReportFindings) lists() []*[]dicomReportFinding {
	return []*[]dicomReportFinding{&f.Confirmed, &f.Unconfirmed, &f.Rejected, &f.SeenBefore}
}

func (f *dicomReportFindings) number() {
	n := 0
	for _, list := range f.lists() {
		if *list == nil {
			*list = []dicomReportFinding{}
		}
		for i := range *list {
			n++
			(*list)[i].ID = fmt.Sprintf("F%d", n)
		}
	}
}
