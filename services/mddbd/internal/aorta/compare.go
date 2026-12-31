package aorta

import "math"

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	// MatchedBy says how places were matched: by the bifurcation, by named
	// vertebrae, or by where the diameters run most alike.
	MatchedBy string `json:"matchedBy"`
	// ShiftMm is how much farther along the centreline a place lies in the later
	// series.
	ShiftMm          float64     `json:"shiftMm"`
	ShiftUncertainty Uncertainty `json:"shiftUncertainty"`
	// Segments lists the parts of 20 mm both series show, downstream.
	Segments []SegmentChange `json:"segments"`
	// Maximum has the largest diameters of the part both show.
	Maximum []Change `json:"maximum"`
	// Calcium is the change of the whole volume in that part, nil when the scans
	// cannot be compared; Warnings then has the reason.
	Calcium *Change `json:"calcium"`
	// ChangesToReview are the marked changes.
	ChangesToReview []Change       `json:"changesToReview"`
	Warnings        []string       `json:"warnings"`
	Options         CompareOptions `json:"options"`
}

// SegmentChange holds the changes of a part of the vessel. The stations are the
// first and the last one in each series.
type SegmentChange struct {
	StationsBefore [2]int   `json:"stationsBefore"`
	StationsAfter  [2]int   `json:"stationsAfter"`
	Zone           Zone     `json:"zone"`
	Level          string   `json:"level"`
	CentreBefore   Place    `json:"centreBefore"`
	CentreAfter    Place    `json:"centreAfter"`
	Changes        []Change `json:"changes"`
}

const (
	// segmentStations is the number of stations of a segment, and segmentLeast
	// how many of them have to be clear in both series.
	segmentStations, segmentLeast = 4, 2
	daysPerYear                   = 365.25
	// shortInterval in days: over less the change per year says little.
	shortInterval = 180
	// thickRatio is from which ratio of slice distances on edges are not measured
	// alike.
	thickRatio = 1.5

	MeasureEquivalent = "equivalentMm"
	MeasureVolume     = "calciumMm3"
)

// Compare compares two results of the same person along the vessel. The error is
// ErrNoMatch when they do not show enough of the same part, or wraps ErrOptions.
func Compare(before, after *Aorta, opts CompareOptions) (*Comparison, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	m, err := match(before, after)
	if err != nil {
		return nil, err
	}
	shift := m.shift
	c := &Comparison{
		MatchedBy: m.by, ShiftMm: rounded(shift, 1), ShiftUncertainty: uncertain(1, m.errors...), Segments: []SegmentChange{}, Maximum: []Change{},
		ChangesToReview: []Change{}, Options: opts,
	}
	alike := before.Contrast == after.Contrast
	c.Warnings = compareWarnings(before, after, m.by, opts)
	var pairs [][2]*Station
	for i := range before.Stations {
		if j := nearest(after.Stations, before.Stations[i].DistanceMm+shift); j >= 0 {
			pairs = append(pairs, [2]*Station{&before.Stations[i], &after.Stations[j]})
		}
	}
	for ; len(pairs) >= segmentStations; pairs = pairs[segmentStations:] {
		c.segment(pairs[:segmentStations], after.Stations, alike)
	}
	c.whole(before, after, shift, alike)
	return c, nil
}

func compareWarnings(before, after *Aorta, by string, opts CompareOptions) []string {
	out := []string{}
	if by == MatchedByShape {
		out = append(out, "Neither the bifurcation nor named vertebrae show in both series. Places are matched by the diameters and can be off along the vessel.")
	}
	if before.Contrast != after.Contrast {
		out = append(out, "Only one of the scans holds contrast agent, so calcium is not compared, and the edge of the vessel is found in different ways.")
	}
	if r := before.Calcium.ThresholdHu / after.Calcium.ThresholdHu; before.Contrast && after.Contrast && math.Abs(r-1) > 0.15 {
		out = append(out, "The blood has another density in the two series, so calcium is counted from another value on, which alone changes its volume.")
	}
	if a, b := before.SliceMm, after.SliceMm; max(a, b) > thickRatio*min(a, b) {
		out = append(out, "The slices of the two series differ in thickness or distance, which alone changes diameters and calcium a little.")
	}
	switch {
	case opts.IntervalDays == 0:
		out = append(out, "The time between the series is not known. A change of the diameter has to be read against it.")
	case opts.IntervalDays < shortInterval:
		out = append(out, "The series lie less than half a year apart, so an error of 1 mm makes a large change per year.")
	}
	return out
}
