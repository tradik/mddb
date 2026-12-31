package main

import (
	"fmt"
	"strings"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/reference"
	"mddb/internal/review"
	"mddb/internal/stonefacts"
)

// Possible stones and published values in the text of a report.

// dicomStoneWords are the words for the measures of package stonefacts that have no
// other name in a report.
var dicomStoneWords = map[string]string{
	stonefacts.FactorSize: dicomReportLabels["stoneLargestDiameterMm"], stonefacts.FactorDensity: dicomReportLabels["stoneMeanHu"],
	stonefacts.FactorSkin: dicomReportLabels["skinDistanceMm"], stonefacts.FactorPosition: "third of the kidney",

	stonefacts.MeasureDensity: dicomReportLabels["stoneMeanHu"], stonefacts.MeasureSkin: dicomReportLabels["skinDistanceMm"],
	stonefacts.MeasureEllipsoid: dicomReportLabels["stoneEllipsoidVolumeMm3"], stonefacts.MeasureVolume: dicomReportLabels["stoneVolumeMm3"],
	stonefacts.MeasureLargestDiameter: dicomReportLabels["stoneLargestDiameterMm"], stonefacts.MeasureLowerThird: "in the lower third",
	stonefacts.MeasureShift: "distance between the two places in the kidney", "meanHu": dicomReportLabels["stoneMeanHu"],

	stonefacts.RelationBelow: "below the mark of", stonefacts.RelationAbove: "at or above the mark of", stonefacts.RelationBetween: "between the marks of",
	review.StatePresent: "found", review.StateAbsent: "not found", review.StateAmbiguous: "cannot be told", review.StateNotAssessed: "not looked for",
	"fullText": "full text", "published": "as published",

	stonefacts.ReasonNotAllRays:       "not every line reaches the skin",
	stonefacts.ReasonSkinOutsideField: "the skin lies outside the scanned field",
	stonefacts.ReasonNoTrunk:          "the outline of the trunk was not found",
}

// dicomNotMeasuredEnd ends the reason of a model that begins with a measure.
const dicomNotMeasuredEnd = " was not measured"

func stoneWord(code string) string { return labelled(dicomStoneWords, code) }

func measuredWords(v *measured.Value, unit string) string {
	return plainAmount(v.Value, unit, intervalError(v.Value, &v.Uncertainty))
}

func (w *reportText) stones(list []dicomReportStoneFacts) {
	if len(list) == 0 {
		return
	}
	w.line(0, "\nDense foci of the kidneys measured as possible stones")
	for i := range list {
		f := &list[i]
		w.line(1, "%s, %s", f.Finding, f.Organ)
		for n := range f.Measures {
			w.line(2, "%s", measureWords(&f.Measures[n]))
		}
		if len(f.PlanningFactors) > 0 {
			w.line(2, "beside marks for planning:")
		}
		for n := range f.PlanningFactors {
			w.line(3, "%s", factorWords(&f.PlanningFactors[n]))
		}
		for n := range f.OutcomeEstimates {
			w.estimate(&f.OutcomeEstimates[n])
		}
		if f.History != nil {
			w.stoneHistory(&f.History.History)
		}
		w.lines(2, "notes", f.Notes)
	}
	w.field(1, "note", list[0].Statement)
}

func factorWords(f *stonefacts.Factor) string {
	text := stoneWord(f.Name) + ": "
	switch {
	case f.Relation == stonefacts.RelationNotMeasured:
		return text + "not measured, " + stoneWord(f.Reason)
	case f.Value == nil:
		text += f.Text + ", the mark is the " + f.Reference + " third"
	default:
		marks := make([]string, len(f.References))
		for i, mark := range f.References {
			marks[i] = dicomNumber(mark)
		}
		switch f.Relation {
		case stonefacts.RelationBelow:
			marks = marks[:1]
		case stonefacts.RelationAbove:
			marks = marks[len(marks)-1:]
		}
		text += measuredWords(f.Value, f.Unit) + ", " + stoneWord(f.Relation) + " " + strings.Join(marks, " and ") + " " + f.Unit
	}
	if f.WithinError {
		text += ", but a mark lies within the error"
	}
	if f.Reason != "" {
		text += "; " + f.Reason
	}
	return text
}

