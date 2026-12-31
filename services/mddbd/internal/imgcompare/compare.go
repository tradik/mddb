package imgcompare

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// entry is a series with its part in the comparison.
type entry struct {
	Series

	status      Status
	checks      []Check
	suppressing []string
}

func (e *entry) ref() PointRef {
	return PointRef{StudyDate: e.StudyDate, SeriesKey: e.Key}
}

// comparison is the state of one Compare call.
type comparison struct {
	opts     Options
	entries  []entry
	baseline int
	// technicalOnly is set when the baseline is a projection X-ray.
	technicalOnly bool
}

// Compare orders the points by date, checks each against the baseline and
// follows every requested measure over time.
//
// Points without a valid date and repeated series keys are left out and listed
// in the summary. Unusable numbers (NaN, infinite, above 1e150, negative counts
// and volumes) count as not stored. Compare does not modify its input.
func Compare(points []Series, opts Options) Result {
	opts = opts.withDefaults()
	series, dropped := prepare(points)
	result := Result{
		Summary: Summary{
			Points: len(points), LeftOut: dropped, Candidates: []Candidate{},
			Rules:   Rules{MinChangePercent: opts.MinChangePercent, MaxZ: opts.MaxZ, MinHistory: MinHistory, MADFloorPercent: MADFloorPercent},
			Caveats: []string{caveatNotAligned, caveatWhatWasScan, caveatCandidate},
		},
		Points: []Point{},
	}
	if slices.ContainsFunc(series, func(s Series) bool { return s.MaskMethod != "" }) {
		result.Summary.Caveats = []string{caveatMasks, caveatCandidate}
	}
	if len(series) > 0 {
		c, found := newComparison(series, opts)
		c.fill(&result)
		if !found {
			result.Summary.Caveats = append(result.Summary.Caveats, caveatBaseline)
		}
	}
	result.Summary.Statement = summaryStatement(&result.Summary)
	return result
}

// prepare returns the series in timeline order and the points that cannot be
// placed on it.
func prepare(points []Series) (series []Series, dropped []LeftOut) {
	dropped = []LeftOut{}
	sorted := slices.Clone(points)
	slices.SortFunc(sorted, orderSeries)
	seen := map[string]bool{}
	for _, s := range sorted {
		ref := PointRef{StudyDate: s.StudyDate, SeriesKey: s.Key}
		if _, err := time.Parse(time.DateOnly, s.StudyDate); err != nil {
			dropped = append(dropped, LeftOut{ref, []Reason{{ReasonInvalidDate, "The study date is not a YYYY-MM-DD date."}}})
			continue
		}
		if seen[s.Key] {
			dropped = append(dropped, LeftOut{ref, []Reason{{ReasonDuplicateKey, "Another point has the same series key; the first one is used."}}})
			continue
		}
		seen[s.Key] = true
		series = append(series, s)
	}
	return series, dropped
}

// orderSeries sorts by date and key. Points equal in both are ordered by their
// content, so that the input order never decides which one is kept.
func orderSeries(a, b Series) int {
	if order := cmp.Or(strings.Compare(a.StudyDate, b.StudyDate), strings.Compare(a.Key, b.Key)); order != 0 {
		return order
	}
	return strings.Compare(fmt.Sprintf("%#v", a), fmt.Sprintf("%#v", b))
}

func newComparison(series []Series, opts Options) (c *comparison, baselineFound bool) {
	baseline, found := pickBaseline(series, opts.Baseline)
	c = &comparison{opts: opts, baseline: baseline, technicalOnly: series[baseline].isProjection()}
	for _, s := range series {
		c.entries = append(c.entries, c.classify(series[baseline], s))
	}
	return c, found
}

// pickBaseline finds the requested baseline, or the first point that others can
// be compared with. It reports false when the requested one does not exist.
func pickBaseline(series []Series, wanted string) (int, bool) {
	if wanted != "" {
		if i := slices.IndexFunc(series, func(s Series) bool { return s.Key == wanted }); i >= 0 {
			return i, true
		}
		if i := slices.IndexFunc(series, func(s Series) bool { return s.StudyDate == wanted }); i >= 0 {
			return i, true
		}
	}
	first := slices.IndexFunc(series, func(s Series) bool { return s.hasValues() && !s.hasGap() })
	return max(first, 0), wanted == ""
}

// classify checks a series against the baseline.
func (c *comparison) classify(baseline, s Series) entry {
	e := entry{Series: s, checks: Comparable(baseline, s), status: StatusComparable}
	e.suppressing = codesWith(e.checks, OutcomeSuppresses)
	switch blocking := c.blocking(e.checks); {
	case len(blocking) > 0:
		e.status = StatusLeftOut
	case c.technicalOnly:
		e.status = StatusTechnicalOnly
	case len(e.suppressing) > 0:
		e.status = StatusFlagSuppressed
	}
	return e
}

// blocking returns the checks that leave a point out. For projection X-ray the
// missing calibration is expected and reported once, not for every point.
func (c *comparison) blocking(checks []Check) []Check {
	return slices.DeleteFunc(slices.Clone(checks), func(check Check) bool {
		return check.Outcome != OutcomeBlocks || (c.technicalOnly && check.Code == CheckCalibration)
	})
}

func codesWith(checks []Check, outcome Outcome) []string {
	codes := []string{}
	for _, check := range checks {
		if check.Outcome == outcome {
			codes = append(codes, check.Code)
		}
	}
	return codes
}
