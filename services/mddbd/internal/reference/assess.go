package reference

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
)

// Assess holds a measurement against every entry for it. The answer lists them in
// the order of the table, also those that do not apply, with the reason.
func Assess(m Measurement, s Subject, o Options) Assessment {
	if o.Table == nil {
		o.Table = Entries()
	}
	out := Assessment{Measurement: m, Results: []Result{}, Statement: Statement}
	for i := range o.Table {
		e := &o.Table[i]
		if e.Measurement == m.Name && e.Place == m.Place && o.wants(e) {
			out.Results = append(out.Results, e.assess(&m, &s, &o)...)
		}
	}
	out.Agreement = agreementOf(out.Results)
	return out
}

func (o *Options) wants(e *Entry) bool {
	return len(o.Only) == 0 || slices.Contains(o.Only, e.ID) || slices.Contains(o.Only, e.Study.ID)
}

// assess gives a result for every group the patient belongs to, or one that says
// why the entry does not apply.
func (e *Entry) assess(m *Measurement, s *Subject, o *Options) []Result {
	f := &fit{subject: s, reasons: []string{}, missing: []string{}, notes: []string{}}
	if v := &m.Value; !(v.Uncertainty.Low <= v.Value && v.Value <= v.Uncertainty.High) {
		f.refuse("the measurement has no interval of error around it")
	}
	f.scan(e, o)
	f.population(&e.Study.Population)
	groups := f.groups(e)
	if e.PerHeightSquared {
		_, missing := s.covariate(CovariateHeight)
		f.lack(missing...)
	}
	for _, g := range groups {
		f.covariates(g)
	}
	base := Result{
		EntryID: e.ID, Reasons: f.reasons, MissingFacts: f.missing, Notes: f.notes, Study: e.Study, Unit: e.Unit,
		Definition: e.Definition, DefinitionMatch: e.DefinitionMatch, DefinitionDifference: e.DefinitionDifference,
		final: len(f.reasons) > 0,
	}
	if len(f.reasons)+len(f.missing) > 0 {
		for _, fact := range f.missing {
			base.Reasons = append(base.Reasons, "it is not known: "+factNames[fact])
		}
		base.Notes = []string{}
		return []Result{base}
	}
	value := e.compared(m, s)
	out := make([]Result, len(groups))
	for i, g := range groups {
		r := base
		r.Applicable, r.Compared = true, &value
		r.Notes = slices.Clone(base.Notes)
		r.Group = &UsedGroup{Sex: g.Sex, Strata: append([]Limits{}, g.Strata...), N: g.N}
		if len(groups) > 1 {
			r.Notes = append(r.Notes, "The age is known as the band "+s.Age.String()+", which reaches over several groups of the study. Each has its own result.")
		}
		r.place(g, s)
		out[i] = r
	}
	return out
}

// covariates checks what the numbers of a group are worked out from.
func (f *fit) covariates(g *Group) {
	var names []string
	add := func(l *Linear) {
		for _, t := range l.Terms {
			names = append(names, t.Covariate)
		}
	}
	if g.Regression != nil {
		add(&g.Regression.Linear)
	}
	for i := range g.CutOffs {
		add(&g.CutOffs[i].Linear)
		if limit := g.CutOffs[i].Cap; limit != nil {
			names = append(names, limit.Covariate)
		}
	}
	for _, name := range names {
		v, missing := f.subject.covariate(name)
		f.lack(missing...)
		if missing == nil && math.IsInf(v.high, 1) {
			f.refuse("the age band %s has no end, and the study calculates with the age", f.subject.Age)
		}
	}
}

// compared is the value in the form of the study.
func (e *Entry) compared(m *Measurement, s *Subject) measured.Value {
	v := m.Value
	v.Uncertainty.Sources = nil
	if e.PerHeightSquared {
		by := *s.HeightCm * *s.HeightCm / 1e4
		v.Value, v.Uncertainty.Low, v.Uncertainty.High = measured.Rounded(v.Value/by, 1), measured.Rounded(v.Uncertainty.Low/by, 1), measured.Rounded(v.Uncertainty.High/by, 1)
	}
	return v
}

// factNames are the facts in words.
var factNames = map[string]string{
	FactSex: "the sex of the patient", FactAge: "the age at the scan", FactHeight: "the height of the patient",
	FactWeight: "the weight of the patient", FactContrast: "whether contrast agent was given", FactKVp: "the tube voltage of the scan",
}
