package reference

import (
	"errors"
	"fmt"
	"slices"
)

var covariates = []string{CovariateAge, CovariateHeight, CovariateWeight, CovariateBMI, CovariateBSA}

// check reports why a study cannot be used.
func (s *Study) check() error {
	c, p := &s.Citation, &s.Population
	switch {
	case s.ID == "":
		return errors.New("an id is needed")
	case c.Authors == "" || c.Title == "" || c.Journal == "" || c.Year == 0 || c.DOI == "":
		return errors.New("the citation needs authors, title, journal, year and doi")
	case s.CheckedAgainst != "abstract" && s.CheckedAgainst != "fullText":
		return errors.New("checkedAgainst must say what the numbers were compared with: abstract or fullText")
	case p.N <= 0 || p.Country == "" || p.Description == "":
		return errors.New("the population needs its number of persons, its country and a description")
	}
	if !slices.ContainsFunc(p.Covers, func(l Limits) bool { return l.Covariate == CovariateAge }) {
		return errors.New("the population needs the ages it covers")
	}
	return checkLimits(p.Covers, func(l *Limits) error {
		if l.Basis != BasisStated && l.Basis != BasisSpread && l.Basis != BasisAdults {
			return errors.New("needs a basis: stated, meanPlusMinus2Sd or adultsOnly")
		}
		return nil
	})
}

// checkLimits checks a list of ranges, with more for each of them.
func checkLimits(list []Limits, more func(*Limits) error) error {
	for i := range list {
		l := &list[i]
		err := more(l)
		switch {
		case !slices.Contains(covariates, l.Covariate):
			err = errors.New("is not a known covariate")
		case slices.ContainsFunc(list[:i], func(o Limits) bool { return o.Covariate == l.Covariate }):
			err = errors.New("is limited twice")
		case l.From == nil && l.To == nil, l.From != nil && l.To != nil && *l.From > *l.To:
			err = errors.New("needs a lower or an upper limit, in this order")
		}
		if err != nil {
			return fmt.Errorf("%q %w", l.Covariate, err)
		}
	}
	return nil
}

// check reports why an entry cannot be used.
func (e *Entry) check() error {
	switch {
	case e.ID == "" || e.Measurement == "" || e.Place == "" || e.Unit == "" || e.Definition == "":
		return errors.New("id, measurement, place, unit and definition are needed")
	case !slices.Contains([]string{MatchSame, MatchClose, MatchDifferent}, e.DefinitionMatch):
		return errors.New("definitionMatch must be same, close or different")
	case (e.DefinitionMatch == MatchSame) != (e.DefinitionDifference == ""):
		return errors.New("definitionDifference must name the difference, unless the definitions are the same")
	case !slices.Contains([]string{ContrastWithout, ContrastWith, ContrastAny}, e.Contrast):
		return errors.New("contrast must be without, with or any")
	case e.KVp != nil && !isPositive(*e.KVp):
		return errors.New("kvp must be above 0")
	case e.Unit == "HU" && e.KVp == nil && e.KVpNote == "":
		return errors.New("a density needs the kvp it holds for, or a kvpNote that says why there is none")
	case len(e.Groups) == 0:
		return errors.New("a group with numbers is needed")
	}
	for i := range e.Groups {
		if err := e.Groups[i].check(); err != nil {
			return fmt.Errorf("group %d: %w", i+1, err)
		}
	}
	return nil
}
