package main

import (
	"fmt"
	"strings"

	"mddb/internal/appendix"
	"mddb/internal/bodycomp/measured"
)

// The section appendix of a report: the study itself, the dates before it, and
// what changed between them.

var (
	appendixKindLabels = map[string]string{
		appendix.KindAppendicolith: "dense object, possibly an appendicolith", appendix.KindDiameter: "diameter from the limit you set on",
		appendix.KindFat: "denser fat around it", appendix.KindFluid: "possible free fluid",
	}
	appendixPositionLabels = map[string]string{
		appendix.PositionRetrocaecal: "behind the caecum", appendix.PositionSubcaecal: "below the caecum", appendix.PositionPelvic: "down into the pelvis",
	}
)

// dicomNamedChange is a change by the name of its measure in a report, nil when a
// date lacks it.
type dicomNamedChange struct {
	name, at string
	change   *measured.Change
}

func appendixMarks(a *appendix.Appendix) []string {
	var out []string
	for i := range a.PlacesToReview {
		p := &a.PlacesToReview[i]
		out = append(out, fmt.Sprintf("%s: %s. %s", labelled(appendixKindLabels, p.Kind), strings.TrimSuffix(sentenceStart(strings.Join(p.Reasons, "; ")), "."), clarityWords(p.Confidence)))
	}
	return out
}

func (l *dicomMeasures) addAppendix(a *appendix.Appendix) {
	l.addMeasured("appendixDiameterMm", "", a.LargestDiameterMm)
	l.addMeasured("appendixLengthMm", "", a.LengthMm)
	l.addMeasured("appendixWallMm", "", a.Wall.ThicknessMm)
	l.addMeasured("appendixFatHu", "", a.Fat.AroundHu)
	l.addMeasured("appendixFatDifferenceHu", "", a.Fat.DifferenceHu)
	for i := range a.DenseContent {
		d := &a.DenseContent[i]
		at := fmt.Sprintf("dense object %d", i+1)
		l.addMeasured("appendixDenseLongestMm", at, &d.DiametersMm[0])
		l.addMeasured("appendixDenseHu", at, &d.MeanHu)
	}
}

// appendixNotAssessed begins with the status, on which everything depends.
func appendixNotAssessed(a *appendix.Appendix) []string {
	out := []string{a.Statement}
	for _, r := range a.Reasons {
		out = append(out, r.Text)
	}
	return append(out, "Not assessed: "+strings.Join(a.NotAssessed, "; ")+".")
}

func reportAppendix(a *appendix.Appendix) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addAppendix(a)
	s.Measures = l
	s.Notes = appendixNotAssessed(a)
	if a.LengthMm != nil {
		if a.Position.Name != nil {
			s.note("It runs %s.", labelled(appendixPositionLabels, *a.Position.Name))
		} else {
			s.note("Its position is not given: %s.", a.Position.Reason)
		}
		s.note("%s", a.FreeFluid.Statement)
		s.note("%d of %d checks were passed. That is the confidence of the algorithm and no probability.", passedChecks(a.Checks), len(a.Checks))
	}
	s.close(appendixMarks(a), withoutTexts(a.Warnings, a.Reasons))
	s.limits(a.Limits)
	return s
}

func passedChecks(all []appendix.Check) (n int) {
	for _, c := range all {
		if c.Passed {
			n++
		}
	}
	return n
}

// withoutTexts leaves out the warnings that repeat a reason.
func withoutTexts(warnings []string, reasons []appendix.Reason) []string {
	said := map[string]bool{}
	for _, r := range reasons {
		said[r.Text] = true
	}
	var out []string
	for _, w := range warnings {
		if !said[w] {
			out = append(out, w)
		}
	}
	return out
}

func appendixAtDate(result any, d *dicomReportDate) {
	a, l := result.(*appendix.Appendix), dicomMeasures{}
	l.addAppendix(a)
	d.Measures, d.ToReview, d.Limits = l, appendixMarks(a), append(appendixNotAssessed(a), withoutTexts(a.Warnings, a.Reasons)...)
}

func appendixChanges(c *appendix.Comparison) []dicomNamedChange {
	return []dicomNamedChange{
		{"appendixDiameterMm", "", c.LargestDiameterMm}, {"appendixLengthMm", "", c.LengthMm}, {"appendixWallMm", "", c.WallMm},
		{"appendixFatDifferenceHu", "", c.FatDifferenceHu},
	}
}

func (c *dicomReportChange) addNamed(all []dicomNamedChange) {
	for _, v := range all {
		if v.change != nil {
			c.addMeasured(v.name, v.at, v.change, false)
		}
	}
}

func appendixBetween(before, after any, c *dicomReportChange) {
	found := appendix.Compare(before.(*appendix.Appendix), after.(*appendix.Appendix))
	c.Limits = append(append(c.Limits, found.Warnings...), found.Limits...)
	c.addNamed(appendixChanges(found))
	c.onOneDate(found.Status == appendix.StatusOnlyBefore, found.Status == appendix.StatusOnlyAfter, "a tube that may be the appendix", "the scan")
}

func appendixTrends([]any) (names []string, reason string) {
	return nil, "No trend: the appendix fills and moves from hour to hour."
}
