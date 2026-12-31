package vessels

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

// Compare compares two results of the same person, vessel by vessel. The error is
// ErrPhase when the contrast agent was not at the same place, ErrNoMatch when no
// named vessel shows in both, or wraps ErrOptions.
func Compare(before, after *Vessels, opts CompareOptions) (*Comparison, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	if before.Contrast.State != after.Contrast.State {
		return nil, fmt.Errorf("%w: %s and %s", ErrPhase, before.Contrast.State, after.Contrast.State)
	}
	c := &Comparison{
		Phase: before.Contrast.State, Vessels: []VesselChange{}, OnlyBefore: []string{}, OnlyAfter: []string{}, ChangesToReview: []Change{},
		Warnings: compareWarnings(before, after, opts), Options: opts,
	}
	c.Calcium = c.change("", MeasureCalcium, "mm³", before.Calcium.VolumeMm3, after.Calcium.VolumeMm3, opts.CalciumChangeMm3)
	if before.Contrast.State == StateNone {
		return c, nil
	}
	a, b := named(before), named(after)
	for _, x := range a {
		if y, ok := find(b, x.Name); ok {
			c.vessel(x, y)
		} else {
			c.OnlyBefore = append(c.OnlyBefore, x.Name)
		}
	}
	for _, y := range b {
		if _, ok := find(a, y.Name); !ok {
			c.OnlyAfter = append(c.OnlyAfter, y.Name)
		}
	}
	if len(c.Vessels) == 0 {
		return nil, ErrNoMatch
	}
	return c, nil
}

// namedVessel is a vessel with its stations in one piece.
type namedVessel struct {
	Vessel
	stations []Station // with the distance from the origin of the vessel
	// starts is that distance for the first station of a segment.
	starts map[int]float64
}

// named lists the vessels with a name, the first one of each.
func named(v *Vessels) []namedVessel {
	var out []namedVessel
	for i := range v.Systems {
		s := &v.Systems[i]
		for _, x := range s.Vessels {
			if _, ok := find(out, x.Name); ok || x.Name == NameUnnamed {
				continue
			}
			n, from := namedVessel{Vessel: x, starts: map[int]float64{}}, 0.0
			for _, id := range x.Segments {
				last := 0.0
				n.starts[id] = from
				for _, st := range s.Segments[id-s.Segments[0].ID].Stations {
					last = st.DistanceMm
					st.DistanceMm += from
					n.stations = append(n.stations, st)
				}
				from += last
			}
			out = append(out, n)
		}
	}
	return out
}

func find(list []namedVessel, name string) (namedVessel, bool) {
	for _, x := range list {
		if x.Name == name {
			return x, true
		}
	}
	return namedVessel{}, false
}

// change compares a value and marks it when it is large enough.
func (c *Comparison) change(vessel, measurement, unit string, before, after Value, threshold float64, more ...measured.Source) Change {
	out := Change{Vessel: vessel, Measurement: measurement, Unit: unit, Threshold: threshold, Values: measured.Between(before, after, 1, measured.DefaultFactor, more...)}
	out.judge(c)
	return out
}

func (x *Change) judge(c *Comparison) {
	if c.Options.IntervalDays > 0 {
		rate := x.Values.PerYear(c.Options.IntervalDays, 2)
		x.PerYear = &rate
	}
	if x.Marked = x.Values.BeyondMeasurementError && math.Abs(x.Values.Change) >= x.Threshold; x.Marked {
		c.ChangesToReview = append(c.ChangesToReview, *x)
	}
}

const (
	positionMm = 10.0
	// shiftMm is how far a place along a vessel may be off in the other series,
	// and samePlaceMm how far apart two narrow places are the same one.
	shiftMm, samePlaceMm = 3.0, 8.0
)

func (c *Comparison) vessel(a, b namedVessel) {
	out := VesselChange{Name: a.Name, SegmentsBefore: a.Segments, SegmentsAfter: b.Segments, Changes: []Change{}, Positions: []Position{}}
	add := func(x Change) { out.Changes = append(out.Changes, x) }
	if a.OriginMm != nil && b.OriginMm != nil {
		add(c.change(a.Name, MeasureOrigin, "mm", *a.OriginMm, *b.OriginMm, c.Options.CalibreChangeMm))
	}
	if a.TypicalMm != nil && b.TypicalMm != nil {
		add(c.change(a.Name, MeasureTypical, "mm", *a.TypicalMm, *b.TypicalMm, c.Options.CalibreChangeMm))
	}
	if x, y := a.Narrowest, b.Narrowest; x != nil && y != nil {
		away := math.Abs(a.starts[x.Segment] + x.DistanceMm - b.starts[y.Segment] - y.DistanceMm)
		add(c.narrowing(a.Name, x, y, away))
	}
	add(c.change(a.Name, MeasureCalcium, "mm³", a.CalciumMm3, b.CalciumMm3, c.Options.CalciumChangeMm3))
	for at := positionMm / 2; ; at += positionMm {
		x, ex, okX := near(a.stations, at)
		y, ey, okY := near(b.stations, at)
		if at > min(length(a.stations), length(b.stations)) {
			break
		}
		if !okX || !okY {
			continue
		}
		out.Positions = append(out.Positions, Position{
			DistanceMm: at, CentreBefore: x.Centre, CentreAfter: y.Centre,
			Diameter: c.change(a.Name, MeasureDiameter, "mm", x.EquivalentMm, y.EquivalentMm, c.Options.CalibreChangeMm, measured.Even("place along the vessel", math.Max(ex, ey))),
		})
	}
	c.Vessels = append(c.Vessels, out)
}

// narrowing compares the narrowest places. When each series has its own, the
// change is that of the vessel and not of one place.
func (c *Comparison) narrowing(name string, a, b *Narrowing, away float64) Change {
	x := Change{Vessel: name, Measurement: MeasureNarrowing, Unit: "%", Threshold: c.Options.NarrowingChangePercent, Values: measured.Between(a.DiameterPercent, b.DiameterPercent, 0, measured.DefaultFactor)}
	// Without a narrow place the narrowest one lies anywhere.
	const shallow = 20
	if away > samePlaceMm && a.DiameterPercent.Value >= shallow && b.DiameterPercent.Value >= shallow {
		x.Values = x.Values.Unjudged("the narrowest place is not the same one in the two series")
	}
	x.judge(c)
	return x
}

func length(stations []Station) float64 { return stations[len(stations)-1].DistanceMm }

// near is the station next to a distance that can be compared, and how much the
// diameter changes over the error of the place.
func near(stations []Station, at float64) (s Station, slope float64, ok bool) {
	best, least := -1, positionMm/2
	low, high := math.Inf(1), math.Inf(-1)
	for i := range stations {
		x := &stations[i]
		if x.Disturbed != "" || x.BelowResolution {
			continue
		}
		away := math.Abs(x.DistanceMm - at)
		if away <= shiftMm {
			low, high = min(low, x.EquivalentMm.Value), max(high, x.EquivalentMm.Value)
		}
		if away < least {
			best, least = i, away
		}
	}
	if best < 0 {
		return Station{}, 0, false
	}
	return stations[best], max(0, high-low), true
}
