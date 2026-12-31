package hypotheses

import (
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/stats"
)

func TestWilson(t *testing.T) {
	low, high := wilson(0.5, 100) // published tables: 0.404 to 0.596
	near(t, "low", low, 0.4038, 0.0001)
	near(t, "high", high, 0.5962, 0.0001)
	low, high = wilson(0, 10)
	near(t, "none", low, 0, 0)
	near(t, "none of 10", high, 0.2775, 0.0001)
}

// Half way between 1 and 3 years lies the middle of both rates.
func TestRateOverYears(t *testing.T) {
	s := Scenarios()[0]
	f := &s.Factors[s.index("recurrence")]
	for years, want := range map[float64]float64{0: 0, 0.5: 0.0175, 1: 0.035, 2: 0.1235, 3: 0.212, 5: 0.347} {
		got, ok := f.published(years)
		if !ok || got.low > got.value || got.high < got.value {
			t.Errorf("%g: %+v", years, got)
		}
		near(t, "rate", got.value, want, 1e-9)
	}
	at3, _ := f.published(3)
	_, high := wilson(0.28, 903)
	near(t, "the second study widens the range", at3.high, high, 1e-9)
	if _, ok := f.published(5.1); ok {
		t.Error("a rate after the last published year")
	}
	// A published interval is used as it is.
	own := Study{Patients: 10, Rates: []StudiedRate{{Percent: num(40), LowPercent: num(30), HighPercent: num(55)}}}
	if got := own.span(own.Rates[0]); got != (span{0.3, 0.4, 0.55}) {
		t.Error(got)
	}
	short := Factor{Cumulative: true, Studies: []Study{{Patients: 10, Rates: []StudiedRate{{Years: 5, Percent: num(50), LowPercent: num(50), HighPercent: num(50)}}},
		{Patients: 10, Rates: []StudiedRate{{Years: 1, Percent: num(90)}}}}}
	if got, _ := short.published(5); got != (span{0.5, 0.5, 0.5}) {
		t.Errorf("a study that ended earlier counts: %+v", got)
	}
}

// After the last published year the rate has to be entered.
func TestOutsideTheStudies(t *testing.T) {
	e := followed(Sighting{Date: "2024-01-01", State: StateDetected})
	e.Sightings[len(e.Sightings)-1].Date = "2032-01-01"
	set := entered()
	set.Factors["seenIfPresent"] = exact(0.9)
	r := evaluated(t, Scenarios()[0], e, set)
	f := factorOf(t, r, "recurrence")
	if len(r.Missing) != 2 || f.Class != ClassAssumed || f.Studies != nil || !strings.Contains(f.Basis, "cover 0.0 to 5.0 years") {
		t.Errorf("%v %+v", r.Missing, f)
	}
	if b := factorOf(t, r, "fragmentRemains").Basis; !strings.Contains(b, "0.6 to 8.0 years") {
		t.Error(b)
	}
	set.Factors["recurrence"], set.Factors["fragmentRemains"] = exact(0.5), exact(0.5)
	r = evaluated(t, Scenarios()[0], e, set)
	if f := factorOf(t, r, "recurrence"); len(r.Missing) != 0 || f.Class != ClassAssumed || *f.Value != 0.5 {
		t.Errorf("%+v", f)
	}
	// Evenly over time, 1 of 9 years: present 1/9 of the time.
	near(t, "even", *factorOf(t, r, "scansIfNew").Value, 0.9/9+0.05*8/9, 0.001)
}

func TestPosition(t *testing.T) {
	// The part of a normal distribution in space within 1, 2 and 3 deviations.
	for x, want := range map[float64]float64{1: 0.1987, 2: 0.7385, 3: 0.9707} {
		near(t, "ball", reached(x, 1), want, 0.0001)
	}
	near(t, "no error", reached(8, 0), 1, 0)
	c := course{match: 3, displacement: &measured.Value{Value: 1, Uncertainty: measured.Interval{Low: 0, High: 4}}}
	p := c.position()
	near(t, "low", p.low, 0.1987, 0.0001)
	near(t, "value", p.value, reached(1.7320508, 1), 1e-6)
	near(t, "high", p.high, 0.9707, 0.0001)
	v := measured.New(1, 1, measured.Even("a", 3), measured.Even("b", 4)).NotBelow(0)
	c = course{match: 5, displacement: &v}
	near(t, "from the sources", c.position().low, 0.1987, 0.0001)
}

// Two scans after the treatment: nothing raised, then raised. A focus that was
// always there gives (1-s)·s.
func TestScansBetween(t *testing.T) {
	scans := []Sighting{{Date: "2024-01-01", State: StateNotRaised}, {Date: "2026-01-01", State: StateRaised, FalseMarks: marks(2, 100)}}
	set := entered()
	set.Factors["seenIfPresent"] = about(0.8, 0, 1)
	r := evaluated(t, Scenarios()[0], followed(scans...), set)
	present, fresh := factorOf(t, r, "scansIfPresent"), factorOf(t, r, "scansIfNew")
	near(t, "present", *present.Value, 0.16, 1e-9)
	near(t, "the middle of the range is tried", present.High, 0.25, 1e-9)
	// Formed by 0.9993 and 3.0007 years, of 3.7700 years in all.
	s := Scenarios()[0]
	at := func(years float64) float64 {
		p, _ := s.Factors[s.index("recurrence")].published(years)
		return p.value
	}
	a, b := at(365/365.25)/at(1377/365.25), at(1096/365.25)/at(1377/365.25)
	near(t, "new", *fresh.Value, a*0.2*0.8+(b-a)*0.95*0.8+(1-b)*0.95*0.02, 0.0001)
	if r.Hypotheses[1].Low >= *r.Hypotheses[1].Value {
		t.Errorf("%+v", r.Hypotheses[1])
	}
	// A clear scan soon after the treatment speaks for a new stone.
	clear := set
	clear.Factors["seenIfPresent"] = exact(0.9)
	with := evaluated(t, Scenarios()[0], followed(scans[0]), clear)
	without := evaluated(t, Scenarios()[0], followed(), clear)
	if *with.Hypotheses[1].Value <= *without.Hypotheses[1].Value {
		t.Error("a clear scan changes nothing")
	}
	d := dated{Sighting: Sighting{State: StateRaised, FalseMarks: &stats.Frequency{Rate: 0, Upper95: 0.04, Trials: 60}}}
	if m := d.ifAbsent(); m.low != 0 || m.value != 0 || m.high < 0.04 {
		t.Error(m)
	}
	d.FalseMarks = nil
	if m := d.ifAbsent(); m != (span{0, 0.05, 0.05}) {
		t.Error(m)
	}
}
