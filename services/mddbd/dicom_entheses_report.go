package main

import (
	"fmt"
	"strings"

	"mddb/internal/entheses"
)

// The section entheses of a report: the study itself, the dates before it, and
// what changed between them.

var (
	enthesisSiteLabels = map[string]string{
		entheses.SiteIliacCrest: "iliac crest", entheses.SiteSuperiorSpine: "anterior superior iliac spine", entheses.SiteInferiorSpine: "anterior inferior iliac spine",
		entheses.SiteIschium: "ischial tuberosity", entheses.SiteGreaterTrochanter: "greater trochanter", entheses.SiteLesserTrochanter: "lesser trochanter",
		entheses.SiteSymphysis: "pubic symphysis", entheses.SiteIliopsoasTendon: "iliopsoas tendon",
	}
	enthesisKindLabels = map[string]string{
		entheses.KindCalcification: "dense focus in the soft tissue, possibly calcium in a tendon", entheses.KindAtBone: "outgrowth of the bone, or calcium that touches it",
		entheses.KindVascular: "calcium that may belong to a vessel", entheses.KindPhlebolith: "small round focus that may be a vein stone",
	}
)

// enthesisPlace is a site with its side; the symphysis lies in the middle.
func enthesisPlace(site, side string) string {
	name := labelled(enthesisSiteLabels, site)
	if side == entheses.SideMiddle {
		return name
	}
	return side + " " + name
}

func enthesisMarks(e *entheses.Entheses) []string {
	var out []string
	for i := range e.PlacesToReview {
		p := &e.PlacesToReview[i]
		out = append(out, fmt.Sprintf("%s, %s: %s. %s", enthesisPlace(p.Site, p.Side), labelled(enthesisKindLabels, p.Kind), sentenceStart(strings.Join(p.Reasons, "; ")), clarityWords(p.Confidence)))
	}
	return out
}

func (l *dicomMeasures) addEntheses(e *entheses.Entheses) {
	if e.Status != entheses.StatusNotAssessable {
		l.add("enthesisPlacesToReview", new(float64(len(e.PlacesToReview))), nil)
	}
	for i := range e.Foci {
		f := &e.Foci[i]
		at := joinWords(enthesisPlace(f.Site, f.Side), fmt.Sprintf("focus %d", i+1))
		l.addMeasured("enthesisLongestMm", at, &f.DiametersMm[0])
		l.addMeasured("enthesisVolumeMm3", at, &f.VolumeMm3)
		l.addMeasured("enthesisMeanHu", at, &f.MeanHu)
		if f.Kind != entheses.KindAtBone {
			l.addMeasured("enthesisToBoneMm", at, &f.DistanceToBoneMm)
		}
	}
	m := &e.Iliopsoas
	l.addMeasured("iliopsoasAreaCm2", entheses.SideRight, m.Right.AreaCm2)
	l.addMeasured("iliopsoasAreaCm2", entheses.SideLeft, m.Left.AreaCm2)
	l.addMeasured("iliopsoasMeanHu", entheses.SideRight, m.Right.MeanHu)
	l.addMeasured("iliopsoasMeanHu", entheses.SideLeft, m.Left.MeanHu)
	if m.AreaDifference != nil {
		l.addMeasured("iliopsoasAreaDifferenceCm2", "", &m.AreaDifference.Value)
	}
	if m.DensityDifference != nil {
		l.addMeasured("iliopsoasDensityDifferenceHu", "", &m.DensityDifference.Value)
	}
}

func enthesesNotAssessed(e *entheses.Entheses) []string {
	out := []string{e.Statement}
	for _, r := range e.Reasons {
		out = append(out, r.Text)
	}
	for i := range e.Sites {
		if s := &e.Sites[i]; !s.Assessed {
			out = append(out, fmt.Sprintf("Not assessed, %s: %s.", enthesisPlace(s.Name, s.Side), s.Reason))
		}
	}
	for i, m := range []*entheses.Muscle{&e.Iliopsoas.Right, &e.Iliopsoas.Left} {
		if m.Reason != "" && e.Status != entheses.StatusNotAssessable {
			out = append(out, fmt.Sprintf("Not measured, %s iliopsoas: %s.", [2]string{entheses.SideRight, entheses.SideLeft}[i], m.Reason))
		}
	}
	return append(out, "Not assessed: "+strings.Join(e.NotAssessed, "; ")+".")
}

func reportEntheses(e *entheses.Entheses) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addEntheses(e)
	s.Measures = l
	s.Notes = enthesesNotAssessed(e)
	if e.Status != entheses.StatusNotAssessable {
		s.note("The iliopsoas muscles were measured %s.", e.Iliopsoas.Level)
	}
	for i := range e.Foci {
		if f := &e.Foci[i]; f.Kind == entheses.KindVascular || f.Kind == entheses.KindPhlebolith {
			s.note("Focus %d, %s: %s. It is not among the places to review.", i+1, enthesisPlace(f.Site, f.Side), labelled(enthesisKindLabels, f.Kind))
		}
	}
	s.close(enthesisMarks(e), e.Warnings)
	s.limits(e.Limits)
	return s
}

func enthesesAtDate(result any, d *dicomReportDate) {
	e, l := result.(*entheses.Entheses), dicomMeasures{}
	l.addEntheses(e)
	d.Measures, d.ToReview, d.Limits = l, enthesisMarks(e), append(enthesesNotAssessed(e), e.Warnings...)
}

func iliopsoasChanges(c *entheses.Comparison) []dicomNamedChange {
	m := &c.Iliopsoas
	return []dicomNamedChange{
		{"iliopsoasAreaCm2", entheses.SideRight, m.RightAreaCm2}, {"iliopsoasAreaCm2", entheses.SideLeft, m.LeftAreaCm2},
		{"iliopsoasMeanHu", entheses.SideRight, m.RightMeanHu}, {"iliopsoasMeanHu", entheses.SideLeft, m.LeftMeanHu},
	}
}

func focusChanges(f *entheses.FocusChange, at string) []dicomNamedChange {
	return []dicomNamedChange{{"enthesisLongestMm", at, f.LongestMm}, {"enthesisVolumeMm3", at, f.VolumeMm3}}
}

func enthesesBetween(before, after any, c *dicomReportChange) {
	found := entheses.Compare(before.(*entheses.Entheses), after.(*entheses.Entheses))
	c.Limits = append(append(c.Limits, found.Warnings...), found.Limits...)
	for i := range found.Foci {
		f := &found.Foci[i]
		at := enthesisPlace(f.Site, f.Side)
		if f.After != nil {
			at = joinWords(at, fmt.Sprintf("focus %d", *f.After+1))
		}
		c.addNamed(focusChanges(f, at))
		c.onOneDate(f.Status == entheses.StatusOnlyBefore, f.Status == entheses.StatusOnlyAfter, joinWords(at, "dense focus"), "the scan")
		if f.Status == entheses.StatusNotComparable {
			c.Limits = append(c.Limits, fmt.Sprintf("%s: a focus is not compared, because the site was not assessed on the other date.", sentenceStart(at)))
		}
	}
	c.addNamed(iliopsoasChanges(found))
}

func enthesesTrends([]any) (names []string, reason string) { return []string{"iliopsoasAreaCm2"}, "" }
