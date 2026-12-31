package hypotheses

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/stats"
)

func num(v float64) *float64 { return &v }

func exact(v float64) Estimate { return Estimate{Value: num(v)} }

func about(v, low, high float64) Estimate { return Estimate{num(v), num(low), num(high)} }

func near(t *testing.T, what string, got, want, by float64) {
	t.Helper()
	if !(math.Abs(got-want) <= by) {
		t.Errorf("%s: %g instead of %g", what, got, want)
	}
}

// followed is a stone treated between two scans and seen at its place again
// 1377 days later.
func followed(between ...Sighting) Evidence {
	mm := measured.New(2, 1, measured.Even("registration", 2), measured.Even("voxel", 1.3))
	mm = mm.NotBelow(0)
	seen := append([]Sighting{{Date: "2021-01-10", State: StateRaised}, {Date: "2023-01-01", State: StateDetected}, {Date: "2023-02-01", State: StateNotAssessable}}, between...)
	return Evidence{
		Sightings:      append(seen, Sighting{Date: "2026-10-09", State: StateDetected}),
		DisplacementMm: &mm,
		Events:         []Event{{Date: "2023-01-01", Kind: EventShockWave}},
	}
}

func marks(hits, trials int) *stats.Frequency {
	f := stats.RateOf(hits, trials)
	return &f
}

func entered() Settings {
	return Settings{map[string]Estimate{
		"priorResidual": about(0.35, 0.2, 0.5), "priorCleared": about(0.6, 0.4, 0.7), "priorUntouched": about(0.05, 0.01, 0.1),
		"fragmentStays": about(0.85, 0.7, 0.95), "newAtPlace": about(0.35, 0.1, 0.7), "calcificationStays": about(0.9, 0.8, 1),
	}}
}

// plain is a scenario of assumed factors only: products of two and one factor.
func plain() Scenario {
	assumed := func(id string) Factor {
		return Factor{ID: id, Name: "Input " + id, Class: ClassAssumed, Hint: "look it up"}
	}
	return Scenario{ID: "plain", Name: "Plain", Description: "d",
		Preconditions: []Precondition{{Check: CheckTreatment, Kinds: []string{EventShockWave}}, {Check: CheckSeenNow}},
		Hypotheses:    []Hypothesis{{"h1", "First", "p1", []string{"a", "b"}}, {"h2", "Second", "p2", []string{"c", "d"}}, {"h3", "Third", "p3", []string{"e"}}},
		Factors:       []Factor{assumed("p1"), assumed("p2"), assumed("p3"), assumed("a"), assumed("b"), assumed("c"), assumed("d"), assumed("e")},
	}
}

func plainInputs(same Estimate) Settings {
	return Settings{map[string]Estimate{"p1": exact(0.35), "p2": exact(0.6), "p3": exact(0.05),
		"a": exact(0.5), "b": exact(0.85), "c": exact(0.25), "d": same, "e": exact(0.9)}}
}

func evaluated(t *testing.T, s Scenario, e Evidence, set Settings) *Result {
	t.Helper()
	r, err := Evaluate(s, e, set)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func factorOf(t *testing.T, r *Result, id string) FactorValue {
	t.Helper()
	for _, f := range r.Factors {
		if f.ID == id {
			return f
		}
	}
	t.Fatal("no factor", id)
	return FactorValue{}
}
