package stonefacts

import "fmt"

// match holds the focus and the patient against the limits of the group.
func (p *Population) match(e *OutcomeEstimate, f *Facts, in *Input) {
	no := func(format string, args ...any) { e.Reasons = append(e.Reasons, fmt.Sprintf(format, args...)) }
	note := func(format string, args ...any) { e.Notes = append(e.Notes, fmt.Sprintf(format, args...)) }
	if f.Density.ContrastLimits {
		no("contrast agent: the density is not that of the focus alone")
	}
	if f.contrastUnknown {
		no("contrast agent not known")
	}
	if p.MinDiameterMm == nil && p.MaxDiameterMm == nil {
		note("the checked source states no limits of stone size, so it is not known whether this one is like those of the study group")
	}
	d := f.Size.LargestDiameterMm
	if limit := p.MinDiameterMm; limit != nil {
		if d.Value < *limit {
			no("the largest diameter of %.1f mm is below the %g mm of the study group", d.Value, *limit)
		}
		if d.Uncertainty.Low < *limit && d.Uncertainty.High >= *limit {
			note("the largest diameter lies within its error of the lower limit of the study group, %g mm", *limit)
		}
	}
	if limit := p.MaxDiameterMm; limit != nil {
		if d.Value > *limit {
			no("the largest diameter of %.1f mm is above the %g mm of the study group", d.Value, *limit)
		}
		if d.Uncertainty.Low <= *limit && d.Uncertainty.High > *limit {
			note("the largest diameter lies within its error of the upper limit of the study group, %g mm", *limit)
		}
	}
	if p.MinAgeYears != nil || p.MaxAgeYears != nil {
		switch age := in.Age; {
		case age == nil:
			no("age not known")
		case p.MinAgeYears != nil && age.To != nil && *age.To < *p.MinAgeYears:
			no("the patient is younger than the %g years of the study group", *p.MinAgeYears)
		case p.MaxAgeYears != nil && age.From > *p.MaxAgeYears:
			no("the patient is older than the %g years of the study group", *p.MaxAgeYears)
		case p.MinAgeYears != nil && age.From < *p.MinAgeYears, p.MaxAgeYears != nil && (age.To == nil || *age.To > *p.MaxAgeYears):
			no("age not known exactly enough: a limit of the study group lies within the age band of the patient")
		}
	}
	if p.Solitary {
		switch n := in.FociInKidney; {
		case n == nil:
			no("number of stones not known, and the study group had a single stone")
		case *n > 1:
			no("there are %d foci in the kidney, and the study group had a single stone", *n)
		}
	}
}
