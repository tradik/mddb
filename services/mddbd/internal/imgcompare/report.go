package imgcompare

import (
	"slices"
	"strings"
)

// fill writes the points and the summary of the comparison into the result.
func (c *comparison) fill(result *Result) {
	for i := range c.entries {
		result.Points = append(result.Points, c.point(i))
	}
	c.countPoints(&result.Summary)
	baseline := c.entries[c.baseline].ref()
	result.Summary.Baseline = &baseline
	if c.technicalOnly {
		result.Summary.Caveats = append(result.Summary.Caveats, caveatProjection)
		return
	}
	result.Summary.ValuesCompared = true
	c.fillMeasures(result)
	c.addRuleCaveats(result)
}

func (c *comparison) point(i int) Point {
	e := &c.entries[i]
	return Point{
		PointRef: e.ref(), Baseline: i == c.baseline, Status: e.status, Statement: c.pointStatement(i),
		Comparability: slices.DeleteFunc(slices.Clone(e.checks), func(check Check) bool { return check.Outcome == OutcomePass }),
		ChecksPassed:  codesWith(e.checks, OutcomePass), Measures: []MeasureResult{},
	}
}

func (c *comparison) pointStatement(i int) string {
	e := &c.entries[i]
	switch {
	case e.status == StatusLeftOut:
		return "Left out of the comparison. " + joinStatements(c.blocking(e.checks))
	case i == c.baseline:
		return "This point is the baseline."
	case e.status == StatusTechnicalOnly:
		return "Only the date and the technical differences are listed."
	case e.status == StatusFlagSuppressed:
		withheld := slices.DeleteFunc(slices.Clone(e.checks), func(check Check) bool { return check.Outcome != OutcomeSuppresses })
		return "Values are shown but not flagged. " + joinStatements(withheld)
	}
	return "Comparable with the baseline."
}

func joinStatements(checks []Check) string {
	statements := make([]string, len(checks))
	for i, check := range checks {
		statements[i] = check.Statement
	}
	return strings.Join(statements, " ")
}

func (c *comparison) countPoints(summary *Summary) {
	for i := range c.entries {
		e := &c.entries[i]
		switch e.status {
		case StatusComparable:
			summary.Comparable++
		case StatusFlagSuppressed:
			summary.FlagSuppressed++
		case StatusLeftOut:
			summary.LeftOut = append(summary.LeftOut, LeftOut{e.ref(), c.reasons(e)})
		}
	}
	slices.SortStableFunc(summary.LeftOut, func(a, b LeftOut) int {
		return strings.Compare(a.StudyDate, b.StudyDate)
	})
}

func (c *comparison) reasons(e *entry) []Reason {
	var reasons []Reason
	for _, check := range c.blocking(e.checks) {
		reasons = append(reasons, Reason{check.Code, check.Statement})
	}
	return reasons
}

func (c *comparison) fillMeasures(result *Result) {
	series := make([]Series, len(c.entries))
	for i := range c.entries {
		series[i] = c.entries[i].Series
	}
	measures, missing := selectMeasures(series, c.opts)
	result.Summary.NotMeasured = missing
	for m := range measures {
		for i, r := range c.follow(&measures[m]) {
			if c.entries[i].hasValues() {
				result.Points[i].Measures = append(result.Points[i].Measures, r)
			}
		}
	}
	for i := range result.Points {
		result.Summary.Candidates = append(result.Summary.Candidates, candidates(&result.Points[i])...)
	}
}

func candidates(p *Point) []Candidate {
	var found []Candidate
	for _, r := range p.Measures {
		if r.ReviewCandidate {
			found = append(found, Candidate{
				PointRef: p.PointRef, Measure: r.Measure, Value: *r.Value,
				Basis: r.Basis, Rule: r.Rule, Statement: r.Statement,
			})
		}
	}
	return found
}

// addRuleCaveats adds the limits that apply only to some comparisons.
func (c *comparison) addRuleCaveats(result *Result) {
	shortHistory, scalar := false, false
	for _, p := range result.Points {
		for _, r := range p.Measures {
			shortHistory = shortHistory || (p.Status != StatusLeftOut && r.Value != nil && r.Basis != BasisHistory)
			scalar = scalar || r.Kind == KindScalar
		}
	}
	if shortHistory {
		result.Summary.Caveats = append(result.Summary.Caveats, caveatShortHistory)
	}
	if scalar {
		result.Summary.Caveats = append(result.Summary.Caveats, caveatScalar)
	}
}
