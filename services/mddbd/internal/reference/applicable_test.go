package reference

import (
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
)

func TestNotApplicable(t *testing.T) {
	const grouped = `"distribution":{"mean":100,"sd":10},"sex":"F","strata":[{"covariate":"ageYears","from":30,"to":39}]`
	liver := value(VolumeMl, Liver, 100, 5)
	with := func(change func(*Entry)) Options {
		o := numbers(t, grouped)
		change(&o.Table[0])
		return o
	}
	plain := func(*Entry) {}
	for name, c := range map[string]struct {
		m    Measurement
		s    Subject
		o    Options
		want string
	}{
		"too old":            {liver, woman("65", 160, 60), with(plain), "the study covers ages 20 to 60 years, and the patient has 65 years"},
		"band partly beyond": {liver, woman("60-64", 160, 60), with(plain), "the patient has 60-64 years"},
		"open band":          {liver, woman("50+", 160, 60), with(plain), "the patient has 50+ years"},
		"no group":           {liver, woman("45", 160, 60), with(plain), "no group for a patient of this age and size"},
		"part of a band":     {liver, woman("35-44", 160, 60), with(plain), "only a part of the age band 35-44"},
		"other sex":          {liver, Subject{Sex: SexMale, Age: ParseAge("35")}, with(plain), "no values for this sex"},
		"sex neither":        {liver, Subject{Sex: "O", Age: ParseAge("35")}, with(plain), "no values for this sex"},
		"definition":         {liver, woman("35", 160, 60), with(func(e *Entry) { e.DefinitionMatch, e.DefinitionDifference = MatchDifferent, "it was weighed" }), "it was weighed"},
		"contrast":           {liver, woman("35", 160, 60), Options{Table: with(func(e *Entry) { e.Contrast = ContrastWithout }).Table, ContrastAgent: ptr(true)}, "scans without contrast agent"},
		"kvp":                {liver, woman("35", 160, 60), Options{Table: with(func(e *Entry) { e.KVp = ptr(120.) }).Table, KVp: ptr(100.)}, "hold for 120 kV, and the scan was made with 100 kV"},
		"no error":           {Measurement{VolumeMl, Liver, measured.Value{Value: 100}}, woman("35", 160, 60), with(plain), "no interval of error"},
		"too heavy": {liver, woman("35", 160, 90), with(func(e *Entry) {
			e.Study.Population.Covers = append(e.Study.Population.Covers, Limits{CovariateWeight, nil, ptr(80.), BasisStated})
		}), "the study covers weights up to 80 kg, and the patient has 90 kg"},
	} {
		r := only(t, c.m, c.s, c.o)
		if r.Applicable || r.Percentile != nil || !strings.Contains(strings.Join(r.Reasons, "; "), c.want) {
			t.Errorf("%s: %+v", name, r.Reasons)
		}
		if need := Needed([]Measurement{c.m}, c.s, c.o); len(need) != 0 {
			t.Errorf("%s: %+v", name, need)
		}
	}
	if r := only(t, liver, woman("35", 160, 60), with(plain)); !r.Applicable || r.Group.Sex != SexFemale {
		t.Errorf("%+v", r)
	}
}

func TestNeeded(t *testing.T) {
	aorta, liver := value(EquivalentMm, AortaDescending, 25, 1), value(MeanHu, Liver, 55, 3)
	facts := func(list []Need) (out []string) {
		for _, n := range list {
			out = append(out, n.Fact)
		}
		return out
	}
	all := Needed([]Measurement{aorta, liver}, Subject{}, Options{})
	if got := facts(all); !slices.Equal(got, []string{FactSex, FactAge, FactHeight, FactWeight, FactContrast}) {
		t.Errorf("%v", got)
	}
	if n := all[2]; !slices.Equal(n.Entries, []string{"rogers2013Descending"}) || !slices.Contains(n.Together, FactWeight) || n.OfScan || !all[4].OfScan {
		t.Errorf("%+v", n)
	}
	if got := Needed([]Measurement{aorta}, woman("50-54", 160, 60), Options{}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := facts(Needed([]Measurement{value(TrabecularHu, "L1", 150, 5)}, woman("50-54", 160, 60), Options{ContrastAgent: ptr(false)})); !slices.Equal(got, []string{FactKVp}) {
		t.Errorf("%v", got)
	}
	// The index of an area needs the height.
	if got := facts(Needed([]Measurement{value(VisceralFatCm2, LevelL3, 100, 5)}, Subject{Sex: SexFemale, Age: ParseAge("50")}, Options{})); !slices.Equal(got, []string{FactHeight}) {
		t.Errorf("%v", got)
	}
}

// A size the study has limits for has to be known. What the study leaves open is said.
func TestNotes(t *testing.T) {
	r := only(t, value(MuscleCm2, LevelL3, 110, 5), Subject{Sex: SexFemale, Age: ParseAge("50"), HeightCm: ptr(165.)}, Options{Only: []string{"vanDerWerf2018"}})
	if r.Applicable || !slices.Equal(r.Reasons, []string{"weight not known"}) || !slices.Equal(r.MissingFacts, []string{FactWeight}) {
		t.Errorf("%+v", r)
	}
	a := Assess(value(MuscleCm2, LevelL3, 110, 5), Subject{Sex: SexFemale, Age: ParseAge("45-54"), HeightCm: ptr(165.)}, Options{Only: []string{"westenberg2023Muscle"}})
	if len(a.Results) != 2 || !strings.Contains(strings.Join(a.Results[1].Notes, " "), "band 45-54") || *a.Results[0].Group.Strata[0].To != 49 {
		t.Errorf("%+v", a.Results)
	}
	liver := only(t, value(VolumeMl, Liver, 1500, 50), woman("50", 165, 60), Options{Only: []string{"perez2022LiverVolume"}})
	if notes := strings.Join(liver.Notes, " "); !strings.Contains(notes, "ages in the study (30 to 78 years) is its mean and two standard deviations") {
		t.Error(notes)
	}
	kidney := only(t, value(VolumeMl, Kidney, 150, 5), woman("50", 165, 60), Options{ContrastAgent: ptr(false)})
	if notes := strings.Join(kidney.Notes, " "); !strings.Contains(notes, "only that the persons were adults") {
		t.Error(notes)
	}
	child := only(t, value(VolumeMl, Kidney, 150, 5), woman("12", 150, 40), Options{ContrastAgent: ptr(false)})
	if child.Applicable || !strings.Contains(child.Reasons[0], "from 18 years") {
		t.Errorf("%+v", child.Reasons)
	}
}

func TestAge(t *testing.T) {
	for text, want := range map[string]string{"43": "43", "40-44": "40-44", "90+": "90+", "43-43": "43"} {
		if a := ParseAge(text); a == nil || a.String() != want {
			t.Errorf("%s: %v", text, a)
		}
	}
	for _, text := range []string{"", "x", "x+", "50-40", "40-x", "-5", "999"} {
		if a := ParseAge(text); a != nil {
			t.Errorf("%q: %v", text, a)
		}
	}
}

func TestCovariates(t *testing.T) {
	s := woman("40", 180, 80)
	for name, want := range map[string]float64{CovariateHeight: 180, CovariateWeight: 80, CovariateBMI: 24.7, CovariateBSA: 2} {
		if v, missing := s.covariate(name); v.low != want || missing != nil {
			t.Errorf("%s: %v", name, v)
		}
	}
	s.WeightKg = ptr(0.)
	if _, missing := s.covariate(CovariateBSA); !slices.Equal(missing, []string{FactWeight}) {
		t.Errorf("%v", missing)
	}
}
