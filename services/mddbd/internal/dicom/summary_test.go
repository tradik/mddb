package dicom

import (
	"errors"
	"math"
	"testing"
)

func TestSummarizeFrame(t *testing.T) {
	d := xray("MONOCHROME1", 10, 20, 30, 40, 4095, 5).
		with(0x00280120, "US", u16(4095)).
		with(0x00181164, "DS", `0.1\0.1`)
	in := mustParse(t, d.file(uidExplicit), loadPixels)
	s, err := in.Summarize(0, SummaryOptions{
		Bins: 2, HistogramRange: Interval{10, 30}, Intervals: []Interval{{20, 40}},
	})
	check(t, "error", err, nil)
	check(t, "unit", s.ValueUnit, "")
	check(t, "count", s.Count, 5)
	check(t, "padding", s.Padding, 1)
	check(t, "range", [2]float64{s.Min, s.Max}, [2]float64{5, 40})
	approx(t, "mean", s.Mean, 21)
	approx(t, "deviation", s.StdDev, math.Sqrt((16*16+11*11+1+81+19*19)/5.0))
	// 10 is in the first bin, 20 and the upper end 30 in the second.
	checkSlice(t, "histogram", s.Histogram, 1, 2)
	check(t, "outside", [2]int64{s.Below, s.Above}, [2]int64{1, 1})
	checkSlice(t, "interval", s.InIntervals, 3)
	check(t, "detector spacing gives no size", s.Element.Known(), false)
	check(t, "no size", s.Element.Of(3), 0)

	d = d.with(0x00280030, "DS", `0.08\0.08`)
	s, _ = mustParse(t, d.file(uidExplicit), loadPixels).Summarize(0, SummaryOptions{})
	check(t, "corrected spacing", s.Element.Unit, "mm²")
	approx(t, "area", s.Element.Of(3), 3*0.0064)
}

func TestSignedPadding(t *testing.T) {
	d := ctSlice(explicitLE).with(0x00280120, "SS", u16(0xFFFE))
	in := mustParse(t, d.file(uidExplicit), loadPixels)
	check(t, "padding value", *in.Tech.PixelPaddingValue, -2)
	s, err := in.Summarize(0, SummaryOptions{})
	check(t, "error", err, nil)
	check(t, "padding", s.Padding, 1)
	check(t, "minimum", s.Min, -1002)

	other := 40000
	in.Tech.PixelPaddingValue = &other
	s, _ = in.Summarize(0, SummaryOptions{})
	check(t, "padding out of range", s.Padding, 0)
}

func TestSummarizerRefusals(t *testing.T) {
	for _, opts := range []SummaryOptions{
		{Bins: -1}, {Bins: maxHistogramBins + 1}, {Bins: 1}, {Bins: 1, HistogramRange: Interval{math.NaN(), 1}},
		{Bins: 1, HistogramRange: Interval{0, math.Inf(1)}},
	} {
		if _, err := (&Instance{}).Summarize(0, opts); !errors.Is(err, ErrInvalidOption) {
			t.Errorf("%+v: %v", opts, err)
		}
	}
	s, err := NewSummarizer(SummaryOptions{}, Measure{})
	check(t, "error", err, nil)
	check(t, "empty", s.Summary().Count, 0)
	list := stack(t, 0, 1)
	check(t, "first", s.Add(list[0], 0), nil)
	list[1].Tech.RescaleType = "US"
	check(t, "other unit", errors.Is(s.Add(list[1], 0), ErrInvalidOption), true)
	check(t, "no pixels", s.Add(&Instance{pixels: pixelStore{err: ErrNoPixelData}}, 0), ErrNoPixelData)
	check(t, "still one", s.Summary().Count, 12)
}
