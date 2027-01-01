package stonefacts

import (
	"errors"
	"fmt"
	"slices"
)

// check reports why a model cannot be used.
func (m *Model) check() error {
	c := m.Citation
	switch {
	case m.ID == "" || m.Name == "" || m.Treatment == "" || m.Outcome == "":
		return errors.New("id, name, treatment and outcome are needed")
	case c.Authors == "" || c.Title == "" || c.Journal == "" || c.Year == 0 || c.DOI == "":
		return errors.New("the citation needs authors, title, journal, year and doi")
	case m.CheckedAgainst != "abstract" && m.CheckedAgainst != "fullText":
		return errors.New("checkedAgainst must say what the numbers were compared with: abstract or fullText")
	case m.Population.Patients <= 0 || m.Population.Description == "":
		return errors.New("the population needs its number of patients and a description")
	case len(m.Criteria) == 0 || len(m.Criteria) > len(measures):
		return errors.New("the number of criteria is not usable")
	}
	for i, c := range m.Criteria {
		if !slices.Contains(measures, c.Measure) || !isPositive(c.Below) {
			return fmt.Errorf("criterion %d needs a known measure and a number above 0", i+1)
		}
		if slices.ContainsFunc(m.Criteria[:i], func(o Criterion) bool { return o.Measure == c.Measure }) {
			return fmt.Errorf("%s is used twice", c.Measure)
		}
	}
	return m.checkRates()
}

func (m *Model) checkRates() error {
	groups := len(m.Criteria) + 1
	switch m.Scoring {
	case ScoringCount:
	case ScoringCombination:
		groups = 1 << len(m.Criteria)
	default:
		return errors.New("scoring must be count or combination")
	}
	if len(m.Rates) != groups {
		return fmt.Errorf("%d rates for %d groups", len(m.Rates), groups)
	}
	percent := func(p *float64) bool { return p != nil && *p >= 0 && *p <= 100 }
	for i, r := range m.Rates {
		if !percent(r.Percent) || r.Successes < 0 || r.Successes > r.Patients {
			return fmt.Errorf("rate %d is not a rate", i+1)
		}
		if (r.LowPercent != nil || r.HighPercent != nil) && !(percent(r.LowPercent) && percent(r.HighPercent) && *r.LowPercent <= *r.Percent && *r.HighPercent >= *r.Percent) {
			return fmt.Errorf("the interval of rate %d does not hold the rate", i+1)
		}
	}
	// Every group has its rate, so none has two.
	for group := range 1 << len(m.Criteria) {
		if m.rateOf(group) == nil {
			return errors.New("a group has no rate")
		}
	}
	return nil
}
