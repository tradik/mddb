package hypotheses

import (
	"fmt"
	"slices"
	"strings"
)

// The preconditions a scenario can name.
const (
	// CheckTreatment: the last treatment before the last date is of one of the
	// kinds.
	CheckTreatment = "treatment"
	// CheckSeenNow: the focus was detected at the last date that can be assessed.
	CheckSeenNow = "seenNow"
	// CheckSeenBefore: it was detected at the last such date before the treatment.
	CheckSeenBefore = "seenBeforeTreatment"
	// CheckSamePlace: the two places lie no further apart than MatchMm.
	CheckSamePlace = "samePlace"
)

var checks = []string{CheckTreatment, CheckSeenNow, CheckSeenBefore, CheckSamePlace}

// unmet lists why the scenario does not fit the evidence.
func (s *Scenario) unmet(c *course) []string {
	out := []string{}
	for _, p := range s.Preconditions {
		if reason := c.unmet(p); reason != "" {
			out = append(out, reason)
		}
	}
	return out
}

func (c *course) unmet(p Precondition) string {
	switch p.Check {
	case CheckTreatment:
		if c.treatment == nil {
			return "no treatment is entered before the last date"
		}
		if !slices.Contains(p.Kinds, c.treatment.Kind) {
			return fmt.Sprintf("the last treatment is %s, and the scenario is for %s", c.treatment.Kind, strings.Join(p.Kinds, ", "))
		}
	case CheckSeenNow:
		if c.last == nil || c.last.State != StateDetected {
			return "the focus was not detected at the last date that can be assessed"
		}
	case CheckSeenBefore:
		if n := len(c.before); n == 0 || c.before[n-1].State != StateDetected {
			return "no focus was detected at the last date before the treatment"
		}
	case CheckSamePlace:
		if c.displacement == nil {
			return "the distance between the places before the treatment and now is not known"
		}
		if c.displacement.Value > c.match {
			return fmt.Sprintf("the places lie %.1f mm apart, more than the %.1f mm within which a focus is followed", c.displacement.Value, c.match)
		}
	}
	return ""
}
