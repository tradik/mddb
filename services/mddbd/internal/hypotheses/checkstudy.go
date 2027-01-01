package hypotheses

import (
	"errors"
	"fmt"
)

// checkStudies refuses a rate whose source a reader could not look up.
func (f *Factor) checkStudies() error {
	if len(f.Studies) == 0 {
		return errors.New("a published factor needs a study")
	}
	if !f.Cumulative && (f.MinYears < 0 || !above(f.MaxYears, f.MinYears)) {
		return errors.New("a rate needs the years after the treatment it holds for")
	}
	for i := range f.Studies {
		if err := f.Studies[i].check(f.Cumulative); err != nil {
			return fmt.Errorf("study %d: %w", i+1, err)
		}
	}
	return nil
}

func (s *Study) check(cumulative bool) error {
	c := s.Citation
	switch {
	case c.Authors == "" || c.Title == "" || c.Journal == "" || c.Year == 0 || c.DOI == "":
		return errors.New("the citation needs authors, title, journal, year and doi")
	case s.Patients <= 0 || s.Population == "" || s.Outcome == "":
		return errors.New("the number of patients, the population and the outcome are needed")
	case s.CheckedAgainst != "abstract" && s.CheckedAgainst != "fullText":
		return errors.New("checkedAgainst must say what the numbers were compared with: abstract or fullText")
	case len(s.Rates) == 0 || !cumulative && len(s.Rates) > 1:
		return errors.New("a rate is needed, and more than one only over the years")
	}
	return s.checkRates(cumulative)
}

// checkRates checks the numbers of the rates and their order.
func (s *Study) checkRates(cumulative bool) error {
	years, percent := 0.0, 0.0
	for i, r := range s.Rates {
		if !within(r.Percent, 0, 100) {
			return fmt.Errorf("rate %d is not a rate", i+1)
		}
		if (r.LowPercent != nil || r.HighPercent != nil) && !(within(r.LowPercent, 0, *r.Percent) && within(r.HighPercent, *r.Percent, 100)) {
			return fmt.Errorf("the interval of rate %d does not hold the rate", i+1)
		}
		if cumulative && (!above(r.Years, years) || *r.Percent < percent) {
			return errors.New("cumulative rates must rise with the years")
		}
		years, percent = r.Years, *r.Percent
	}
	return nil
}

// above reports whether a is larger than b. It is false for NaN.
func above(a, b float64) bool { return a > b }

func within(p *float64, low, high float64) bool { return p != nil && *p >= low && *p <= high }
