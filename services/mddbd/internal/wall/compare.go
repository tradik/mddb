package wall

import (
	"fmt"
	"math"

	"mddb/internal/stats"
)

// The values of Comparison.AlignedBy.
const (
	AlignedByVertebrae = "vertebrae"
	AlignedByUmbilicus = "umbilicus"
)

// The values of PlaceChange.Status.
const (
	StatusBoth       = "both"
	StatusOnlyBefore = "onlyBefore"
	StatusOnlyAfter  = "onlyAfter"
)

const (
	// matchClock and matchMm are how far apart the same place may lie on two
	// dates, in hours of the clock and in mm of height.
	matchClock, matchMm = 1.0, 35.0
)

// Change is one measurement on both dates.
type Change struct {
	Measurement string  `json:"measurement"`
	Unit        string  `json:"unit"`
	Before      float64 `json:"before"`
	After       float64 `json:"after"`
	Change      float64 `json:"change"`
	// ChangePercent is nil when Before is 0.
	ChangePercent *float64           `json:"changePercent"`
	Uncertainty   *stats.Uncertainty `json:"uncertainty"`
	// BeyondMeasurementError: the change is larger than its uncertainty.
	BeyondMeasurementError *bool `json:"beyondMeasurementError"`
}

// PlaceChange is a place that was suggested on one of the dates or on both.
type PlaceChange struct {
	Status   string  `json:"status"`
	Kind     string  `json:"kind"`
	Location string  `json:"location"`
	Side     string  `json:"side,omitempty"`
	Level    string  `json:"level,omitempty"`
	Clock    float64 `json:"clock,omitempty"`
	// Before and After are the numbers of the place in PlacesToReview, nil on a
	// date without it.
	Before *int `json:"before"`
	After  *int `json:"after"`
	// Changes are empty for a place of one date. That it is missing on the other
	// may be due to the scan.
	Changes []Change `json:"changes"`
}

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	AlignedBy string `json:"alignedBy"`
	// ShiftMm is added to the heights of the earlier series.
	ShiftMm float64       `json:"shiftMm"`
	Places  []PlaceChange `json:"places"`
	// Midline is the change of the largest distance between the rectus muscles.
	Midline  *Change  `json:"midline"`
	Warnings []string `json:"warnings"`
}

// Compare matches the places of two results of the same person by their height
// and their place on the ring. The error is ErrNoMatch when the two have no
// landmark in common.
func Compare(before, after *Wall) (*Comparison, error) {
	c := &Comparison{Places: []PlaceChange{}, Warnings: []string{}}
	if err := c.align(before, after); err != nil {
		return nil, err
	}
	c.matchPlaces(before, after)
	c.midline(before, after)
	if off := math.Abs(before.SliceMm - after.SliceMm); off >= 1 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("The slices differ by %.1f mm, so small openings may show on one date only.", off))
	}
	return c, nil
}

// matchPlaces lists the places of both results, those seen after alone last.
func (c *Comparison) matchPlaces(before, after *Wall) {
	used := make([]bool, len(after.PlacesToReview))
	for i := range before.PlacesToReview {
		old := &before.PlacesToReview[i]
		j := c.closest(old, after.PlacesToReview, used)
		if j < 0 {
			p := changed(old, StatusOnlyBefore)
			p.Before = &i
			c.Places = append(c.Places, p)
			continue
		}
		used[j] = true
		now := &after.PlacesToReview[j]
		p := changed(now, StatusBoth)
		p.Before, p.After = &i, &j
		p.Changes = append(p.Changes, changesOf(old, now)...)
		c.Places = append(c.Places, p)
	}
	for j := range after.PlacesToReview {
		if !used[j] {
			p := changed(&after.PlacesToReview[j], StatusOnlyAfter)
			p.After = &j
			c.Places = append(c.Places, p)
		}
	}
}

// changesOf are the changes of the measurements that both places have.
func changesOf(old, now *PlaceToReview) (out []Change) {
	for _, name := range compared {
		a, okA := old.Measurements[name]
		b, okB := now.Measurements[name]
		if okA && okB {
			out = append(out, changeOf(name, a, b))
		}
	}
	return out
}

// midline compares the largest distance of the rectus muscles.
func (c *Comparison) midline(before, after *Wall) {
	a, b := before.Midline.Widest, after.Midline.Widest
	if a == nil || b == nil {
		return
	}
	m := changeOf("midlineWidthMm", *a, *b)
	c.Midline = &m
	if m.BeyondMeasurementError != nil && *m.BeyondMeasurementError {
		c.elsewhere(before.Midline.WidestAt, after.Midline.WidestAt)
	}
}

