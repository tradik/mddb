package hypotheses

import (
	"errors"
	"fmt"
	"slices"
)

// maxFactors bounds the work: the range of a result tries both ends of every
// factor.
const maxFactors = 14

// check reports why a scenario cannot be used.
func (s *Scenario) check() error {
	if err := errors.Join(s.checkShape(), s.checkFactors(), s.checkHypotheses()); err != nil {
		return fmt.Errorf("%w %q: %w", ErrScenario, s.ID, err)
	}
	return nil
}

func (s *Scenario) checkShape() error {
	if s.ID == "" || s.Name == "" || s.Description == "" {
		return errors.New("id, name and description are needed")
	}
	if len(s.Hypotheses) < 2 || len(s.Factors) == 0 || len(s.Factors) > maxFactors {
		return fmt.Errorf("at least two hypotheses and 1 to %d factors are needed", maxFactors)
	}
	has := map[string]bool{}
	for _, p := range s.Preconditions {
		has[p.Check] = true
		if !slices.Contains(checks, p.Check) {
			return fmt.Errorf("the precondition %q is not known", p.Check)
		}
		if (p.Check == CheckTreatment) != (len(p.Kinds) > 0) || slices.ContainsFunc(p.Kinds, func(k string) bool { return !slices.Contains(treatments, k) }) {
			return errors.New("the treatment precondition, and no other, needs known kinds of treatment")
		}
	}
	// The factors count the time from the treatment to the last date, and the
	// position compares the two.
	if !has[CheckTreatment] || !has[CheckSeenNow] {
		return fmt.Errorf("the preconditions %s and %s are needed", CheckTreatment, CheckSeenNow)
	}
	if !has[CheckSamePlace] && slices.ContainsFunc(s.Factors, func(f Factor) bool { return f.Measure == MeasurePosition }) {
		return fmt.Errorf("%s needs the precondition %s", MeasurePosition, CheckSamePlace)
	}
	return nil
}

func (s *Scenario) checkFactors() error {
	for i := range s.Factors {
		f := &s.Factors[i]
		if f.ID == "" || f.Name == "" || s.index(f.ID) != i {
			return fmt.Errorf("factor %d needs a name and an id of its own", i+1)
		}
		if err := s.checkClass(f); err != nil {
			return fmt.Errorf("factor %q: %w", f.ID, err)
		}
	}
	return nil
}

func (s *Scenario) checkClass(f *Factor) error {
	if f.Class != ClassPublished && (len(f.Studies) > 0 || f.Cumulative || f.MinYears != 0 || f.MaxYears != 0) {
		return errors.New("only a published factor has studies and years")
	}
	if f.Class != ClassMeasured && (f.Measure != "" || len(f.Uses) > 0) {
		return errors.New("only a measured factor has a measure")
	}
	switch f.Class {
	case ClassAssumed:
		if f.Hint == "" {
			return errors.New("an assumed factor needs a hint of what to enter")
		}
		return nil
	case ClassMeasured:
		return s.checkMeasure(f)
	case ClassPublished:
		return f.checkStudies()
	}
	return errors.New("the class must be published, measured or assumed")
}

func (s *Scenario) checkMeasure(f *Factor) error {
	uses, ok := measures()[f.Measure]
	if !ok || len(uses) != len(f.Uses) {
		return errors.New("a known measure with the factors it uses is needed")
	}
	for i, id := range f.Uses {
		at := s.index(id)
		if at < 0 || s.Factors[at].Class != uses[i] {
			return fmt.Errorf("%s uses a factor that is %s", f.Measure, uses[i])
		}
	}
	return nil
}

func (s *Scenario) checkHypotheses() error {
	used := map[string]bool{}
	if err := s.checkIdentities(used); err != nil {
		return err
	}
	if err := s.checkLikelihoods(used); err != nil {
		return err
	}
	return s.checkAllUsed(used)
}

// checkIdentities checks the names and the priors of the hypotheses and adds the
// priors to used.
func (s *Scenario) checkIdentities(used map[string]bool) error {
	ids := map[string]bool{}
	for i, h := range s.Hypotheses {
		if h.ID == "" || h.Name == "" || ids[h.ID] || len(h.Likelihood) == 0 {
			return fmt.Errorf("hypothesis %d needs a name, a likelihood and an id of its own", i+1)
		}
		ids[h.ID] = true
		if at := s.index(h.Prior); at < 0 || used[h.Prior] || s.Factors[at].Class == ClassMeasured {
			return fmt.Errorf("hypothesis %q needs a prior of its own that is not measured", h.ID)
		}
		used[h.Prior] = true
	}
	return nil
}

// checkLikelihoods checks the factors of the likelihoods and adds them to used.
func (s *Scenario) checkLikelihoods(used map[string]bool) error {
	for _, h := range s.Hypotheses {
		once := map[string]bool{h.Prior: true}
		for _, id := range h.Likelihood {
			if s.index(id) < 0 || once[id] {
				return fmt.Errorf("the likelihood of %q names %q, which is unknown or used twice", h.ID, id)
			}
			once[id], used[id] = true, true
		}
	}
	return nil
}

// checkAllUsed refuses a factor that neither a hypothesis nor another factor uses.
func (s *Scenario) checkAllUsed(used map[string]bool) error {
	for _, f := range s.Factors {
		for _, id := range f.Uses {
			used[id] = true
		}
	}
	for _, f := range s.Factors {
		if !used[f.ID] {
			return fmt.Errorf("the factor %q is not used", f.ID)
		}
	}
	return nil
}
