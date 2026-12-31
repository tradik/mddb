package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"mddb/internal/stats"
)

// The glossary of a report, and the report as plain text.

// eachMeasures calls use with every list of measures of the report.
func (r *dicomReport) eachMeasures(use func([]dicomReportMeasure)) {
	for i := range r.Series {
		use(r.Series[i].Measures)
	}
	over := func(t *dicomReportTime) {
		for i := range t.Dates {
			use(t.Dates[i].Measures)
		}
	}
	for i := range r.Organs {
		use(r.Organs[i].Measures)
		over(&r.Organs[i].OverTime)
	}
	use(r.KidneyAsymmetry)
	use(r.Patient.measures())
	for _, s := range r.analyses() {
		use(s.Measures)
		if s.OverTime != nil {
			over(s.OverTime)
		}
	}
	for i := range r.StoneFacts {
		use(r.StoneFacts[i].Measures)
	}
	for _, list := range r.Findings.lists() {
		for i := range *list {
			use((*list)[i].Measures)
			if t := (*list)[i].OverTime; t != nil {
				over(t)
			}
		}
	}
}

// explainTerms fills in the glossary: the measures the report has, then the
// terms every report uses.
func (r *dicomReport) explainTerms() {
	present := map[string]bool{}
	r.eachMeasures(func(list []dicomReportMeasure) {
		for i := range list {
			present[list[i].Name] = true
		}
	})
	names := make([]string, 0, len(present))
	for name := range present {
		names = append(names, name)
	}
	slices.Sort(names)
	r.Glossary = make([]dicomReportExplanation, 0, len(names)+len(dicomReportTerms))
	for _, name := range names {
		r.Glossary = append(r.Glossary, dicomReportExplanation{name, dicomReportCatalog[name].meaning})
	}
	r.Glossary = append(r.Glossary, dicomReportTerms...)
}

// reportText writes the lines of a report.
type reportText struct{ strings.Builder }

func (w *reportText) line(depth int, format string, args ...any) {
	_, _ = fmt.Fprintf(w, strings.Repeat("  ", depth)+format+"\n", args...)
}

// field writes a line when there is something to write.
func (w *reportText) field(depth int, name, value string) {
	if value != "" {
		w.line(depth, "%s: %s", name, value)
	}
}

func (w *reportText) lines(depth int, name string, texts []string) {
	if len(texts) > 0 {
		w.line(depth, "%s:", name)
	}
	for _, text := range texts {
		w.line(depth+1, "- %s", text)
	}
}

// amount is a number with its unit and, when that is known, its error.
func amount(value float64, unit string, u *stats.Uncertainty) string {
	text := strings.TrimSpace(dicomNumber(value) + " " + unit)
	if u == nil || u.PlusMinus == 0 && u.Interval == nil {
		return text
	}
	text += " +/- " + dicomNumber(u.PlusMinus)
	if u.Interval != nil {
		text += fmt.Sprintf(", between %s and %s", dicomNumber(u.Interval.Low), dicomNumber(u.Interval.High))
	}
	return text + errorSources(u)
}

func errorSources(u *stats.Uncertainty) (text string) {
	var from []string
	for _, t := range u.Basis {
		from = append(from, labelled(dicomErrorLabels, t.Source)+" "+dicomNumber(t.PlusMinus))
	}
	if len(from) > 0 {
		text = " (" + strings.Join(from, ", ") + ")"
	}
	return text
}

func (w *reportText) measures(depth int, list []dicomReportMeasure) {
	for i := range list {
		m := &list[i]
		text := m.amount(m.Uncertainty)
		if m.CI95 != nil {
			text += fmt.Sprintf(", 95 %% confidence interval %s to %s", dicomNumber(m.CI95.Low), dicomNumber(m.CI95.High))
		}
		if m.ComparedWith != nil {
			text += fmt.Sprintf(", compared with %s %s", textCode(m.ComparedWith.Name), dicomNumber(m.ComparedWith.Value))
		}
		w.line(depth, "%s: %s", labelled(dicomReportLabels, m.Name), text)
	}
}

func falseMarks(f *dicomFalseMarks) string {
	if f == nil {
		return ""
	}
	return fmt.Sprintf("%s, at most %s, of %d (%s)", dicomNumber(f.Rate), dicomNumber(f.Upper95), f.Trials, f.Basis)
}

func dated(when, date string) string {
	if date == "" {
		return when
	}
	return date + ", " + when
}

