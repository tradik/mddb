package reference

import (
	"math"

	"mddb/internal/bodycomp/measured"
)

const (
	// central is the outermost percentile of the central 95 % of a group.
	central = 2.5
	// perHalfWidth is how many standard deviations half of that part is wide.
	perHalfWidth = 1.96
	// tail is the outermost percentile given from an assumed distribution. Its
	// tails are not known better.
	tail = 0.1
)

// bounds is the value with the ends of its interval. high is infinite for a lower
// bound.
type bounds struct{ low, at, high float64 }

func (r *Result) bounds() bounds {
	v := r.Compared
	b := bounds{v.Uncertainty.Low, v.Value, v.Uncertainty.High}
	if v.LowerBound {
		b.high = math.Inf(1)
	}
	return b
}

// place says where the value lies in a group.
func (r *Result) place(g *Group, s *Subject) {
	b := r.bounds()
	switch {
	case g.Distribution != nil:
		d := g.Distribution
		sd := 0.0
		if d.SD != nil {
			sd = *d.SD
		} else {
			sd = *d.HalfWidth95 / perHalfWidth
		}
		r.normal(b, interval{d.Mean, d.Mean}, sd)
	case g.Regression != nil:
		expected := g.Regression.of(s)
		if g.Regression.ResidualSD != nil {
			r.normal(b, expected, *g.Regression.ResidualSD)
			return
		}
		r.Expected = span(expected.low, expected.middle(), expected.high, 1)
		r.Notes = append(r.Notes, "The study gives no standard deviation around its regression, so there is no percentile.")
		if e := g.Regression.MeanAbsoluteError; e != nil {
			r.note("On average the persons of the study were %g %s away from the expected value.", *e, r.Unit)
		}
	case g.Percentiles != nil:
		r.percentiles(b, g.Percentiles)
	default:
		for i := range g.CutOffs {
			r.CutOffs = append(r.CutOffs, g.CutOffs[i].result(b, s))
		}
	}
}

// normal places a value in a normal distribution.
func (r *Result) normal(b bounds, expected interval, sd float64) {
	low, at, high := (b.low-expected.high)/sd, (b.at-expected.middle())/sd, (b.high-expected.low)/sd
	r.Expected = span(expected.low, expected.middle(), expected.high, 1)
	r.ZScore = span(low, at, high, 2)
	rank := func(z float64) Rank {
		p := 50 * math.Erfc(-z/math.Sqrt2)
		switch {
		case p < tail:
			return Rank{tail, SideBelow}
		case p > 100-tail:
			return Rank{100 - tail, SideAbove}
		}
		return Rank{Percent: measured.Rounded(p, 1)}
	}
	r.Percentile = &PercentileSpan{rank(at), rank(low), rank(high)}
	first, last := central, 100-central
	from, to := expected.middle()-perHalfWidth*sd, expected.middle()+perHalfWidth*sd
	r.Range = &Range{FromPercent: &first, ToPercent: &last, From: rounded(from), To: rounded(to)}
	r.Range.judge(b)
	r.Notes = append(r.Notes, "The percentile assumes a Gaussian distribution with the mean and the standard deviation of the study.")
}

// percentiles places a value between published percentiles.
func (r *Result) percentiles(b bounds, points []Point) {
	if dense(points) {
		r.Percentile = &PercentileSpan{rankIn(points, b.at), rankIn(points, b.low), rankIn(points, b.high)}
	}
	first, last := points[0], points[len(points)-1]
	for _, p := range points {
		if p.Percent == 50 {
			r.Expected = span(p.Value, p.Value, p.Value, 1)
		}
	}
	r.Range = &Range{}
	if len(points) > 1 || first.Percent < 50 {
		r.Range.FromPercent, r.Range.From = &first.Percent, &first.Value
	}
	if len(points) > 1 || first.Percent >= 50 {
		r.Range.ToPercent, r.Range.To = &last.Percent, &last.Value
	}
	r.Range.judge(b)
}

// widestGap is how many percent two published percentiles may lie apart for a
// value between them to be given one.
const widestGap = 50

func dense(points []Point) bool {
	for i := 1; i < len(points); i++ {
		if points[i].Percent-points[i-1].Percent > widestGap {
			return false
		}
	}
	return true
}

// rankIn takes the percentile from the straight line between the two points
// beside a value.
func rankIn(points []Point, v float64) Rank {
	last := points[len(points)-1]
	switch {
	case v < points[0].Value:
		return Rank{points[0].Percent, SideBelow}
	case v > last.Value:
		return Rank{last.Percent, SideAbove}
	}
	i := 1
	for i < len(points)-1 && v > points[i].Value {
		i++
	}
	if len(points) == 1 {
		return Rank{Percent: last.Percent}
	}
	a, b := points[i-1], points[i]
	return Rank{Percent: measured.Rounded(a.Percent+(b.Percent-a.Percent)*(v-a.Value)/(b.Value-a.Value), 1)}
}

// judge says on which side of the range a value lies, and whether its whole
// interval does.
func (r *Range) judge(b bounds) {
	from, to := math.Inf(-1), math.Inf(1)
	if r.From != nil {
		from = *r.From
	}
	if r.To != nil {
		to = *r.To
	}
	switch {
	case b.at < from:
		r.Side, r.BeyondMeasurementError = SideBelow, b.high < from
	case b.at > to:
		r.Side, r.BeyondMeasurementError = SideAbove, b.low > to
	default:
		r.Side, r.BeyondMeasurementError = SideWithin, b.low >= from && b.high <= to
	}
}

// of is the sum for a patient, over the ages the patient can have.
func (l *Linear) of(s *Subject) interval {
	sum := interval{l.Intercept, l.Intercept}
	for _, t := range l.Terms {
		v, _ := s.covariate(t.Covariate)
		a, b := t.Slope*v.low, t.Slope*v.high
		sum.low, sum.high = sum.low+min(a, b), sum.high+max(a, b)
	}
	return sum
}

func (c *CutOff) result(b bounds, s *Subject) CutOffResult {
	limit := c.of(s)
	if c.Cap != nil {
		if v, _ := s.covariate(c.Cap.Covariate); v.low > c.Cap.Above {
			limit = interval{c.Cap.Value, c.Cap.Value}
		}
	}
	out := CutOffResult{Value: measured.Rounded(limit.middle(), 1), Marks: c.Marks, DerivedAgainst: c.DerivedAgainst, Side: SideBelow}
	if b.at > limit.middle() || b.at == limit.middle() && c.Marks == SideAbove {
		out.Side = SideAbove
		out.BeyondMeasurementError = b.low > limit.high
		return out
	}
	out.BeyondMeasurementError = b.high < limit.low
	return out
}

func rounded(v float64) *float64 {
	v = measured.Rounded(v, 1)
	return &v
}

// span leaves out an end that is not known, which JSON cannot hold.
func span(low, at, high float64, digits int) *Span {
	s := &Span{Value: measured.Rounded(at, digits), Low: measured.Rounded(low, digits)}
	if !math.IsInf(high, 1) {
		high = measured.Rounded(high, digits)
		s.High = &high
	}
	return s
}
