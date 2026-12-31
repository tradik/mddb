// Package measured carries a measurement together with its measurement error and
// says whether a change between two dates is larger than that error.
//
// Every value has a list of sources of error, each with how far the true value
// may lie below and above the measured one. Sources are taken as independent, so
// they are combined as the root of the sum of their squares.
package measured

import (
	"math"
	"slices"
)

// Source is one cause of error of a value.
type Source struct {
	// Basis says in words what the bound accounts for.
	Basis string `json:"basis"`
	// Minus and Plus are how far the true value may lie below and above.
	Minus float64 `json:"minus"`
	Plus  float64 `json:"plus"`
	// Common marks a source that belongs to the comparison of two dates, such as
	// the level both are measured at. Between counts it once, at its larger size.
	Common bool `json:"-"`
}

// Even is a source with the same bound to both sides.
func Even(basis string, bound float64) Source {
	return Source{Basis: basis, Minus: math.Abs(bound), Plus: math.Abs(bound)}
}

// Interval is where the true value is expected.
type Interval struct {
	Low     float64  `json:"low"`
	High    float64  `json:"high"`
	Sources []Source `json:"sources"`
}

// Value is a measurement with its error.
type Value struct {
	Value       float64  `json:"value"`
	Uncertainty Interval `json:"uncertainty"`
	// LowerBound: a part was not seen, so the true value is at least Value and
	// has no known upper end.
	LowerBound bool `json:"lowerBound,omitempty"`
}

// New combines a value with its sources of error, rounded to digits.
func New(value float64, digits int, sources ...Source) Value {
	minus, plus := combined(sources)
	out := Value{Value: Rounded(value, digits)}
	out.Uncertainty = Interval{Low: Rounded(value-minus, digits), High: Rounded(value+plus, digits), Sources: slices.Clone(sources)}
	for i := range out.Uncertainty.Sources {
		s := &out.Uncertainty.Sources[i]
		s.Minus, s.Plus = Rounded(s.Minus, digits+1), Rounded(s.Plus, digits+1)
	}
	return out
}

// NotBelow moves the lower end of the interval up to a limit of what the value
// can be, such as 0 for a volume.
func (v Value) NotBelow(limit float64) Value {
	v.Uncertainty.Low = max(v.Uncertainty.Low, limit)
	return v
}

func combined(sources []Source) (minus, plus float64) {
	for _, s := range sources {
		minus, plus = math.Hypot(minus, s.Minus), math.Hypot(plus, s.Plus)
	}
	return minus, plus
}

// DefaultFactor is how many times the combined bound a change must exceed.
const DefaultFactor = 1.0

// Change is a value at two dates.
type Change struct {
	Before Value   `json:"before"`
	After  Value   `json:"after"`
	Change float64 `json:"change"`
	// Uncertainty of Change, from the sources of both values.
	Uncertainty Interval `json:"uncertainty"`
	// Percent of Before, nil when that is 0.
	Percent *float64 `json:"percent"`
	// BeyondMeasurementError: the change is larger than Factor times its bound.
	BeyondMeasurementError bool    `json:"beyondMeasurementError"`
	Factor                 float64 `json:"factor"`
	// NotJudged says why the change is not held against its error.
	NotJudged string `json:"notJudged,omitempty"`
}

// Between compares a value at two dates. more are sources of error of the
// comparison itself.
func Between(before, after Value, digits int, factor float64, more ...Source) Change {
	c := Change{Before: before, After: after, Factor: factor}
	change := after.Value - before.Value
	c.Change = Rounded(change, digits)
	var sources []Source
	common := map[string]int{}
	add := func(s Source, turned bool) {
		if turned { // what makes the earlier value larger makes the change smaller
			s.Minus, s.Plus = s.Plus, s.Minus
		}
		if at, ok := common[s.Basis]; ok && s.Common {
			sources[at].Minus, sources[at].Plus = max(sources[at].Minus, s.Minus), max(sources[at].Plus, s.Plus)
			return
		}
		if s.Common {
			common[s.Basis] = len(sources)
		}
		sources = append(sources, s)
	}
	for _, s := range before.Uncertainty.Sources {
		add(s, true)
	}
	for _, s := range slices.Concat(after.Uncertainty.Sources, more) {
		add(s, false)
	}
	minus, plus := combined(sources)
	c.Uncertainty = Interval{Low: Rounded(change-minus, digits), High: Rounded(change+plus, digits), Sources: sources}
	c.BeyondMeasurementError = change > 0 && change > factor*minus || change < 0 && -change > factor*plus
	if before.Value != 0 {
		percent := Rounded(100*change/math.Abs(before.Value), 1)
		c.Percent = &percent
	}
	if before.LowerBound || after.LowerBound {
		c = c.Unjudged("a part of the body or the object is outside the scanned field, so one of the values is a lower bound")
	}
	return c
}

// Unjudged takes the verdict back.
func (c Change) Unjudged(reason string) Change {
	c.BeyondMeasurementError, c.NotJudged = false, reason
	return c
}

// Rate is a change per year.
type Rate struct {
	PerYear float64 `json:"perYear"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
}

// PerYear spreads a change over the days between the dates.
func (c Change) PerYear(days float64, digits int) Rate {
	years := days / 365.25
	return Rate{Rounded(c.Change/years, digits), Rounded(c.Uncertainty.Low/years, digits), Rounded(c.Uncertainty.High/years, digits)}
}

// Rounded cuts a number to digits after the point.
func Rounded(v float64, digits int) float64 {
	by := math.Pow10(digits)
	return math.Round(v*by)/by + 0 // no -0
}
