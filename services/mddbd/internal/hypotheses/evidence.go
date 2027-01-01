package hypotheses

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// The kinds of a clinical event. EventNone records that no treatment was given.
const (
	EventShockWave          = "shockWave"
	EventUreteroscopy       = "ureteroscopy"
	EventPercutaneous       = "percutaneous"
	EventSpontaneousPassage = "spontaneousPassage"
	EventNone               = "none"
)

var treatments = []string{EventShockWave, EventUreteroscopy, EventPercutaneous}

// The values of Event.ClearedConfirmedByImaging.
const (
	ClearedYes     = "yes"
	ClearedNo      = "no"
	ClearedUnknown = "unknown"
)

// Event is something that happened to the patient, entered by the clinician.
type Event struct {
	// Date is written YYYY-MM-DD.
	Date string `json:"date"`
	Kind string `json:"kind"`
	// ClearedConfirmedByImaging: a scan after the event showed no stone. Empty is
	// unknown.
	ClearedConfirmedByImaging string `json:"clearedConfirmedByImaging,omitempty"`
	Note                      string `json:"note,omitempty"`
}

// The states of the place at a date.
const (
	StateDetected      = "detected"
	StateRaised        = review.StateRaised
	StateNotRaised     = review.StateNotRaised
	StateNotAssessable = review.StateNotAssessable
)

// Sighting is what a scan shows at the place of the focus.
type Sighting struct {
	// Date is written YYYY-MM-DD.
	Date  string `json:"date"`
	State string `json:"state"`
	// FalseMarks is how often other places of the organ are as dense, nil when it
	// was not counted.
	FalseMarks *stats.Frequency `json:"falseMarks,omitempty"`
}

// Evidence is what is known about one followed focus.
type Evidence struct {
	// Sightings are in the order of their dates, the oldest first.
	Sightings []Sighting `json:"sightings"`
	// DisplacementMm is the distance between the place of the focus at the last
	// date before the treatment and at the last date of all, with its error, which
	// includes what the registration left. Nil when it is not known.
	DisplacementMm *measured.Value `json:"displacementMm"`
	// MatchMm is how far apart two places may lie to be followed as one, 0 for
	// that of package review.
	MatchMm float64 `json:"matchMm,omitempty"`
	Events  []Event `json:"events"`
}

// ErrEvidence marks evidence that contradicts itself or cannot be read.
var ErrEvidence = errors.New("hypotheses: invalid evidence")

// dated is a sighting with its date.
type dated struct {
	Sighting

	at time.Time
}

// course is the evidence put in order around the treatment.
type course struct {
	match        float64
	displacement *measured.Value
	// treatment is nil without one.
	treatment   *Event
	treatedAt   time.Time
	before      []dated
	between     []dated
	last        *dated
	years       float64
	yearsBefore []float64 // from the treatment to each of between
}

func (e *Evidence) course() (*course, error) {
	c := &course{match: e.MatchMm, displacement: e.DisplacementMm}
	if c.match == 0 {
		c.match = review.MatchMm
	}
	if !above(c.match, 0) || c.displacement != nil && !within(&c.displacement.Value, 0, math.Inf(1)) {
		return nil, fmt.Errorf("%w: distances must not be below 0", ErrEvidence)
	}
	seen, err := e.assessable()
	if err != nil {
		return nil, err
	}
	if len(seen) > 0 {
		c.last = &seen[len(seen)-1]
	}
	if err := c.findTreatment(e.Events); err != nil || c.treatment == nil {
		return c, err
	}
	for i := range seen[:len(seen)-1] {
		// A scan of the day of the treatment was made to plan it.
		if d := seen[i]; d.at.After(c.treatedAt) {
			c.between, c.yearsBefore = append(c.between, d), append(c.yearsBefore, years(c.treatedAt, d.at))
		} else {
			c.before = append(c.before, d)
		}
	}
	c.years = years(c.treatedAt, c.last.at)
	return c, nil
}

func years(from, to time.Time) float64 { return to.Sub(from).Hours() / 24 / 365.25 }

// assessable are the sightings that say something.
func (e *Evidence) assessable() ([]dated, error) {
	var out []dated
	var last time.Time
	for i, s := range e.Sightings {
		at, err := time.Parse(time.DateOnly, s.Date)
		if err != nil || i > 0 && !at.After(last) {
			return nil, fmt.Errorf("%w: the dates must be written YYYY-MM-DD and rise", ErrEvidence)
		}
		last = at
		if !slices.Contains([]string{StateDetected, StateRaised, StateNotRaised, StateNotAssessable}, s.State) {
			return nil, fmt.Errorf("%w: the state %q is not known", ErrEvidence, s.State)
		}
		if f := s.FalseMarks; f != nil && !(f.Rate >= 0 && f.Rate <= f.Upper95 && f.Upper95 <= 1 && f.Trials > 0) {
			return nil, fmt.Errorf("%w: a rate of false marks is not a rate", ErrEvidence)
		}
		if s.State != StateNotAssessable {
			out = append(out, dated{s, at})
		}
	}
	return out, nil
}

// findTreatment takes the last treatment before the last date. The rates of the
// studies count from there.
func (c *course) findTreatment(events []Event) error {
	for i := range events {
		e := &events[i]
		at, err := time.Parse(time.DateOnly, e.Date)
		if err != nil {
			return fmt.Errorf("%w: the date of an event must be written YYYY-MM-DD", ErrEvidence)
		}
		treats := slices.Contains(treatments, e.Kind)
		if !treats && e.Kind != EventSpontaneousPassage && e.Kind != EventNone {
			return fmt.Errorf("%w: the event %q is not known", ErrEvidence, e.Kind)
		}
		if !slices.Contains([]string{"", ClearedYes, ClearedNo, ClearedUnknown}, e.ClearedConfirmedByImaging) {
			return fmt.Errorf("%w: clearedConfirmedByImaging must be yes, no or unknown", ErrEvidence)
		}
		if treats && c.last != nil && at.Before(c.last.at) && !at.Before(c.treatedAt) {
			c.treatment, c.treatedAt = e, at
		}
	}
	return nil
}
