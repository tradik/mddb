package imgcompare

import (
	"maps"
	"slices"
)

// The kinds of measure.
const (
	KindFraction = "fraction"
	KindVolume   = "volumeMm3"
	KindScalar   = "scalar"
)

// measure is one number that is followed over time.
type measure struct {
	id       string
	kind     string
	interval *Interval
	// label opens the statements about the measure.
	label string
	unit  string
	floor float64
	read  func(*Measurements) (float64, bool)
}

// selectMeasures returns the measures that at least one series has a value for,
// and the IDs of the requested ones that none has.
func selectMeasures(series []Series, opts Options) (measured []measure, missing []string) {
	for _, m := range requestedMeasures(series, opts) {
		if slices.ContainsFunc(series, func(s Series) bool {
			_, ok := m.valueOf(&s)
			return ok
		}) {
			measured = append(measured, m)
			continue
		}
		missing = append(missing, m.id)
	}
	return measured, missing
}

// requestedMeasures lists the volume of the masks when there are any, then
// intervals in the requested order, then scalars, each once.
func requestedMeasures(series []Series, opts Options) []measure {
	var all []measure
	if slices.ContainsFunc(series, func(s Series) bool { return s.Measurements.VolumeMm3 != nil }) {
		all = append(all, maskVolumeMeasure(opts.Floors.VolumeMm3))
	}
	for _, interval := range opts.Intervals {
		if opts.Values != ValuesVolume {
			all = append(all, fractionMeasure(interval, opts.Floors.Fraction))
		}
		if opts.Values != ValuesFraction {
			all = append(all, volumeMeasure(interval, opts.Floors.VolumeMm3))
		}
	}
	names := opts.Scalars
	if names == nil {
		names = scalarNames(series)
	}
	for _, name := range names {
		all = append(all, scalarMeasure(name, opts.Floors.Scalar))
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(all, func(m measure) bool {
		repeated := seen[m.id]
		seen[m.id] = true
		return repeated
	})
}

func scalarNames(series []Series) []string {
	names := map[string]bool{}
	for i := range series {
		for name := range series[i].Measurements.Scalars {
			names[name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

func fractionMeasure(interval Interval, floor float64) measure {
	return measure{
		id: KindFraction + ":" + interval.Name(), kind: KindFraction, interval: &interval, floor: floor,
		label: "The fraction of voxels in " + interval.Name() + " HU",
		read: func(m *Measurements) (float64, bool) {
			found, ok := m.interval(interval)
			if !ok || found.Voxels < 0 || m.ReferenceVoxels <= 0 {
				return 0, false
			}
			return float64(found.Voxels) / float64(m.ReferenceVoxels), true
		},
	}
}

func volumeMeasure(interval Interval, floor float64) measure {
	return measure{
		id: KindVolume + ":" + interval.Name(), kind: KindVolume, interval: &interval, floor: floor,
		label: "The volume in " + interval.Name() + " HU", unit: "mm³",
		read: func(m *Measurements) (float64, bool) {
			found, ok := m.interval(interval)
			if !ok || found.VolumeMm3 < 0 {
				return 0, false
			}
			return usable(found.VolumeMm3)
		},
	}
}

// maskVolumeMeasure is the volume of the mask itself. Its ID is its kind.
func maskVolumeMeasure(floor float64) measure {
	return measure{
		id: KindVolume, kind: KindVolume, floor: floor,
		label: "The volume of the mask", unit: "mm³",
		read: func(m *Measurements) (float64, bool) {
			if m.VolumeMm3 == nil || *m.VolumeMm3 < 0 {
				return 0, false
			}
			return usable(*m.VolumeMm3)
		},
	}
}

func scalarMeasure(name string, floor float64) measure {
	return measure{
		id: KindScalar + ":" + name, kind: KindScalar, floor: floor,
		label: "The value " + name,
		read: func(m *Measurements) (float64, bool) {
			v, ok := m.Scalars[name]
			if !ok {
				return 0, false
			}
			return usable(v)
		},
	}
}

// interval finds the counts of one interval. An interval with unusable bounds
// matches nothing: it could not be written as JSON.
func (m *Measurements) interval(wanted Interval) (IntervalMeasurement, bool) {
	i := slices.IndexFunc(m.Intervals, func(found IntervalMeasurement) bool { return found.Interval == wanted })
	if i < 0 || !wanted.valid() {
		return IntervalMeasurement{}, false
	}
	return m.Intervals[i], true
}

// valueOf reads the measure from a series on the HU scale; other series have no
// value that could be compared.
func (m *measure) valueOf(s *Series) (float64, bool) {
	if !s.hasValues() {
		return 0, false
	}
	return m.read(&s.Measurements)
}
