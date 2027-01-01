package stonefacts

import "fmt"

// refuse adds a reason why there is no estimate.
func (e *OutcomeEstimate) refuse(format string, args ...any) {
	e.Reasons = append(e.Reasons, fmt.Sprintf(format, args...))
}

// note adds what to know about the match.
func (e *OutcomeEstimate) note(format string, args ...any) {
	e.Notes = append(e.Notes, fmt.Sprintf(format, args...))
}

// match holds the focus and the patient against the limits of the group.
func (p *Population) match(e *OutcomeEstimate, f *Facts, in *Input) {
	if f.Density.ContrastLimits {
		e.refuse("contrast agent: the density is not that of the focus alone")
	}
	if f.contrastUnknown {
		e.refuse("contrast agent not known")
	}
	p.matchSize(e, &f.Size)
	p.matchAge(e, in)
	if p.Solitary {
		switch n := in.FociInKidney; {
		case n == nil:
			e.refuse("number of stones not known, and the study group had a single stone")
		case *n > 1:
			e.refuse("there are %d foci in the kidney, and the study group had a single stone", *n)
		}
	}
}

// matchSize holds the largest diameter against the limits of the group.
func (p *Population) matchSize(e *OutcomeEstimate, s *Size) {
	if p.MinDiameterMm == nil && p.MaxDiameterMm == nil {
		e.note("the checked source states no limits of stone size, so it is not known whether this one is like those of the study group")
	}
	d := s.LargestDiameterMm
	if limit := p.MinDiameterMm; limit != nil {
		if d.Value < *limit {
			e.refuse("the largest diameter of %.1f mm is below the %g mm of the study group", d.Value, *limit)
		}
		if d.Uncertainty.Low < *limit && d.Uncertainty.High >= *limit {
			e.note("the largest diameter lies within its error of the lower limit of the study group, %g mm", *limit)
		}
	}
	if limit := p.MaxDiameterMm; limit != nil {
		if d.Value > *limit {
			e.refuse("the largest diameter of %.1f mm is above the %g mm of the study group", d.Value, *limit)
		}
		if d.Uncertainty.Low <= *limit && d.Uncertainty.High > *limit {
			e.note("the largest diameter lies within its error of the upper limit of the study group, %g mm", *limit)
		}
	}
}

// matchAge holds the age of the patient against the limits of the group.
func (p *Population) matchAge(e *OutcomeEstimate, in *Input) {
	if p.MinAgeYears == nil && p.MaxAgeYears == nil {
		return
	}
	switch age := in.Age; {
	case age == nil:
		e.refuse("age not known")
	case p.MinAgeYears != nil && age.To != nil && *age.To < *p.MinAgeYears:
		e.refuse("the patient is younger than the %g years of the study group", *p.MinAgeYears)
	case p.MaxAgeYears != nil && age.From > *p.MaxAgeYears:
		e.refuse("the patient is older than the %g years of the study group", *p.MaxAgeYears)
	case p.MinAgeYears != nil && age.From < *p.MinAgeYears, p.MaxAgeYears != nil && (age.To == nil || *age.To > *p.MaxAgeYears):
		e.refuse("age not known exactly enough: a limit of the study group lies within the age band of the patient")
	}
}
