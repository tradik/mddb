package main

import (
	"context"
	"slices"

	"mddb/internal/aorta"
	"mddb/internal/appendix"
	"mddb/internal/bodycomp"
	"mddb/internal/bowel"
	"mddb/internal/entheses"
	"mddb/internal/spine"
	"mddb/internal/stats"
	"mddb/internal/storage"
	"mddb/internal/vessels"
	"mddb/internal/wall"
)

// The history of the analyses in a report: what was measured
// at each date, what changed between them, and trends.

// dicomAnalysisHistory is what differs between them.
type dicomAnalysisHistory struct {
	section func(any) *dicomReportSection
	// date fills in the measures, marks and limits of a date.
	date func(result any, d *dicomReportDate)
	// change fills in the differences, or says why there are none.
	change func(before, after any, c *dicomReportChange)
	// trends names the measures to fit a line to, and says why none can be fitted.
	trends func(results []any) (names []string, reason string)
}

var dicomAnalysisHistories = map[string]dicomAnalysisHistory{
	dicomAnalysisSpine:    {func(v any) *dicomReportSection { return reportSpine(v.(*spine.Spine)) }, spineAtDate, spineBetween, spineTrends},
	dicomAnalysisAorta:    {func(v any) *dicomReportSection { return reportAorta(v.(*aorta.Aorta)) }, aortaAtDate, aortaBetween, aortaTrends},
	dicomAnalysisBody:     {func(v any) *dicomReportSection { return reportBody(v.(*bodycomp.Body)) }, bodyAtDate, bodyBetween, bodyTrends},
	dicomAnalysisWall:     {func(v any) *dicomReportSection { return reportWall(v.(*wall.Wall)) }, wallAtDate, wallBetween, wallTrends},
	dicomAnalysisBowel:    {func(v any) *dicomReportSection { return reportBowel(v.(*bowel.Bowel)) }, bowelAtDate, bowelBetween, bowelTrends},
	dicomAnalysisVessels:  {func(v any) *dicomReportSection { return reportVessels(v.(*vessels.Vessels)) }, vesselsAtDate, vesselsBetween, vesselsTrends},
	dicomAnalysisAppendix: {func(v any) *dicomReportSection { return reportAppendix(v.(*appendix.Appendix)) }, appendixAtDate, appendixBetween, appendixTrends},
	dicomAnalysisEntheses: {func(v any) *dicomReportSection { return reportEntheses(v.(*entheses.Entheses)) }, enthesesAtDate, enthesesBetween, enthesesTrends},
}

const (
	dicomNotMeasured    = "not measured"
	dicomNotMeasurable  = "not measured, and the study has no series that can be"
	dicomNotInThisStudy = "This study was not measured. The section has the earlier dates."
)

// addAnalyses fills in the sections. An analysis that was made at none of the
// dates has none. missed has the reasons why a series could not be measured
// (dicom_report_missing.go).
func (s *Server) addAnalyses(ctx context.Context, collection string, r *dicomReport, study *storage.Doc, missed dicomMissed) error {
	studies, err := s.analysedStudies(ctx, collection, study)
	if err != nil {
		return err
	}
	decided, err := s.markDecisions(collection, studies)
	if err != nil {
		return err
	}
	own := &studies[len(studies)-1]
	for i, slot := range [len(dicomAnalysisKinds)]**dicomReportSection{&r.Spine, &r.Aorta, &r.Body, &r.Wall, &r.Bowel, &r.Vessels, &r.Appendix, &r.Entheses} {
		kind := dicomAnalysisKinds[i]
		if !slices.ContainsFunc(studies, func(d dicomAnalysedStudy) bool { return d.results[kind] != nil }) {
			continue
		}
		section := &dicomReportSection{Measures: []dicomReportMeasure{}, Notes: []string{dicomNotInThisStudy}}
		if result := own.results[kind]; result != nil {
			var ref string
			if ref, err = s.reportedSeries(ctx, collection, r, &dicomReviewAnswer{Key: own.from[kind]}); err != nil {
				return err
			}
			section = dicomAnalysisHistories[kind].section(result)
			section.Notes = append([]string{"Measured in " + ref + "."}, section.Notes...)
			if section.References, err = s.sectionReferences(ctx, collection, r, own.from[kind], result); err != nil {
				return err
			}
		}
		section.OverTime = historyOf(kind, studies, own.date, missed)
		decided.addTo(section, kind, studies)
		*slot = section
	}
	return ctx.Err()
}

