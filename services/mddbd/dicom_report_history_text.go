package main

import (
	"fmt"
	"strings"
)

// The sections spine, aorta and body as text, in words.

// dicomFewTrends is how many trends are written out whatever they are of.
const dicomFewTrends = 8

// section writes one of them.
func (w *reportText) section(title string, s *dicomReportSection) {
	if s == nil {
		return
	}
	w.line(0, "\n%s", title)
	for i := range s.Measures {
		w.line(1, "%s", placedWords(&s.Measures[i]))
	}
	w.lines(1, "notes", s.Notes)
	if s.OverTime != nil {
		w.history(s.OverTime)
	}
}

// placedWords is a measure with its place. The largest diameter of the aorta names
// the part it lies in after it.
func placedWords(m *dicomReportMeasure) string {
	if m.Name == dicomAortaMax || m.At == "" {
		return measureWords(m)
	}
	return joinWords(m.At, measureWords(m))
}

func measureWords(m *dicomReportMeasure) string {
	if m.Name == dicomAortaMax && m.At != "" {
		return labelled(dicomReportLabels, m.Name) + ", in the " + m.At + ": " + m.amount(withoutBasis(m.Uncertainty))
	}
	return labelled(dicomReportLabels, m.Name) + ": " + m.amount(withoutBasis(m.Uncertainty))
}

func (w *reportText) history(t *dicomReportTime) {
	w.line(1, "over time:")
	for i := range t.Dates {
		w.historyDate(&t.Dates[i], i == len(t.Dates)-1)
	}
	followed := map[[2]string]bool{} // what changed, by name and place
	for i := range t.Changes {
		w.historyChange(&t.Changes[i], followed)
	}
	left := 0
	for i := range t.Trends {
		v := &t.Trends[i]
		if v.At != "" && len(t.Trends) > dicomFewTrends && !followed[[2]string{v.Name, v.At}] {
			left++
			continue
		}
		w.line(2, "trend, %s: %s, standard error %s, 95 %% confidence interval %s to %s, from %s", joinWords(v.At, labelled(dicomReportLabels, v.Name)),
			plainAmount(v.SlopePerYear, strings.TrimSuffix(v.Unit, "/year")+" per year", nil), dicomNumber(v.StandardError), dicomNumber(v.CI95.Low), dicomNumber(v.CI95.High), counted(v.Points, "date"))
	}
	if left > 0 {
		w.line(2, "%s not listed: the changes of what was measured did not reach a limit", counted(left, "more trend"))
	}
	w.field(2, "trend", t.TrendNote)
}

// historyDate writes the measures of a date, those of one place in a line. The
// marks of the study itself are in the notes.
func (w *reportText) historyDate(d *dicomReportDate, own bool) {
	if w.line(2, "%s:", dated(d.When, d.StudyDate)); d.NotMeasured != "" {
		w.line(3, "%s", d.NotMeasured)
		return
	}
	var places []string
	words := map[string][]string{}
	for i := range d.Measures {
		if sameAsLargest(d.Measures, &d.Measures[i]) {
			continue
		}
		at := d.Measures[i].At
		if d.Measures[i].Name == dicomAortaMax {
			at = "" // measureWords has it
		}
		if words[at] == nil {
			places = append(places, at)
		}
		words[at] = append(words[at], measureWords(&d.Measures[i]))
	}
	for _, at := range places {
		w.line(3, "%s", joinWords(at, strings.Join(words[at], "; ")))
	}
	if !own {
		w.lines(3, "notes", d.Notes)
		w.lines(3, "to review", d.ToReview)
		w.lines(3, "limits", d.Limits)
	}
}

func (w *reportText) historyChange(c *dicomReportChange, followed map[[2]string]bool) {
	days := ""
	if c.Days != nil {
		days = ", " + counted(*c.Days, "day")
	}
	if c.Overall {
		days += ", first to last"
	}
	w.line(2, "from %s to %s%s:", dated(c.From, c.FromDate), dated(c.To, c.ToDate), days)
	left := 0
	for i := range c.Differences {
		d := &c.Differences[i]
		if d.At != "" && !d.Flagged {
			left++
			continue
		}
		followed[[2]string{d.Name, d.At}] = true
		w.line(3, "%s", differenceWords(d))
	}
	if left > 0 {
		w.line(3, "%s did not reach a limit", counted(left, "more difference"))
	}
	w.lines(3, "limits", c.Limits)
}

func differenceWords(d *dicomReportDifference) string {
	text := fmt.Sprintf("%s: %s to %s, difference %s", joinWords(d.At, labelled(dicomReportLabels, d.Name)), dicomNumber(derefFloat64(d.Before, 0)),
		plainAmount(derefFloat64(d.After, 0), d.Unit, nil), plainAmount(d.Difference.Value, d.Unit, d.Difference.Uncertainty))
	if d.Percent != nil {
		text += "; " + plainAmount(d.Percent.Value, "%", nil)
	}
	if d.PerYear != nil {
		text += "; " + plainAmount(d.PerYear.Value, d.Unit+" per year", d.PerYear.Uncertainty)
	}
	switch {
	case d.Difference.Uncertainty == nil:
	case d.Beyond == nil:
		text += "; not held against the error"
	case *d.Beyond:
		text += "; larger than the error"
	default:
		text += "; within the error"
	}
	if d.Flagged {
		text += "; to review"
	}
	return text
}
