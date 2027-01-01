package reference

import (
	"errors"
	"fmt"
	"slices"
)

// check reports why the numbers of a group cannot be used.
func (g *Group) check() error {
	if g.Sex != "" && g.Sex != SexFemale && g.Sex != SexMale {
		return errors.New("sex must be F, M or absent for both together")
	}
	if g.N < 0 {
		return errors.New("n cannot be below 0")
	}
	if err := checkLimits(g.Strata, func(*Limits) error { return nil }); err != nil {
		return err
	}
	var forms []error
	if g.Distribution != nil {
		forms = append(forms, g.Distribution.check())
	}
	if g.Percentiles != nil {
		forms = append(forms, checkPercentiles(g.Percentiles))
	}
	if g.Regression != nil {
		forms = append(forms, g.Regression.check())
	}
	if g.CutOffs != nil {
		forms = append(forms, checkCutOffs(g.CutOffs))
	}
	if len(forms) != 1 {
		return errors.New("exactly one of distribution, percentiles, regression and cutOffs is needed")
	}
	return forms[0]
}

// isPositive reports whether a number is above 0. It is false for NaN.
func isPositive(v float64) bool { return v > 0 }

func (d *Distribution) check() error {
	spread := d.SD
	if spread == nil {
		spread = d.HalfWidth95
	}
	if spread == nil || d.SD != nil && d.HalfWidth95 != nil || !isPositive(*spread) {
		return errors.New("a distribution needs either sd or halfWidth95, above 0")
	}
	return nil
}

func checkPercentiles(points []Point) error {
	for i, p := range points {
		if !(p.Percent > 0 && p.Percent < 100) {
			return errors.New("a percentile lies between 0 and 100")
		}
		if i > 0 && !(p.Percent > points[i-1].Percent && p.Value > points[i-1].Value) {
			return errors.New("the percentiles and their values must rise")
		}
	}
	// One percentile is a limit to one side. More of them are a range, which has
	// to lie around the middle of the group.
	if n := len(points); n == 0 || n > 1 && !(points[0].Percent < 50 && points[n-1].Percent > 50) {
		return errors.New("one percentile is needed, or several around the 50th")
	}
	return nil
}

func (l *Linear) check() error {
	for i, t := range l.Terms {
		if !slices.Contains(covariates, t.Covariate) || t.Slope == 0 {
			return fmt.Errorf("term %d needs a known covariate and a slope", i+1)
		}
	}
	return nil
}

func (r *Regression) check() error {
	switch {
	case len(r.Terms) == 0:
		return errors.New("a regression needs a term")
	case r.ResidualSD == nil && r.MeanAbsoluteError == nil:
		return errors.New("a regression needs residualSd, or meanAbsoluteError when the study gives no residualSd")
	case r.ResidualSD != nil && !isPositive(*r.ResidualSD), r.MeanAbsoluteError != nil && !isPositive(*r.MeanAbsoluteError):
		return errors.New("residualSd and meanAbsoluteError must be above 0")
	}
	return r.Linear.check()
}

func checkCutOffs(list []CutOff) error {
	if len(list) == 0 {
		return errors.New("cutOffs is empty")
	}
	for i := range list {
		c := &list[i]
		if c.Marks != SideAbove && c.Marks != SideBelow || c.DerivedAgainst == "" {
			return fmt.Errorf("cut-off %d needs marks (above or below) and derivedAgainst", i+1)
		}
		if c.Cap != nil && !slices.Contains(covariates, c.Cap.Covariate) {
			return fmt.Errorf("the cap of cut-off %d needs a known covariate", i+1)
		}
		if err := c.check(); err != nil {
			return err
		}
	}
	return nil
}
