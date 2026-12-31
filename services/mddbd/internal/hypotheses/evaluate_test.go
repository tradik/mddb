package hypotheses

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A table of three explanations worked out by hand: 0.14875, 0.0525 and 0.045.
func TestTableByHand(t *testing.T) {
	r := evaluated(t, plain(), followed(), plainInputs(about(0.35, 0.1, 0.7)))
	for i, want := range [][4]float64{{0.6041, 0.14875, 0.4979, 0.7126}, {0.2132, 0.0525, 0.0719, 0.3515}, {0.1827, 0.045, 0.1507, 0.2156}} {
		h := r.Hypotheses[i]
		near(t, h.ID, *h.Value, want[0], 0.0001)
		near(t, h.ID+" product", *h.Product, want[1], 1e-9)
		near(t, h.ID+" low", h.Low, want[2], 0.0002)
		near(t, h.ID+" high", h.High, want[3], 0.0002)
	}
	if r.Status != StatusCalculated || len(r.Missing) != 0 || len(r.Sensitivity) != 1 || r.Sensitivity[0].Factor != "d" || *r.AssumedShare != 1 {
		t.Errorf("%+v", r)
	}
	if len(r.Functions) != 1 || len(r.Functions[0].Points) != 11 || r.Functions[0].Points[0].At != 0.1 || *r.Functions[0].Points[10].Hypotheses[1].Value != r.Hypotheses[1].High {
		t.Errorf("%+v", r.Functions)
	}
}

// Without the input there is a range and a function of it, and no number.
func TestUnsetInput(t *testing.T) {
	set := plainInputs(Estimate{})
	delete(set.Factors, "d")
	r := evaluated(t, plain(), followed(), set)
	if r.Status != StatusNeedsInput || !slices.Equal(r.Missing, []string{"d"}) || r.Hypotheses[0].Value != nil || r.Hypotheses[0].Product != nil {
		t.Errorf("%+v", r)
	}
	// d = 0 and d = 1: 0.15 and 0 of the second explanation are added.
	near(t, "high", r.Hypotheses[0].High, 0.14875/0.19375, 0.0001)
	near(t, "low", r.Hypotheses[0].Low, 0.14875/0.34375, 0.0001)
	if len(r.Sensitivity) != 0 || r.AssumedShare != nil || len(r.Functions) != 1 {
		t.Fatalf("%+v", r)
	}
	near(t, "function", *r.Functions[0].Points[5].Hypotheses[0].Value, 0.14875/0.26875, 0.0001)
	if got := Missing(plain(), followed(), set); len(got) != 1 || got[0].ID != "d" {
		t.Error(got)
	}
	// With two of them every point is a range.
	delete(set.Factors, "a")
	r = evaluated(t, plain(), followed(), set)
	if len(r.Functions) != 2 || r.Functions[0].Points[3].Hypotheses[0].Value != nil {
		t.Errorf("%+v", r.Functions)
	}
	// A range without a value is an input, and the result still has no value.
	set = plainInputs(Estimate{Low: num(0.1), High: num(0.7)})
	r = evaluated(t, plain(), followed(), set)
	if r.Status != StatusCalculated || r.Hypotheses[0].Value != nil || len(r.Functions) != 1 {
		t.Errorf("%+v", r)
	}
	near(t, "range only", r.Hypotheses[1].High, 0.3515, 0.0002)
}

// Values drawn from the ranges never leave the range of the result.
func TestRangesHoldTheResult(t *testing.T) {
	scans := []Sighting{{Date: "2024-01-01", State: StateNotRaised}, {Date: "2025-01-01", State: StateRaised, FalseMarks: marks(1, 67)}}
	set := entered()
	set.Factors["seenIfPresent"] = about(0.8, 0.3, 0.95)
	s, e := Scenarios()[0], followed(scans...)
	r := evaluated(t, s, e, set)
	m, _, _, err := prepare(&s, &e, set)
	if err != nil {
		t.Fatal(err)
	}
	draw := rand.New(rand.NewSource(1)) //nolint:gosec // a test
	for range 5000 {
		picks := make([]pick, len(m.inputs))
		for i := range picks {
			picks[i] = pick{true, draw.Float64()}
		}
		got, ok := m.at(picks)
		for h, p := range got {
			if !ok || p < r.Hypotheses[h].Low-0.002 || p > r.Hypotheses[h].High+0.002 {
				t.Fatalf("%s: %g outside %+v", r.Hypotheses[h].ID, p, r.Hypotheses[h].Share)
			}
		}
	}
	again := evaluated(t, s, e, set)
	if !reflect.DeepEqual(r, again) {
		t.Error("two runs differ")
	}
}

