package dicom

import (
	"fmt"
	"math"
)

// Units of Measure.
const (
	UnitSquareMillimetre = "mm²"
	UnitCubicMillimetre  = "mm³"
)

// Measure is the physical size of one pixel or voxel. The zero Measure means it
// is not known.
type Measure struct {
	Size float64
	Unit string
}

// Known says whether there is a size.
func (m Measure) Known() bool { return m.Unit != "" }

// Of returns the size of n pixels or voxels, zero when it is not known.
func (m Measure) Of(n int64) float64 { return float64(n) * m.Size }

// Interval is a range of pixel values.
type Interval struct {
	Low, High float64
}

// maxHistogramBins is one bin for every level a 16-bit pixel can have.
const maxHistogramBins = 1 << 16

// SummaryOptions selects what is counted besides the basic statistics. Values
// are in the unit of Summary.ValueUnit.
type SummaryOptions struct {
	// Bins divides HistogramRange evenly; zero makes no histogram.
	Bins           int
	HistogramRange Interval
	// Intervals are counted one by one, both ends included. They may overlap.
	Intervals []Interval
}

// Summary holds plain statistics of pixel values. Padding pixels, marked by
// Pixel Padding Value, are left out of everything but Padding.
type Summary struct {
	// ValueUnit is "HU" for Hounsfield units, else the Rescale Type of the file,
	// else empty. Values are rescaled whenever the file has a slope and intercept.
	ValueUnit string
	Count     int64
	Padding   int64
	Min, Max  float64
	Mean      float64
	// StdDev is that of the whole population, not of a sample.
	StdDev float64
	// Histogram has a count per bin. A bin includes its lower end, the last one
	// its upper end too; Below and Above count what lies outside the range.
	Histogram    []int64
	Below, Above int64
	// InIntervals has a count for every one of SummaryOptions.Intervals.
	InIntervals []int64
	// Element is the size of one pixel or voxel: Element.Of(n) turns any of the
	// counts into mm² or mm³. It is unknown for a projection image without a
	// spacing that holds in the patient.
	Element Measure
}

// Summarizer adds up frames of one kind into a Summary.
type Summarizer struct {
	opts    SummaryOptions
	summary Summary
	started bool
	// squares is the sum of squared deviations from the mean.
	squares float64
}

// NewSummarizer starts a summary of pixels or voxels of the given size.
func NewSummarizer(opts SummaryOptions, element Measure) (*Summarizer, error) {
	if opts.Bins < 0 || opts.Bins > maxHistogramBins {
		return nil, fmt.Errorf("%w: number of histogram bins", ErrInvalidOption)
	}
	width := opts.HistogramRange.High - opts.HistogramRange.Low
	if opts.Bins > 0 && !(width > 0 && width <= math.MaxFloat64) {
		return nil, fmt.Errorf("%w: histogram range", ErrInvalidOption)
	}
	s := &Summarizer{opts: opts, summary: Summary{Element: element}}
	s.summary.InIntervals = make([]int64, len(opts.Intervals))
	if opts.Bins > 0 {
		s.summary.Histogram = make([]int64, opts.Bins)
	}
	return s, nil
}

// Add includes one frame of an instance, counted from zero. Frames whose values
// are in different units cannot be added up.
func (s *Summarizer) Add(in *Instance, frame int) error {
	if in.pixels.err != nil {
		return in.pixels.err
	}
	unit := in.Tech.RescaleType
	if in.Tech.IsHounsfield() {
		unit = unitHounsfield
	}
	if s.started && unit != s.summary.ValueUnit {
		return fmt.Errorf("%w: frames with different value units", ErrInvalidOption)
	}
	counts, padding, err := in.levelCounts(frame)
	if err != nil {
		return err
	}
	s.started = true
	s.summary.ValueUnit = unit
	s.summary.Padding += padding
	for code, n := range counts {
		if n > 0 {
			s.addValue(in.Tech.rescaled(in.pixels.layout.min+code), n)
		}
	}
	return nil
}

// Summary returns the result so far. Rounding in the running mean can carry it
// past the extremes, and the sum of squares below zero, when the values are
// large and almost equal; neither is let out.
func (s *Summarizer) Summary() Summary {
	out := s.summary
	if out.Count > 0 {
		out.Mean = min(max(out.Mean, out.Min), out.Max)
		out.StdDev = math.Sqrt(max(s.squares, 0) / float64(out.Count))
	}
	return out
}

// addValue counts a value that occurs n times.
func (s *Summarizer) addValue(v float64, n int64) {
	r := &s.summary
	if r.Count == 0 {
		r.Min, r.Max = v, v
	}
	r.Min, r.Max = min(r.Min, v), max(r.Max, v)
	r.Count += n
	// Welford's update, weighted: stable where a sum of squares would lose the
	// small spread of large values.
	delta := v - r.Mean
	r.Mean += delta * float64(n) / float64(r.Count)
	s.squares += delta * (v - r.Mean) * float64(n)

	for i, interval := range s.opts.Intervals {
		if v >= interval.Low && v <= interval.High {
			r.InIntervals[i] += n
		}
	}
	if s.opts.Bins > 0 {
		s.addToHistogram(v, n)
	}
}

func (s *Summarizer) addToHistogram(v float64, n int64) {
	r, span := &s.summary, s.opts.HistogramRange
	switch {
	case v < span.Low:
		r.Below += n
	case v > span.High:
		r.Above += n
	default:
		bin := int((v - span.Low) / (span.High - span.Low) * float64(s.opts.Bins))
		r.Histogram[max(0, min(bin, s.opts.Bins-1))] += n
	}
}

// PixelSize is the area of one pixel in the patient, unknown when the spacing
// does not hold there; see Technical.MeasurementSpacing.
func (in *Instance) PixelSize() Measure {
	spacing, basis := in.Tech.MeasurementSpacing()
	if basis != SpacingPatient {
		return Measure{}
	}
	return Measure{Size: spacing[0] * spacing[1], Unit: UnitSquareMillimetre}
}

// Summarize computes a Summary of one frame, counted from zero.
func (in *Instance) Summarize(frame int, opts SummaryOptions) (Summary, error) {
	s, err := NewSummarizer(opts, in.PixelSize())
	if err != nil {
		return Summary{}, err
	}
	err = s.Add(in, frame)
	return s.Summary(), err
}
