package hypotheses

import (
	"errors"
	"fmt"
)

// Estimate is what the clinician enters for a factor, as a fraction of 1: a
// value, a range, or a value with its range.
type Estimate struct {
	Value *float64 `json:"value,omitempty"`
	Low   *float64 `json:"low,omitempty"`
	High  *float64 `json:"high,omitempty"`
}

// Settings are the inputs of the clinician by the id of the factor. One for a
// published factor replaces the published rate and counts as assumed.
type Settings struct {
	Factors map[string]Estimate `json:"factors"`
}

// ErrSettings marks inputs that cannot be used.
var ErrSettings = errors.New("hypotheses: invalid input")

func (e Estimate) check() error {
	low, high := 0.0, 1.0
	if (e.Low == nil) != (e.High == nil) || e.Low == nil && e.Value == nil {
		return errors.New("a value or both ends of a range are needed")
	}
	if e.Low != nil {
		if !within(e.Low, 0, 1) || !within(e.High, *e.Low, 1) {
			return errors.New("the range must lie between 0 and 1")
		}
		low, high = *e.Low, *e.High
	}
	if e.Value != nil && !within(e.Value, low, high) {
		return errors.New("the value must lie between 0 and 1 and inside its range")
	}
	return nil
}

func (s *Scenario) checkSettings(set Settings) error {
	for i := range s.Factors {
		f := &s.Factors[i]
		e, given := set.Factors[f.ID]
		if !given {
			continue
		}
		if f.Class == ClassMeasured {
			return fmt.Errorf("%w: %q is measured and cannot be entered", ErrSettings, f.ID)
		}
		if err := e.check(); err != nil {
			return fmt.Errorf("%w: %q: %w", ErrSettings, f.ID, err)
		}
	}
	for id := range set.Factors {
		if s.index(id) < 0 {
			return fmt.Errorf("%w: the scenario has no factor %q", ErrSettings, id)
		}
	}
	return nil
}

// checkPriors: the explanations exclude each other and are all that are
// considered, so their priors add up to 1.
func (m *model) checkPriors() error {
	const slack = 0.01 // priors are entered rounded
	sum, open := 0.0, false
	for _, r := range m.rows {
		p := &m.inputs[r[0]]
		sum += p.value
		open = open || p.open
	}
	if sum > 1+slack || !open && sum < 1-slack {
		return fmt.Errorf("%w: the priors add up to %.3g instead of 1", ErrSettings, sum)
	}
	return nil
}
