// Package stats describes sets of HU values and the errors of what is measured
// on them. The imaging module has each formula here once: a review, a
// comparison and a report give the same number for the same thing.
package stats

import "math"

// Uncertainty is how far a measurement may lie from the truth: the truth is
// expected between PlusMinus below and PlusMinus above the value. It is worked
// out from the scan itself, not from a study with patients.
type Uncertainty struct {
	PlusMinus float64 `json:"plusMinus"`
	// Basis lists what it comes from. Independent parts add by their squares.
	Basis []Term `json:"basis"`
	// Interval is given where the error is larger on one side, which Bias names.
	Interval *Interval `json:"interval,omitempty"`
	Bias     string    `json:"bias,omitempty"`
}

// Term is one source of error, in the unit of the measurement.
type Term struct {
	Source    string  `json:"source"`
	PlusMinus float64 `json:"plusMinus"`
}

// Interval holds the truth as far as it is known.
type Interval struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// The values of Term.Source.
const (
	// SourceVoxel: the outline may lie half a voxel off, an end one voxel.
	SourceVoxel = "voxelSize"
	// SourceThreshold: the outline repeated with a higher and a lower threshold.
	SourceThreshold = "threshold"
	// SourceNoise: twice the standard error of a mean.
	SourceNoise = "noise"
	// SourceMethod: the known error of the estimate itself.
	SourceMethod = "method"
	// SourceRegistration: what is left between two outlines laid on each other.
	SourceRegistration = "registration"
	// SourceCalibration: how far the values of two scans of the same tissue may
	// differ.
	SourceCalibration = "calibration"
	// SourceBefore and SourceAfter: the errors of the two values of a change.
	SourceBefore = "before"
	SourceAfter  = "after"
	// SourceFirst and SourceSecond: those of two values of one date.
	SourceFirst  = "first"
	SourceSecond = "second"
)

// BiasLow: the value is more likely too low than too high.
const BiasLow = "valueTooLow"

// CalibrationHU is the difference of the mean value of the same tissue between
// two scans that says nothing: the scale of a scanner is commonly accepted
// within 4 HU.
const CalibrationHU = 4

// Combine puts independent terms together and leaves out those that are
// nothing. The sum is rounded up, so that a bound does not become smaller.
func Combine(digits int, terms ...Term) *Uncertainty {
	var sum float64
	out := &Uncertainty{Basis: []Term{}}
	for _, t := range terms {
		t.PlusMinus = math.Abs(t.PlusMinus)
		sum += t.PlusMinus * t.PlusMinus
		if t.PlusMinus = Rounded(t.PlusMinus, digits+1); t.PlusMinus > 0 {
			out.Basis = append(out.Basis, t)
		}
	}
	by := math.Pow10(digits)
	out.PlusMinus = max(0, math.Ceil(math.Sqrt(sum)*by-1e-6)/by) // the ceiling of nothing is a negative zero
	return out
}

// Of is a term for an uncertainty that goes into another one; nil adds nothing.
func Of(source string, u *Uncertainty) Term {
	if u == nil {
		return Term{Source: source}
	}
	return Term{Source: source, PlusMinus: u.PlusMinus}
}

// Times is the uncertainty of a multiple of the measurement.
func (u *Uncertainty) Times(factor float64, digits int) *Uncertainty {
	if u == nil {
		return nil
	}
	terms := make([]Term, len(u.Basis))
	for i, t := range u.Basis {
		terms[i] = Term{t.Source, t.PlusMinus * factor}
	}
	return Combine(digits, terms...)
}

// Difference is the uncertainty of after less before; nil when one of the two
// has none. More terms are errors that only a difference has.
func Difference(digits int, before, after *Uncertainty, more ...Term) *Uncertainty {
	if before == nil || after == nil {
		return nil
	}
	return Combine(digits, append([]Term{Of(SourceBefore, before), Of(SourceAfter, after)}, more...)...)
}

// Ratio is the uncertainty of a/b, from the relative errors of both.
func Ratio(digits int, a, b float64, ofA, ofB *Uncertainty) *Uncertainty {
	if ofA == nil || ofB == nil || a == 0 || b == 0 {
		return nil
	}
	ratio := a / b
	return Combine(digits, Term{SourceFirst, ratio * ofA.PlusMinus / a}, Term{SourceSecond, ratio * ofB.PlusMinus / b})
}

// Beyond reports whether a change is larger than its uncertainty; nil when that
// is not known.
func Beyond(change float64, u *Uncertainty) *bool {
	if u == nil {
		return nil
	}
	return new(math.Abs(change) > u.PlusMinus)
}

// Rounded cuts a value to some digits after the point, without a negative zero.
func Rounded(v float64, digits int) float64 {
	by := math.Pow10(digits)
	return math.Round(v*by)/by + 0
}
