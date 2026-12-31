package imgcompare

import (
	"math"

	"mddb/internal/stats"
)

// sample is the value of a measure at one entry.
type sample struct {
	entry *entry
	value float64
	// err is the uncertainty of the value, nil when it is not known.
	err *stats.Uncertainty
}

// follow evaluates one measure at every entry, in entry order.
func (c *comparison) follow(m *measure) []MeasureResult {
	values := make([]*sample, len(c.entries))
	for i := range c.entries {
		if value, ok := m.valueOf(&c.entries[i].Series); ok {
			values[i] = &sample{entry: &c.entries[i], value: value, err: c.entries[i].Measurements.Errors[m.id]}
		}
	}
	results := make([]MeasureResult, len(c.entries))
	for i := range c.entries {
		results[i] = c.evaluate(m, values, i)
	}
	return results
}

// evaluate judges the value of entry i against the other comparable entries.
func (c *comparison) evaluate(m *measure, values []*sample, i int) MeasureResult {
	r := MeasureResult{Measure: m.id, Kind: m.kind, Interval: m.interval, Basis: BasisNone}
	current := values[i]
	if current == nil {
		r.Statement = "No usable value is stored for this point."
		return r
	}
	shown := tidy(current.value)
	r.Value, r.Uncertainty = &shown, current.err
	if current.entry.status == StatusLeftOut {
		r.Statement = "This point is left out of the comparison."
		return r
	}
	if base := values[c.baseline]; base != nil && i != c.baseline {
		r.FromBaseline = changeFrom(m, base, current)
	}
	others, previous := references(values, i)
	if previous != nil {
		r.Previous = changeFrom(m, previous, current)
	}
	c.applyRule(&r, m, current, others, previous)
	return r
}

// references returns the values of the other comparable entries and the latest
// one before entry i.
func references(values []*sample, i int) (others []float64, previous *sample) {
	for j, s := range values {
		if j == i || s == nil || s.entry.status != StatusComparable {
			continue
		}
		others = append(others, s.value)
		if j < i {
			previous = s
		}
	}
	return others, previous
}

func changeFrom(m *measure, reference, current *sample) *Change {
	value := current.value
	change := &Change{
		PointRef: reference.entry.ref(), Value: tidy(reference.value),
		Difference: tidy(value - reference.value),
	}
	if percent, ok := percentChange(reference.value, value); ok {
		percent = tidy(percent)
		change.Percent = &percent
	}
	var scale []stats.Term
	if m.kind == KindScalar { // a value on the HU scale of two scans
		scale = append(scale, stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU})
	}
	change.Uncertainty = stats.Difference(1, reference.err, current.err, scale...)
	change.Beyond = stats.Beyond(change.Difference, change.Uncertainty)
	return change
}

// applyRule picks the rule the history allows and records its verdict.
func (c *comparison) applyRule(r *MeasureResult, m *measure, current *sample, others []float64, previous *sample) {
	switch {
	case len(others) == 0:
		r.Statement = "There is no other comparable point with this value."
	case len(others) >= MinHistory:
		c.applyBand(r, m, current, others)
	case previous == nil:
		r.Statement = "There is no earlier comparable point with this value." + textShortHistory
	case previous.value == 0:
		r.Statement = zeroStatement(m, r.Previous)
	default:
		c.applyThreshold(r, m, current, previous)
	}
}

func (c *comparison) applyBand(r *MeasureResult, m *measure, current *sample, others []float64) {
	band := newBand(current.value, others, m.floor, c.opts.MaxZ)
	outside := exceeds(math.Abs(band.Z), c.opts.MaxZ)
	r.Basis, r.Band = BasisHistory, band
	r.Statement = bandStatement(m, current.value, band, outside)
	if outside {
		beyond := stats.Beyond(current.value-band.Median, current.err)
		r.flag(current.entry.suppressing, beyond == nil || *beyond)
	}
}

// newBand builds the band from the other values. The spread never falls below
// 1 % of |median|, or below absoluteFloor when the median is 0.
func newBand(value float64, others []float64, absoluteFloor, maxZ float64) *Band {
	median, _ := Median(others)
	mad, _ := MAD(others)
	floor := math.Abs(median) * MADFloorPercent / 100
	if median == 0 {
		floor = absoluteFloor
	}
	spread := max(mad, floor)
	z, _ := ModifiedZ(value, median, spread)
	reach := maxZ * spread / zScale
	return &Band{
		Points: len(others), Median: tidy(median), MAD: tidy(spread), FloorApplied: floor > mad,
		Low: tidy(median - reach), High: tidy(median + reach), Z: tidy(z), MaxZ: maxZ,
	}
}

func (c *comparison) applyThreshold(r *MeasureResult, m *measure, current, previous *sample) {
	percent := *r.Previous.Percent
	outside := exceeds(math.Abs(percent), c.opts.MinChangePercent)
	r.Basis, r.Threshold = BasisThreshold, &Threshold{ChangePercent: percent, LimitPercent: c.opts.MinChangePercent}
	r.Statement = thresholdStatement(m, previous.entry.StudyDate, r.Threshold, outside)
	if !outside {
		return
	}
	suppressing := current.entry.suppressing
	if len(suppressing) == 0 {
		// Two series can each be within the limits of the baseline and still be
		// too far from each other, and this rule compares just these two.
		suppressing = codesWith(Comparable(previous.entry.Series, current.entry.Series), OutcomeSuppresses)
	}
	r.flag(suppressing, r.Previous.Beyond == nil || *r.Previous.Beyond)
}

// flag marks a value that left its band or threshold, unless a check forbids it
// or the difference is not beyond the measurement error.
func (r *MeasureResult) flag(suppressing []string, beyond bool) {
	if !beyond {
		r.WithinError = true
		r.Statement += textWithinError
		return
	}
	if len(suppressing) > 0 {
		r.SuppressedBy = suppressing
		r.Statement += suppressedStatement(suppressing)
		return
	}
	r.ReviewCandidate = true
	r.Statement += textForReview
}
