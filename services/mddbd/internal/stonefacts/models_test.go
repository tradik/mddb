package stonefacts

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The table that comes with the package loads, and every model has its source.
func TestShippedModels(t *testing.T) {
	table := Models()
	if len(table) != 6 {
		t.Errorf("%d models", len(table))
	}
	for _, m := range table {
		if m.Citation.DOI == "" || m.Population.Patients == 0 || m.CheckedAgainst == "" {
			t.Errorf("%s: %+v", m.ID, m.Citation)
		}
		patients := 0
		for _, r := range m.Rates {
			patients += r.Patients
			if r.Patients > 0 {
				if own := 100 * float64(r.Successes) / float64(r.Patients); own-*r.Percent > 0.1 || *r.Percent-own > 0.1 {
					t.Errorf("%s: %d of %d are not %g %%", m.ID, r.Successes, r.Patients, *r.Percent)
				}
			}
		}
		if patients != 0 && patients != m.Population.Patients {
			t.Errorf("%s: the groups have %d patients, the study %d", m.ID, patients, m.Population.Patients)
		}
	}
	defer func(was []byte) {
		shipped = was
		if recover() == nil {
			t.Error("a broken table is used")
		}
	}(shipped)
	shipped = []byte("{")
	Models()
}

// A table is refused as a whole when one of its models cannot be used.
func TestLoadModels(t *testing.T) {
	const good = `{"id":"m","name":"n","treatment":"t","outcome":"o","scoring":"count",
		"criteria":[{"measure":"meanDensityHu","below":900}],
		"rates":[{"score":0,"percent":40,"lowPercent":30,"highPercent":50},{"score":1,"percent":80}],
		"population":{"patients":100,"description":"d"},
		"citation":{"authors":"a","title":"t","journal":"j","year":2020,"volume":"1","pages":"1","doi":"10.1/x"},"checkedAgainst":"abstract"}`
	if m, err := LoadModels(strings.NewReader("[" + good + "]")); err != nil || len(m) != 1 {
		t.Fatal(m, err)
	}
	if m, err := LoadModels(strings.NewReader("[]")); err != nil || m == nil {
		t.Error("an empty table is refused")
	}
	for name, change := range map[string][2]string{
		"no citation":       {`"citation":{"authors":"a","title":"t","journal":"j","year":2020,"volume":"1","pages":"1","doi":"10.1/x"},`, ``},
		"no DOI":            {`"doi":"10.1/x"`, `"doi":""`},
		"no name":           {`"name":"n"`, `"name":""`},
		"not checked":       {`"checkedAgainst":"abstract"`, `"checkedAgainst":"a colleague"`},
		"no patients":       {`"patients":100`, `"patients":0`},
		"no criteria":       {`{"measure":"meanDensityHu","below":900}`, ``},
		"unknown measure":   {`meanDensityHu`, `weight`},
		"no limit":          {`"below":900`, `"below":0`},
		"measure twice":     {`{"measure":"meanDensityHu","below":900}`, `{"measure":"meanDensityHu","below":900},{"measure":"meanDensityHu","below":500}`},
		"scoring":           {`"scoring":"count"`, `"scoring":"sum"`},
		"a rate is missing": {`,{"score":1,"percent":80}`, ``},
		"no percent":        {`"score":1,"percent":80`, `"score":1`},
		"above 100":         {`"percent":80`, `"percent":180`},
		"interval":          {`"lowPercent":30`, `"lowPercent":45`},
		"same score twice":  {`"score":1`, `"score":0`},
		"combinations":      {`"scoring":"count"`, `"scoring":"combination"`},
		"unknown field":     {`"id":"m"`, `"id":"m","advice":"x"`},
	} {
		if !strings.Contains(good, change[0]) {
			t.Fatalf("%s: nothing to change", name)
		}
		if _, err := LoadModels(strings.NewReader("[" + strings.Replace(good, change[0], change[1], 1) + "]")); !errors.Is(err, ErrModel) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := LoadModels(strings.NewReader("[" + good + "," + good + "]")); !errors.Is(err, ErrModel) {
		t.Error("two models have the same id")
	}
	// The table can be written, changed and read again.
	raw, _ := json.Marshal(Models())
	if again, err := LoadModels(strings.NewReader(string(raw))); err != nil || len(again) != len(Models()) {
		t.Error(err)
	}
}