func (w *reportText) overTime(depth int, t *dicomReportTime) {
	w.line(depth, "over time:")
	for i := range t.Dates {
		d := &t.Dates[i]
		w.line(depth+1, "%s:", dated(d.When, d.StudyDate))
		w.field(depth+2, "at this date", textCode(d.Classification))
		w.field(depth+2, "reason", d.Reason)
		if d.Classification != "" && !slices.ContainsFunc(d.Measures, func(m dicomReportMeasure) bool { return m.Name == dicomLongestMm }) {
			w.field(depth+2, dicomReportLabels[dicomLongestMm], dicomNotMeasured)
		}
		w.measures(depth+2, d.Measures)
		w.field(depth+2, "expected rate of false marks", falseMarks(d.ExpectedFalseMarkRate))
	}
	for i := range t.Changes {
		c := &t.Changes[i]
		days := ""
		if c.Days != nil {
			days = " (" + counted(*c.Days, "day") + ")"
		}
		w.line(depth+1, "from %s to %s%s:", dated(c.From, c.FromDate), dated(c.To, c.ToDate), days)
		for j := range c.Differences {
			w.difference(depth+2, &c.Differences[j])
		}
		w.field(depth+2, "changed by more than its limit and its error", measureNames(c.Flagged))
		w.lines(depth+2, "limits", c.Limits)
	}
	for i := range t.Trends {
		trend := &t.Trends[i]
		w.line(depth+1, "trend, %s: %s, standard error %s, 95 %% confidence interval %s to %s, from %s", labelled(dicomReportLabels, trend.Name),
			plainAmount(trend.SlopePerYear, strings.TrimSuffix(trend.Unit, "/year")+" per year", nil),
			dicomNumber(trend.StandardError), dicomNumber(trend.CI95.Low), dicomNumber(trend.CI95.High), counted(trend.Points, "date"))
	}
	w.field(depth+1, "trend", t.TrendNote)
}

func (w *reportText) difference(depth int, d *dicomReportDifference) {
	text := amount(d.Difference.Value, d.Unit, d.Difference.Uncertainty)
	if d.Percent != nil {
		text += "; " + amount(d.Percent.Value, "%", d.Percent.Uncertainty)
	}
	if d.PerYear != nil {
		text += "; " + amount(d.PerYear.Value, d.Unit+" per year", d.PerYear.Uncertainty)
	}
	switch {
	case d.Beyond == nil:
		text += "; the error is not known"
	case *d.Beyond:
		text += "; larger than the error"
	default:
		text += "; within the error"
	}
	w.line(depth, "difference, %s: %s", labelled(dicomReportLabels, d.Name), text)
}

func (w *reportText) findings(title string, list []dicomReportFinding) {
	w.line(0, "\n%s: %d", title, len(list))
	for i := range list {
		f := &list[i]
		w.line(1, "%s, %s: %s", f.ID, f.Organ, f.Meaning)
		w.field(2, "kind", textCode(f.Kind))
		if f.Confidence != nil {
			w.field(2, "confidence", dicomNumber(*f.Confidence))
		}
		w.lines(2, "reasons", f.Reasons)
		w.field(2, "decided", f.DecidedAt)
		w.field(2, "decided by", f.DecidedBy)
		if p := f.Place; p != nil {
			w.field(2, "place", p.Words)
			w.line(2, "centre: slice %d, row %d, column %d; %s, %s, %s mm in the axes of the patient", p.Centre.Slice, p.Centre.Row, p.Centre.Column,
				dicomNumber(p.CentreMm[0]), dicomNumber(p.CentreMm[1]), dicomNumber(p.CentreMm[2]))
		}
		w.measures(2, f.Measures)
		w.field(2, "unlike", textCodes(f.UnlikeSets))
		for _, p := range f.Percentiles {
			w.line(2, "percentile among cubes of %s: %s, of %s", textCode(p.Set), dicomNumber(p.Percentile), counted(p.Of, "cube"))
		}
		if f.OverTime != nil {
			w.overTime(2, f.OverTime)
		}
	}
}

