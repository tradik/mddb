package aorta

import "math"

// Change is one measurement in both series.
type Change struct {
	// Segment is the index in Segments, -1 for the whole vessel.
	Segment     int     `json:"segment"`
	Measurement string  `json:"measurement"`
	Unit        string  `json:"unit"`
	Before      float64 `json:"before"`
	After       float64 `json:"after"`
	Change      float64 `json:"change"`
	// Uncertainty is that of the change: the errors of both values and of the
	// place in the other series.
	Uncertainty Uncertainty `json:"uncertainty"`
	// BeyondMeasurementError: the change is larger than its uncertainty.
	BeyondMeasurementError bool `json:"beyondMeasurementError"`
	// ChangePercent is nil when Before is 0, PerYear when the interval is not
	// known.
	ChangePercent *float64 `json:"changePercent"`
	PerYear       *Rate    `json:"perYear"`
	Threshold     float64  `json:"threshold"`
	// Marked: the change reaches the threshold and is beyond the measurement
	// error.
	Marked bool `json:"marked"`
}

// Rate is a change per year with the interval it is expected in.
type Rate struct {
	Value     float64 `json:"value"`
	PlusMinus float64 `json:"plusMinus"`
	Low       float64 `json:"low"`
	High      float64 `json:"high"`
}

// measured is one value of a series with its error.
type measured struct{ value, error float64 }

// middleOf is the middle one of some values with the middle one of their errors.
func middleOf(values []measured) measured {
	v, e := make([]float64, len(values)), make([]float64, len(values))
	for i := range values {
		v[i], e[i] = values[i].value, values[i].error
	}
	return measured{median(v), median(e)}
}

// segment compares neighbouring stations. after are all stations of the later
// series.
func (c *Comparison) segment(pairs [][2]*Station, after []Station, alike bool) {
	first, last := pairs[0], pairs[len(pairs)-1]
	middle := pairs[len(pairs)/2]
	s := SegmentChange{
		StationsBefore: [2]int{first[0].Index, last[0].Index}, StationsAfter: [2]int{first[1].Index, last[1].Index},
		Zone: middle[1].Zone, Level: middle[1].Level, CentreBefore: middle[0].Centre, CentreAfter: middle[1].Centre,
	}
	var widest, equal [2][]measured
	var calcium [2]measured
	for _, p := range pairs {
		for i, station := range p {
			calcium[i].value += station.CalciumMm3
			calcium[i].error += station.CalciumUncertainty.PlusMinus
			if p[0].BoundaryClear && p[1].BoundaryClear {
				e := station.DiameterUncertainty.PlusMinus
				widest[i], equal[i] = append(widest[i], measured{station.MaxMm, e}), append(equal[i], measured{station.EquivalentMm, e})
			}
		}
	}
	at := len(c.Segments)
	if len(widest[0]) >= segmentLeast {
		place := variation(after, middle[1].DistanceMm, c.ShiftUncertainty.PlusMinus)
		s.Changes = append(s.Changes,
			c.change(at, MeasureDiameter, "mm", middleOf(widest[0]), middleOf(widest[1]), place, c.Options.DiameterChangeMm),
			c.change(at, MeasureEquivalent, "mm", middleOf(equal[0]), middleOf(equal[1]), place, c.Options.DiameterChangeMm))
	}
	if alike {
		// Calcium of a neighbouring place may be counted here in one of the two.
		place := 0.0
		for _, p := range pairs {
			place = max(place, p[0].CalciumMm3, p[1].CalciumMm3)
		}
		place *= min(1, c.ShiftUncertainty.PlusMinus/stationMm)
		s.Changes = append(s.Changes, c.change(at, MeasureVolume, "mm³", calcium[0], calcium[1], place, c.Options.CalciumChangeMm3))
	}
	c.Segments = append(c.Segments, s)
}

// variation is how much the diameter changes within some mm of a place.
func variation(stations []Station, distance, within float64) float64 {
	here, out := nearest(stations, distance), 0.0
	for i := range stations {
		if away := math.Abs(stations[i].DistanceMm - distance); stations[i].BoundaryClear && away <= max(within, stationMm) {
			// A station farther away than the error counts in part.
			out = max(out, math.Abs(stations[i].EquivalentMm-stations[here].EquivalentMm)*min(1, within/max(away, 1)))
		}
	}
	return out
}

// whole compares the largest diameters and the calcium of the common part. The
// place of the largest one may differ, so its match does not count.
func (c *Comparison) whole(before, after *Aorta, shift float64, alike bool) {
	widest, equal, calcium := commonPart(before.Stations, after.Stations, shift)
	widest2, equal2, calcium2 := commonPart(after.Stations, before.Stations, -shift)
	if widest.value > 0 && widest2.value > 0 {
		c.Maximum = append(c.Maximum,
			c.change(-1, MeasureDiameter, "mm", widest, widest2, 0, c.Options.DiameterChangeMm),
			c.change(-1, MeasureEquivalent, "mm", equal, equal2, 0, c.Options.DiameterChangeMm))
	}
	if alike {
		change := c.change(-1, MeasureVolume, "mm³", calcium, calcium2, 0, c.Options.CalciumChangeMm3)
		c.Calcium = &change
	}
}

// commonPart gives the largest diameters and the calcium of the stations that
// have one of the others beside them, shift mm further along.
func commonPart(stations, others []Station, shift float64) (widest, equal, calcium measured) {
	for i := range stations {
		s := &stations[i]
		if nearest(others, s.DistanceMm+shift) < 0 {
			continue
		}
		calcium.value += s.CalciumMm3
		calcium.error += s.CalciumUncertainty.PlusMinus
		if s.BoundaryClear && s.MaxMm > widest.value {
			widest = measured{s.MaxMm, s.DiameterUncertainty.PlusMinus}
		}
		if s.BoundaryClear && s.EquivalentMm > equal.value {
			equal = measured{s.EquivalentMm, s.DiameterUncertainty.PlusMinus}
		}
	}
	return widest, equal, calcium
}

// change sets two values against each other and notes the marked ones. place is
// the error from the place in the other series.
func (c *Comparison) change(segment int, name, unit string, before, after measured, place, threshold float64) Change {
	out := Change{
		Segment: segment, Measurement: name, Unit: unit, Before: rounded(before.value, 1), After: rounded(after.value, 1),
		Change: rounded(after.value-before.value, 1), Threshold: threshold,
		Uncertainty: uncertain(1, Term{Source: SourceBefore, PlusMinus: before.error}, Term{Source: SourceAfter, PlusMinus: after.error}, Term{Source: SourceMatching, PlusMinus: place}),
	}
	size := math.Abs(out.Change)
	out.BeyondMeasurementError = size > out.Uncertainty.PlusMinus
	out.Marked = size >= threshold && out.BeyondMeasurementError
	if out.Before != 0 {
		out.ChangePercent = pointer(100*out.Change/out.Before, 0)
	}
	if days := c.Options.IntervalDays; days > 0 {
		value := rounded(out.Change*daysPerYear/days, 1)
		off := uncertain(1, Term{PlusMinus: out.Uncertainty.PlusMinus * daysPerYear / days}).PlusMinus
		out.PerYear = &Rate{Value: value, PlusMinus: off, Low: rounded(value-off, 1), High: rounded(value+off, 1)}
	}
	if out.Marked {
		c.ChangesToReview = append(c.ChangesToReview, out)
	}
	return out
}
