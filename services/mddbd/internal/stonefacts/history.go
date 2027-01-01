package stonefacts

import (
	"errors"
	"fmt"
	"math"
	"time"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/review"
)

// Dated is what is known about one focus at a date.
type Dated struct {
	Date time.Time
	// State is one of the State constants of package review.
	State string
	// Facts are nil unless the focus was measured.
	Facts *Facts
	// PlaceMm is where the focus lies in the frame that all dates share, nil when
	// the kidney was not laid on that of the other dates. The place in the kidney
	// is taken then.
	PlaceMm *Vec
	// PlaceErrorMm is what is left of the motion after that, 0 for the default.
	PlaceErrorMm float64
}

// AtDate is the focus at one date.
type AtDate struct {
	Date  string `json:"date"`
	State string `json:"state"`
	// The measurements, nil when the focus was not measured.
	LargestDiameterMm *measured.Value `json:"largestDiameterMm"`
	VolumeMm3         *measured.Value `json:"volumeMm3"`
	MeanHu            *measured.Value `json:"meanHu"`
	Third             string          `json:"third,omitempty"`
}

// Difference is the change of one measure between two dates.
type Difference struct {
	// Measure is the name of the field in AtDate, or shiftMm.
	Measure string `json:"measure"`
	Unit    string `json:"unit"`
	measured.Change
	// PerYear is nil for dates less than MinRateDays apart.
	PerYear *measured.Rate `json:"perYear"`
}

// MeasureShift is the distance between the places of the focus in the kidney.
const MeasureShift = "shiftMm"

// MinRateDays is the shortest time a change per year is calculated from.
const MinRateDays = 30

// Interval is the time between two dates with measurements.
type Interval struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Days    int          `json:"days"`
	Changes []Difference `json:"changes"`
}

// History is one focus over the dates.
type History struct {
	Dates []AtDate `json:"dates"`
	// Intervals lead from each date with measurements to the next, Overall from the
	// first to the last; it is nil with fewer than three.
	Intervals []Interval `json:"intervals"`
	Overall   *Interval  `json:"overall"`
	// The dates without a measurement, by the reason.
	Absent      []string `json:"absent"`
	Ambiguous   []string `json:"ambiguous"`
	NotAssessed []string `json:"notAssessed"`
	// Factor is how many times its error a change must exceed.
	Factor float64 `json:"factor"`
}

// ErrDates marks dates that are not in rising order.
var ErrDates = errors.New("stonefacts: the dates must rise")

// Follow describes the changes of one focus over the dates, the oldest first. The
// caller has matched the foci. factor 0 is the default.
func Follow(dates []Dated, factor float64) (*History, error) {
	if factor == 0 {
		factor = measured.DefaultFactor
	}
	if !isPositive(factor) {
		return nil, fmt.Errorf("%w: the factor must be above 0", trunk.ErrOptions)
	}
	h := &History{Dates: []AtDate{}, Intervals: []Interval{}, Absent: []string{}, Ambiguous: []string{}, NotAssessed: []string{}, Factor: factor}
	var seen []*Dated
	var last *Dated
	for i := range dates {
		d := &dates[i]
		if last != nil && !d.Date.After(last.Date) {
			return nil, ErrDates
		}
		last = d
		at := AtDate{Date: d.Date.Format(time.DateOnly), State: d.State}
		if d.Facts != nil {
			at.LargestDiameterMm, at.VolumeMm3, at.MeanHu = &d.Facts.Size.LargestDiameterMm, &d.Facts.Size.VolumeMm3, &d.Facts.Density.MeanHu
			at.Third = d.Facts.Position.Third
			seen = append(seen, d)
		}
		h.Dates = append(h.Dates, at)
		switch d.State {
		case review.StateAbsent:
			h.Absent = append(h.Absent, at.Date)
		case review.StateAmbiguous:
			h.Ambiguous = append(h.Ambiguous, at.Date)
		case review.StateNotAssessed:
			h.NotAssessed = append(h.NotAssessed, at.Date)
		}
	}
	for i := 1; i < len(seen); i++ {
		h.Intervals = append(h.Intervals, between(seen[i-1], seen[i], factor))
	}
	if len(seen) > 2 {
		all := between(seen[0], seen[len(seen)-1], factor)
		h.Overall = &all
	}
	return h, nil
}

func between(a, b *Dated, factor float64) Interval {
	days := b.Date.Sub(a.Date).Hours() / 24
	out := Interval{From: a.Date.Format(time.DateOnly), To: b.Date.Format(time.DateOnly), Days: int(math.Round(days))}
	add := func(name, unit string, digits int, c measured.Change) {
		d := Difference{Measure: name, Unit: unit, Change: c}
		if days >= MinRateDays {
			rate := c.PerYear(days, digits)
			d.PerYear = &rate
		}
		out.Changes = append(out.Changes, d)
	}
	x, y := a.Facts, b.Facts
	add("largestDiameterMm", "mm", 1, measured.Between(x.Size.LargestDiameterMm, y.Size.LargestDiameterMm, 1, factor))
	add("volumeMm3", "mm³", 1, measured.Between(x.Size.VolumeMm3, y.Size.VolumeMm3, 1, factor))
	density := measured.Between(x.Density.MeanHu, y.Density.MeanHu, 0, factor)
	if x.Density.ContrastLimits || y.Density.ContrastLimits {
		density = density.Unjudged("contrast agent in one of the scans changes the density")
	}
	add("meanHu", "HU", 0, density)
	if shift, ok := shiftOf(a, b, factor); ok {
		add(MeasureShift, "mm", 1, shift)
	}
	return out
}

// shiftOf is how far the focus moved in the kidney.
func shiftOf(a, b *Dated, factor float64) (measured.Change, bool) {
	from, to := a.PlaceMm, b.PlaceMm
	left := max(a.PlaceErrorMm, b.PlaceErrorMm)
	if from == nil || to == nil {
		from, to, left = a.Facts.Position.FromKidneyCentreMm, b.Facts.Position.FromKidneyCentreMm, 0
	}
	if from == nil || to == nil {
		return measured.Change{}, false
	}
	if left == 0 {
		left = DefaultShiftErrorMm
	}
	voxel := func(f *Facts) float64 { return max(f.Size.VoxelMm[0], f.Size.VoxelMm[1], f.Size.VoxelMm[2]) / 2 }
	return measured.Between(measured.New(0, 1),
		measured.New(trunk.Length(trunk.Minus(*to, *from)), 1, measured.Even(basisResidual, left),
			measured.Even("half a voxel in each scan", math.Hypot(voxel(a.Facts), voxel(b.Facts)))),
		1, factor), true
}