func TestShippedScenario(t *testing.T) {
	r := evaluated(t, Scenarios()[0], followed(), entered())
	sum := 0.0
	for _, h := range r.Hypotheses {
		sum += *h.Value
		if *h.Value < h.Low || *h.Value > h.High || h.Low == h.High || len(h.Classes) != 3 {
			t.Errorf("%+v", h)
		}
	}
	near(t, "sum", sum, 1, 0.0002)
	if len(r.Missing) != 0 || factorOf(t, r, "seenIfPresent").Used || factorOf(t, r, "scansIfNew").Used {
		t.Errorf("without a scan between nothing is asked about it: %+v", r.Missing)
	}
	shares := 0.0
	for i, one := range r.Sensitivity {
		shares += one.Share
		if i > 0 && one.Swing > r.Sensitivity[i-1].Swing {
			t.Error("not ranked")
		}
	}
	near(t, "shares", shares, 1, 0.001)
	if r.Functions[0].Factor != r.Sensitivity[0].Factor || !(*r.AssumedShare > 0 && *r.AssumedShare < 1) {
		t.Errorf("%+v", r)
	}
	raw, _ := json.Marshal(r)
	for _, key := range []string{`"yearsSinceTreatment"`, `"assumedShare"`, `"atLow"`, `"value"`} {
		if !strings.Contains(string(raw), key) {
			t.Error("no", key)
		}
	}
	// Nothing entered: six inputs are missing, and a scan between asks for one more.
	if got := Missing(Scenarios()[0], followed(), Settings{}); len(got) != 6 {
		t.Error(got)
	}
	between := followed(Sighting{Date: "2024-01-01", State: StateNotRaised})
	if got := Missing(Scenarios()[0], between, Settings{}); len(got) != 7 {
		t.Error(got)
	}
	if r := evaluated(t, Scenarios()[0], between, entered()); factorOf(t, r, "scansIfNew").Value != nil || r.Status != StatusNeedsInput {
		t.Errorf("%+v", r)
	}
}

// The largest cause comes first, also when it is a measured one.
func TestRanking(t *testing.T) {
	set := entered()
	for id, e := range set.Factors {
		set.Factors[id] = exact(*e.Value)
	}
	set.Factors["newAtPlace"], set.Factors["fragmentRemains"] = about(0.35, 0.01, 1), exact(0.67)
	r := evaluated(t, Scenarios()[0], followed(), set)
	if r.Sensitivity[0].Factor != "newAtPlace" || r.Sensitivity[0].Class != ClassAssumed || len(r.Sensitivity) != 3 {
		t.Errorf("%+v", r.Sensitivity)
	}
	// One scan between that can be a false mark, all else fixed.
	set.Factors["newAtPlace"], set.Factors["recurrence"], set.Factors["seenIfPresent"] = exact(0.35), exact(0.26), exact(0.9)
	raised := followed(Sighting{Date: "2023-02-02", State: StateRaised, FalseMarks: marks(1, 20)})
	r = evaluated(t, Scenarios()[0], raised, set)
	if r.Sensitivity[0].Factor != "scansIfNew" || r.Functions[0].Factor != "scansIfNew" || *r.AssumedShare != 0 {
		t.Errorf("%+v", r.Sensitivity)
	}
	// Nothing moves: no ranking and no share.
	r = evaluated(t, plain(), followed(), plainInputs(exact(0.35)))
	if len(r.Sensitivity) != 0 || r.AssumedShare != nil || len(r.Functions) != 0 || r.Hypotheses[0].Low != *r.Hypotheses[0].Value {
		t.Errorf("%+v", r)
	}
}

func TestImpossible(t *testing.T) {
	set := plainInputs(exact(0))
	set.Factors["a"], set.Factors["e"] = exact(0), exact(0)
	if _, err := Evaluate(plain(), followed(), set); !errors.Is(err, ErrImpossible) {
		t.Error(err)
	}
	// The low end of the only input that is not 0 has no result.
	set.Factors["d"] = about(0.5, 0, 1)
	r := evaluated(t, plain(), followed(), set)
	if len(r.Sensitivity) != 0 || *r.Hypotheses[1].Value != 1 {
		t.Errorf("%+v", r)
	}
	set.Factors["d"] = Estimate{Low: num(0), High: num(1)}
	if r := evaluated(t, plain(), followed(), set); len(r.Functions[0].Points) != 10 {
		t.Errorf("%+v", r.Functions)
	}
}

func TestSettingsErrors(t *testing.T) {
	shipped := Scenarios()[0]
	for name, change := range map[string]func(map[string]Estimate){
		"unknown factor":  func(m map[string]Estimate) { m["other"] = exact(1) },
		"measured factor": func(m map[string]Estimate) { m["position"] = exact(1) },
		"empty":           func(m map[string]Estimate) { m["newAtPlace"] = Estimate{} },
		"half a range":    func(m map[string]Estimate) { m["newAtPlace"] = Estimate{Low: num(0.1)} },
		"range":           func(m map[string]Estimate) { m["newAtPlace"] = Estimate{Low: num(0.5), High: num(0.4)} },
		"value":           func(m map[string]Estimate) { m["newAtPlace"] = about(0.8, 0.1, 0.7) },
		"priors above 1":  func(m map[string]Estimate) { m["priorCleared"] = exact(0.9) },
		"priors below 1":  func(m map[string]Estimate) { m["priorCleared"] = exact(0.1) },
	} {
		set := entered()
		change(set.Factors)
		if _, err := Evaluate(shipped, followed(), set); !errors.Is(err, ErrSettings) {
			t.Errorf("%s: %v", name, err)
		}
		if got := Missing(shipped, followed(), set); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
	if _, err := Evaluate(Scenario{}, followed(), Settings{}); !errors.Is(err, ErrScenario) {
		t.Error(err)
	}
}