// estimate writes what a published model says.
func (w *reportText) estimate(e *stonefacts.OutcomeEstimate) {
	w.line(2, "published rate, %s, %s, %s:", e.Name, e.Treatment, e.Outcome)
	if g := e.Estimate; g != nil {
		text := fmt.Sprintf("%s %% of the patients of the study with a score of %d", dicomNumber(g.Percent), g.Score)
		if g.LowPercent != nil && g.HighPercent != nil {
			text += fmt.Sprintf(", 95 %% confidence interval %s to %s, %s", dicomNumber(*g.LowPercent), dicomNumber(*g.HighPercent), stoneWord(g.IntervalBasis))
		}
		w.line(3, "%s", text)
	} else {
		reasons := make([]string, len(e.Reasons))
		for i, reason := range e.Reasons {
			if measure, missing := strings.CutSuffix(reason, dicomNotMeasuredEnd); missing {
				reason = stoneWord(measure) + dicomNotMeasuredEnd
			}
			reasons[i] = reason
		}
		w.line(3, "not applicable because %s", strings.Join(reasons, "; "))
	}
	if len(e.Possible) > 1 {
		w.line(3, "within the errors of the measurements the score can be another one, with rates from %s to %s %%", dicomNumber(*e.LowPercent), dicomNumber(*e.HighPercent))
	}
	for i := range e.Inputs {
		w.line(3, "%s", inputWords(&e.Inputs[i]))
	}
	w.line(3, "study group: %s. %s", counted(e.Population.Patients, "patient"), sentence(e.Population.Description))
	c := &e.Citation
	w.line(3, "source: %s. %s. %s %d;%s:%s. DOI %s. The numbers were compared with the %s.", c.Authors, c.Title, c.Journal, c.Year, c.Volume, c.Pages, c.DOI,
		stoneWord(e.CheckedAgainst))
	w.lines(3, "notes", e.Notes)
}

// inputWords say how a measurement stands to a limit of a model.
func inputWords(in *stonefacts.ModelInput) string {
	text := stoneWord(in.Measure) + ": "
	switch {
	case in.Value == nil:
		return text + "not measured"
	case in.Measure == stonefacts.MeasureLowerThird:
		text += map[bool]string{true: "no", false: "yes"}[in.Value.Value < 0.5]
	default:
		text += measuredWords(in.Value, dicomStoneUnits[in.Measure]) + ", " + map[bool]string{true: "below", false: "not below"}[in.Met] + " " + dicomNumber(in.Below)
	}
	if in.WithinError {
		text += ", but the limit lies within the error"
	}
	return text
}

// dicomStoneUnits are the units of the measures of a model.
var dicomStoneUnits = map[string]string{
	stonefacts.MeasureDensity: "HU", stonefacts.MeasureSkin: "mm", stonefacts.MeasureEllipsoid: "mm3", stonefacts.MeasureVolume: "mm3", stonefacts.MeasureLargestDiameter: "mm",
}

func (w *reportText) stoneHistory(h *stonefacts.History) {
	if len(h.Dates) < 2 {
		return
	}
	w.line(2, "over time:")
	for i := range h.Dates {
		d := &h.Dates[i]
		text := stoneWord(d.State)
		for _, m := range []struct {
			name, unit string
			value      *measured.Value
		}{{stonefacts.MeasureLargestDiameter, "mm", d.LargestDiameterMm}, {stonefacts.MeasureVolume, "mm3", d.VolumeMm3}, {"meanHu", "HU", d.MeanHu}} {
			if m.value != nil {
				text += "; " + stoneWord(m.name) + " " + measuredWords(m.value, m.unit)
			}
		}
		w.line(3, "%s: %s", d.Date, text)
	}
	for i := range h.Intervals {
		w.stoneInterval(&h.Intervals[i], "")
	}
	if h.Overall != nil {
		w.stoneInterval(h.Overall, ", first to last")
	}
}

func (w *reportText) stoneInterval(v *stonefacts.Interval, which string) {
	w.line(3, "from %s to %s, %s%s:", v.From, v.To, counted(v.Days, "day"), which)
	for i := range v.Changes {
		c := &v.Changes[i]
		text := stoneWord(c.Measure) + ": " + plainAmount(c.Change.Change, c.Unit, intervalError(c.Change.Change, &c.Uncertainty))
		if c.Percent != nil {
			text += "; " + dicomNumber(*c.Percent) + " %"
		}
		if c.PerYear != nil {
			text += "; " + dicomNumber(c.PerYear.PerYear) + " " + c.Unit + " per year"
		}
		switch {
		case c.NotJudged != "":
			text += "; not held against the error: " + c.NotJudged
		case c.BeyondMeasurementError:
			text += "; larger than the error"
		default:
			text += "; within the error"
		}
		w.line(4, "%s", text)
	}
}

// published writes the reference values for all parts of the report, with the
// statement about them once.
func (w *reportText) published(r *dicomReport) {
	first := true
	write := func(of string, list []reference.Assessment) {
		if len(list) == 0 {
			return
		}
		if first {
			w.line(0, "\nPublished reference values beside the measurements")
			w.line(1, "%s", reference.Statement)
			first = false
		}
		w.line(1, "%s:", of)
		for i := range list {
			text := strings.TrimSuffix(strings.TrimSpace(reference.RenderText(list[i], "en")), reference.Statement)
			for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
				w.line(2, "%s", line)
			}
		}
	}
	for i := range r.Organs {
		write(r.Organs[i].Organ, r.Organs[i].References)
	}
	for _, s := range []struct {
		of      string
		section *dicomReportSection
	}{{"spine", r.Spine}, {"aorta", r.Aorta}, {"body", r.Body}} {
		if s.section != nil {
			write(s.of, s.section.References)
		}
	}
}