// text is the report for a person or a model to read. The same report always
// gives the same text.
func (r *dicomReport) text() string {
	w := &reportText{}
	w.line(0, "Study report")
	w.field(0, "version of the report", fmt.Sprint(r.SchemaVersion))
	w.field(0, "generated", r.GeneratedAt)
	w.field(0, "software", r.Software)
	w.field(0, "note", r.Disclaimer)
	s := &r.Study
	w.line(0, "\nStudy")
	for _, f := range [][2]string{{"key", s.Key}, {"subject", s.SubjectID}, {"date", s.StudyDate}, {"kind of scan", s.Modality}, {"part of the body", s.BodyPart},
		{"sex", s.PatientSex}, {"age band", s.PatientAgeBand}} {
		w.field(1, f[0], f[1])
	}
	if s.PatientWeightKg != nil {
		w.field(1, "weight", dicomNumber(*s.PatientWeightKg)+" kg")
	}
	if s.PatientHeightM != nil {
		w.field(1, "height", dicomNumber(*s.PatientHeightM)+" m")
	}
	for i := range r.Series {
		e := &r.Series[i]
		w.line(0, "\nSeries %s", e.Ref)
		w.field(1, "key", e.Key)
		w.field(1, "reconstruction kernel", e.Kernel)
		w.field(1, "position of the patient, DICOM code", e.PatientPosition)
		w.field(1, "contrast agent, as the scan states", e.ContrastStated)
		w.field(1, "contrast agent, by the density of an organ", map[bool]string{true: "yes", false: "not seen"}[e.ContrastSeen])
		w.measures(1, e.Measures)
	}
	for i := range r.Organs {
		w.organ(&r.Organs[i])
	}
	for _, skipped := range r.NotReviewed {
		w.line(0, "\nNot reviewed: %s, because %s", skipped.Organ, skipped.Reason)
	}
	if len(r.KidneyAsymmetry) > 0 {
		w.line(0, "\nLeft kidney against right kidney")
		w.measures(1, r.KidneyAsymmetry)
	}
	w.patient(r.Patient)
	w.section("Spine", r.Spine)
	w.section("Aorta", r.Aorta)
	w.section("Body", r.Body)
	w.section("Abdominal wall", r.Wall)
	w.section("Bowel", r.Bowel)
	w.section("Vessels", r.Vessels)
	w.section("Appendix", r.Appendix)
	w.section("Tendon attachments", r.Entheses)
	w.published(r)
	w.stones(r.StoneFacts)
	w.hypotheses(r.Hypotheses)
	w.entered(r.Entered)
	w.findings("Findings a clinician confirmed", r.Findings.Confirmed)
	w.findings("Findings nobody decided about", r.Findings.Unconfirmed)
	w.findings("Findings a clinician rejected", r.Findings.Rejected)
	w.findings("Findings of earlier scans that this scan does not show", r.Findings.SeenBefore)
	w.line(0, "\nCompared with")
	for i := range r.References {
		w.reference(&r.References[i])
	}
	w.glossary(r)
	w.line(0, "")
	// The section about the patient has the missing facts in words.
	w.lines(0, "Limits", slices.DeleteFunc(slices.Clone(r.Limits), func(l string) bool { return strings.HasPrefix(l, dicomLimitNoFact) }))
	return w.String()
}

func (w *reportText) organ(o *dicomReportOrgan) {
	w.line(0, "\nOrgan: %s", o.Organ)
	w.field(1, "series", o.SeriesRef)
	w.field(1, "key of the outline", o.MaskKey)
	w.field(1, "outline", outlineWords(cmp.Or(o.Source, o.Method), o.Model))
	if o.Located && o.Confidence != nil {
		w.field(1, "confidence of the outline", dicomNumber(*o.Confidence))
	}
	for i := range o.OtherOutlines {
		other := &o.OtherOutlines[i]
		words := outlineWords(other.Source, other.Model)
		if other.Label != "" {
			words += fmt.Sprintf(" (outline %q)", other.Label)
		}
		w.line(1, "another outline, not used: %s, %s", words, labelled(dicomOutlineStates, other.ReviewStatus))
	}
	w.measures(1, o.Measures)
	w.overTime(1, &o.OverTime)
	w.lines(1, "notes", o.Notes)
}

func (w *reportText) reference(ref *dicomReportReference) {
	text := counted(ref.ReferenceSize, "cube")
	if ref.Insufficient {
		text += ", too few: " + ref.Reason
	}
	if d := ref.Demographics; d != nil {
		text += fmt.Sprintf(", filter: %s, %d left out, %d of unknown sex or age", textCode(d.Filter), d.LeftOut, d.Unknown)
	}
	if rate := falseMarks(ref.ExpectedFalseMarkRate); rate != "" {
		text += ", expected rate of false marks " + rate
	}
	w.line(1, "%s, %s: %s", ref.Organ, textCode(ref.Set), text)
}
