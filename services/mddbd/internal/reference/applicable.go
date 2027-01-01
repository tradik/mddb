package reference

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// kvpWithin is how far a tube voltage may be from the one of the study.
const kvpWithin = 1.0

// fit collects why an entry does not apply to a measurement and what could not
// be checked.
type fit struct {
	subject *Subject
	// reasons are final. missing are facts that would settle the question.
	reasons, missing, notes []string
}

func (f *fit) refuse(format string, args ...any) {
	f.reasons = append(f.reasons, fmt.Sprintf(format, args...))
}

func (f *fit) lack(facts ...string) {
	for _, fact := range facts {
		if !slices.Contains(f.missing, fact) {
			f.missing = append(f.missing, fact)
		}
	}
}

func (f *fit) note(format string, args ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, args...))
}

// scan checks the definition and how the series was made.
func (f *fit) scan(e *Entry, o *Options) {
	switch e.DefinitionMatch {
	case MatchDifferent:
		f.refuse("the study measured something else: %s", e.DefinitionDifference)
	case MatchClose:
		f.note("The definition differs from the one here: %s", e.DefinitionDifference)
	}
	if e.Contrast != ContrastAny {
		switch with := e.Contrast == ContrastWith; {
		case o.ContrastAgent == nil:
			f.lack(FactContrast)
		case *o.ContrastAgent != with:
			f.refuse("the values hold for scans %s contrast agent", e.Contrast)
		}
	}
	switch {
	case e.KVpNote != "":
		f.note("Tube voltage: %s", e.KVpNote)
	case e.KVp == nil:
	case o.KVp == nil:
		f.lack(FactKVp)
	case math.Abs(*o.KVp-*e.KVp) > kvpWithin:
		f.refuse("the values hold for %g kV, and the scan was made with %g kV", *e.KVp, *o.KVp)
	}
}

// population checks the patient against the limits of the study.
func (f *fit) population(p *Population) {
	for i := range p.Covers {
		l := &p.Covers[i]
		v, missing := f.subject.covariate(l.Covariate)
		switch {
		case missing != nil:
			f.lack(missing...)
			continue
		case !l.hold(v):
			f.refuse("the study covers %s %s, and the patient has %s", nameOf(l.Covariate), l.words(), f.subject.words(l.Covariate, v))
		}
		switch l.Basis {
		case BasisSpread:
			f.note("The range of %s in the study (%s) is its mean and two standard deviations to both sides; the publication, as far as it was read, does not state the range.", nameOf(l.Covariate), l.words())
		case BasisAdults:
			f.note("The publication, as far as it was read, says only that the persons were adults.")
		}
	}
}

// groups are the groups the patient belongs to. An age known as a band can lie in
// several.
func (f *fit) groups(e *Entry) []*Group {
	var fitting []*Group
	sexes, open := map[string]bool{}, false
	for i := range e.Groups {
		g := &e.Groups[i]
		sexes[g.Sex] = true
		meets, unknown := f.belongs(g)
		if meets {
			fitting = append(fitting, g)
		}
		open = open || unknown
	}
	switch {
	case f.subject.Sex != "" && !sexes[""] && !sexes[f.subject.Sex]:
		f.refuse("the study has no values for this sex")
	case len(fitting) == 0 && !open:
		f.refuse("the study has no group for a patient of this age and size")
	case len(fitting) > 0 && !f.wholeAge(fitting):
		f.refuse("the study has values for only a part of the age band %s", f.subject.Age)
	}
	return fitting
}

// belongs reports whether the patient belongs to a group. unknown: a fact that would
// settle it is missing.
func (f *fit) belongs(g *Group) (meets, unknown bool) {
	meets = g.Sex == "" || g.Sex == f.subject.Sex
	if !meets && f.subject.Sex != "" {
		return false, false
	}
	if !meets {
		f.lack(FactSex)
		unknown = true
	}
	for j := range g.Strata {
		v, missing := f.subject.covariate(g.Strata[j].Covariate)
		f.lack(missing...)
		unknown = unknown || missing != nil
		meets = meets && missing == nil && g.Strata[j].meet(v)
	}
	return meets, unknown
}

// wholeAge reports whether the groups together hold every age the patient can
// have.
func (f *fit) wholeAge(groups []*Group) bool {
	if f.subject.Age == nil {
		return true
	}
	v, _ := f.subject.covariate(CovariateAge)
	held := func(age float64) bool {
		return slices.ContainsFunc(groups, func(g *Group) bool {
			return !slices.ContainsFunc(g.Strata, func(l Limits) bool {
				return l.Covariate == CovariateAge && !l.hold(interval{age, age})
			})
		})
	}
	for age := v.low; age <= math.Min(v.high, v.low+oldest); age++ {
		if !held(age) {
			return false
		}
	}
	return true
}

// oldest bounds the years an open band is walked through.
const oldest = 130

// hold reports whether all of a value lies within the limits, meet whether some
// of it does.
func (l *Limits) hold(v interval) bool {
	return (l.From == nil || v.low >= *l.From) && (l.To == nil || v.high <= *l.To)
}

func (l *Limits) meet(v interval) bool {
	return (l.From == nil || v.high >= *l.From) && (l.To == nil || v.low <= *l.To)
}

// words are the limits as "18 to 40 years", "from 65 years" or "up to 1.69 m²".
func (l *Limits) words() string {
	var text string
	switch {
	case l.From == nil:
		text = fmt.Sprintf("up to %g", *l.To)
	case l.To == nil:
		text = fmt.Sprintf("from %g", *l.From)
	default:
		text = fmt.Sprintf("%g to %g", *l.From, *l.To)
	}
	return strings.TrimSpace(text + " " + unitOf(l.Covariate))
}

func (s *Subject) words(covariate string, v interval) string {
	if covariate == CovariateAge {
		return s.Age.String() + " years"
	}
	return fmt.Sprintf("%g %s", v.low, unitOf(covariate))
}

func nameOf(covariate string) string {
	return map[string]string{
		CovariateAge: "ages", CovariateHeight: "heights", CovariateWeight: "weights",
		CovariateBMI: "body mass indices", CovariateBSA: "body surface areas",
	}[covariate]
}

func unitOf(covariate string) string {
	return map[string]string{
		CovariateAge: "years", CovariateHeight: "cm", CovariateWeight: "kg", CovariateBMI: "kg/m²", CovariateBSA: "m²",
	}[covariate]
}
