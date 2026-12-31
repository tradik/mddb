package hypotheses

import (
	"fmt"
	"math"
)

// span is a factor with its range, as fractions of 1.
type span struct{ low, value, high float64 }

// wilson is the two-sided 95 % interval of a rate seen in n patients.
func wilson(p float64, n int) (low, high float64) {
	const z = 1.959964
	m := float64(n)
	middle, half := p+z*z/(2*m), z*math.Sqrt(p*(1-p)/m+z*z/(4*m*m))
	by := 1 + z*z/m
	return max(0, min(p, (middle-half)/by)), min(1, max(p, (middle+half)/by))
}

func (s *Study) span(r StudiedRate) span {
	p := *r.Percent / 100
	low, high := wilson(p, s.Patients)
	if r.LowPercent != nil {
		low, high = *r.LowPercent/100, *r.HighPercent/100
	}
	return span{low, p, high}
}

// at is the rate a number of years after the treatment, on straight lines from 0
// at the treatment through the published points. ok is false after the last one.
func (s *Study) at(years float64) (out span, ok bool) {
	var before span
	from := 0.0
	for _, r := range s.Rates {
		here := s.span(r)
		if years <= r.Years {
			t := (years - from) / (r.Years - from)
			mix := func(a, b float64) float64 { return a + t*(b-a) }
			return span{mix(before.low, here.low), mix(before.value, here.value), mix(before.high, here.high)}, true
		}
		before, from = here, r.Years
	}
	return span{}, false
}

// published is the rate of the first study, with a range that spans those of all
// studies. ok is false when the first does not cover the time.
func (f *Factor) published(years float64) (span, bool) {
	var out span
	for i := range f.Studies {
		s := &f.Studies[i]
		here, ok := s.span(s.Rates[0]), years >= f.MinYears && years <= f.MaxYears
		if f.Cumulative {
			here, ok = s.at(years)
		}
		switch {
		case i == 0 && !ok:
			return span{}, false
		case i == 0:
			out = here
		case ok:
			out.low, out.high = min(out.low, here.low), max(out.high, here.high)
		}
	}
	return out, true
}

// source says how the numbers of a published factor come about.
func (f *Factor) source(years float64) string {
	interval := "published 95 % intervals"
	for _, s := range f.Studies {
		for _, r := range s.Rates {
			if r.LowPercent == nil {
				interval = "Wilson 95 % intervals computed here from the rate and the number of patients at the start; patients who left a study early make the true interval wider"
			}
		}
	}
	text := "value of the first study, range over all studies listed; " + interval
	if f.Cumulative {
		text = fmt.Sprintf("read at %.1f years after the treatment on straight lines between the published time points, starting from 0 at the treatment; ", years) + text
	}
	return text
}

// covers says which years the first study tells about.
func (f *Factor) covers() string {
	low, high := f.MinYears, f.MaxYears
	if f.Cumulative {
		rates := f.Studies[0].Rates
		low, high = 0, rates[len(rates)-1].Years
	}
	return fmt.Sprintf("the published rates cover %.1f to %.1f years after the treatment", low, high)
}