func historyOf(kind string, studies []dicomAnalysedStudy, date string, missed dicomMissed) *dicomReportTime {
	of, t := dicomAnalysisHistories[kind], &dicomReportTime{}
	t.init()
	var there []*dicomAnalysedStudy
	var results []any
	for i := range studies {
		d, at := &studies[i], newReportDate(studies[i].date, date)
		at.Measures = []dicomReportMeasure{}
		if result := d.results[kind]; result != nil {
			at.SeriesKey = d.from[kind]
			of.date(result, &at)
			there, results = append(there, d), append(results, result)
		} else {
			at.SeriesKey, at.NotMeasured = d.best, missed.reason(d, kind)
		}
		t.Dates = append(t.Dates, at)
	}
	between := func(before, after *dicomAnalysedStudy) *dicomReportChange {
		c := newReportChange(before.date, after.date, date)
		c.Differences = []dicomReportDifference{}
		of.change(before.results[kind], after.results[kind], &c)
		t.Changes = append(t.Changes, c)
		return &t.Changes[len(t.Changes)-1]
	}
	for i := 1; i < len(there); i++ {
		between(there[i-1], there[i])
	}
	if len(there) > 2 {
		between(there[0], there[len(there)-1]).Overall = true
	}
	names, reason := of.trends(results)
	if t.fitPlaces(names); len(t.Trends) > 0 || names == nil {
		t.TrendNote = reason
	}
	return t
}

// dicomPlaceValues are the values of a measure at one place, and when they were
// measured.
type dicomPlaceValues struct {
	name, at      string
	years, values []float64
}

// addPlaceValue adds a measure to the values of its place.
func addPlaceValue(places []dicomPlaceValues, m *dicomReportMeasure, year float64) []dicomPlaceValues {
	i := slices.IndexFunc(places, func(p dicomPlaceValues) bool { return p.name == m.Name && p.at == m.At })
	if i < 0 {
		i, places = len(places), append(places, dicomPlaceValues{name: m.Name, at: m.At})
	}
	places[i].years, places[i].values = append(places[i].years, year), append(places[i].values, m.Value)
	return places
}

// fitPlaces fits a line to each of the measures at each place that has enough
// dates.
func (t *dicomReportTime) fitPlaces(names []string) {
	var places []dicomPlaceValues
	dates := 0
	for _, d := range t.Dates {
		if d.DaysBefore == nil || len(d.Measures) == 0 {
			continue
		}
		dates++
		for i := range d.Measures {
			if slices.Contains(names, d.Measures[i].Name) {
				places = addPlaceValue(places, &d.Measures[i], -float64(*d.DaysBefore)/dicomDaysPerYear)
			}
		}
	}
	for _, p := range places {
		if trend := stats.TrendOf(p.years, p.values); trend != nil {
			t.Trends = append(t.Trends, dicomReportTrend{Name: p.name, At: p.at, Unit: dicomReportCatalog[p.name].unit + "/year", Trend: *trend})
		}
	}
	if len(t.Trends) == 0 {
		t.TrendNote = fewDates(dates)
	}
}

// dicomDifferenceAt is a value at two dates on its way into a report.
type dicomDifferenceAt struct {
	name, at              string
	before, after, change float64
	uncertainty           *stats.Uncertainty
	percent               *float64
	// beyond is nil for a change that is not held against its error.
	beyond  *bool
	perYear *dicomReportValue
	flagged bool
}

// addAt adds a difference and names a flagged one. A rate per year is left out
// over a short time.
func (c *dicomReportChange) addAt(v *dicomDifferenceAt) {
	d := dicomReportDifference{
		Name: v.name, At: v.at, Unit: dicomReportCatalog[v.name].unit, Before: &v.before, After: &v.after, Flagged: v.flagged,
		Difference: dicomReportValue{v.change, v.uncertainty}, Beyond: v.beyond,
	}
	if v.percent != nil {
		d.Percent = &dicomReportValue{Value: *v.percent}
	}
	if c.Days != nil && *c.Days >= dicomReportLeastDays {
		perYear := dicomDaysPerYear / float64(*c.Days)
		if d.PerYear = v.perYear; d.PerYear == nil {
			d.PerYear = &dicomReportValue{stats.Rounded(v.change*perYear, 2), v.uncertainty.Times(perYear, 2)}
		}
	}
	c.Differences = append(c.Differences, d)
	if v.flagged {
		c.Flagged = append(c.Flagged, joinWords(v.at, dicomReportLabels[v.name]))
	}
}

// unmatched says why two dates are not compared.
func (c *dicomReportChange) unmatched(err error) {
	c.Limits = append(c.Limits, "The two dates are not compared: "+sentence(plainError(err)))
}

// matched says what the two scans were laid on each other by.
func (c *dicomReportChange) matched(by string, warnings []string) {
	c.Limits = append(c.Limits, "The two scans were matched by "+dicomMatchWords[by]+".")
	c.Limits = append(c.Limits, warnings...)
}

var dicomMatchWords = map[string]string{
	spine.MatchedByLabels: "the names of the vertebrae", spine.MatchedByShape: "the shape of what both show",
	aorta.MatchedByBifurcation: "the place where the aorta divides", aorta.MatchedByVertebrae: "the vertebrae",
	bodycomp.MatchedByRule: "the rule that gave the level in both", wall.AlignedByUmbilicus: "the umbilicus",
}