// compared are the measurements that are compared, in the order of the answer.
var compared = []string{
	MeasureOpeningWidth, MeasureOpeningLength, MeasureOpeningArea, MeasureVolume, MeasureHeight, MeasureSacWidth, MeasureSacLength,
	MeasureCalibre, MeasureExcess, MeasureAboveDiaphragm, MeasureHiatusWidth,
	MeasureSeparation, MeasureSeparationLength,
}

// align finds the difference in height from landmarks both results have.
func (c *Comparison) align(before, after *Wall) error {
	sum, n := 0.0, 0.0
	for _, a := range before.Levels {
		for _, b := range after.Levels {
			if a.Label == b.Label {
				sum, n = sum+b.ZMm-a.ZMm, n+1
			}
		}
	}
	switch {
	case n > 0:
		c.AlignedBy, c.ShiftMm = AlignedByVertebrae, round1(sum/n)
	case before.Umbilicus != nil && after.Umbilicus != nil:
		c.AlignedBy, c.ShiftMm = AlignedByUmbilicus, round1(after.Umbilicus.Centre.Mm[2]-before.Umbilicus.Centre.Mm[2])
		c.Warnings = append(c.Warnings, "The series are laid on each other by the umbilicus, which moves against the spine.")
		if !before.Umbilicus.Certain || !after.Umbilicus.Certain {
			c.Warnings = append(c.Warnings, "The umbilicus is doubtful in one of the series, so places may be matched wrongly.")
		}
	default:
		return ErrNoMatch
	}
	return nil
}

// elsewhere warns when the rectus muscles are farthest apart at another height
// than before, so that the change compares two parts of the wall.
func (c *Comparison) elsewhere(before, after *Place) {
	if before == nil || after == nil {
		return
	}
	if off := math.Abs(after.Mm[2] - before.Mm[2] - c.ShiftMm); off > matchMm {
		c.Warnings = append(c.Warnings, fmt.Sprintf("The rectus muscles are farthest apart at places %.0f mm from each other in height, so the change of the largest distance compares two parts of the wall.", off))
	}
}

// closest is the number of the place that matches best, -1 without one.
func (c *Comparison) closest(old *PlaceToReview, places []PlaceToReview, used []bool) int {
	best, least := -1, math.Inf(1)
	for j := range places {
		p := &places[j]
		if used[j] || p.Kind != old.Kind || p.Clock == 0 && p.Side != old.Side {
			continue
		}
		if p.Segment != nil && old.Segment != nil {
			if shared := c.overlap(old.Segment, p.Segment); shared > 0 && -shared < least {
				best, least = j, -shared
			}
			continue
		}
		hours := math.Abs(math.Remainder(p.Clock-old.Clock, 12))
		up := math.Abs(p.Centre.Mm[2] - old.Centre.Mm[2] - c.ShiftMm)
		if off := math.Hypot(hours/matchClock, up/matchMm); hours <= matchClock && up <= matchMm && off < least {
			best, least = j, off
		}
	}
	return best
}

// overlap is the height in mm two parts of the midline share. The largest distance
// can move a long way within one part, so the height it is at tells little.
func (c *Comparison) overlap(before, after *MidlineSegment) float64 {
	return min(before.TopZMm+c.ShiftMm, after.TopZMm) - max(before.BottomZMm+c.ShiftMm, after.BottomZMm)
}

func changed(p *PlaceToReview, status string) PlaceChange {
	return PlaceChange{Status: status, Kind: p.Kind, Location: p.Location, Side: p.Side, Level: p.Level, Clock: p.Clock, Changes: []Change{}}
}

func changeOf(name string, before, after Value) Change {
	const digits = 2
	off := after.Value - before.Value
	c := Change{
		Measurement: name, Unit: after.Unit, Before: before.Value, After: after.Value, Change: stats.Rounded(off, digits),
		Uncertainty: stats.Difference(digits, before.Uncertainty, after.Uncertainty),
	}
	c.BeyondMeasurementError = stats.Beyond(off, c.Uncertainty)
	if before.Value != 0 {
		percent := round1(100 * off / math.Abs(before.Value))
		c.ChangePercent = &percent
	}
	return c
}
