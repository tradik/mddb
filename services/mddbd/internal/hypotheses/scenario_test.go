package hypotheses

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestShippedTable(t *testing.T) {
	table := Scenarios()
	if len(table) != 1 {
		t.Errorf("%d scenarios", len(table))
	}
	for _, s := range table {
		for _, f := range s.Factors {
			// A hint must not suggest a number.
			if f.Class == ClassAssumed && strings.ContainsAny(f.Hint, "0123456789%") {
				t.Errorf("%s: %s", f.ID, f.Hint)
			}
		}
	}
	defer func(was []byte) {
		shipped = was
		if recover() == nil {
			t.Error("a broken table is used")
		}
	}(shipped)
	shipped = []byte("{")
	Scenarios()
}

const study = `{"citation":{"authors":"a","title":"t","journal":"j","year":2020,"volume":"1","pages":"1","doi":"10.1/x"},"patients":50,"population":"p","outcome":"o","rates":[{"years":1,"percent":10,"lowPercent":5,"highPercent":20},{"years":3,"percent":30}],"checkedAgainst":"abstract"}`

const good = `{"id":"s","name":"n","description":"d",
	"preconditions":[{"check":"treatment","kinds":["shockWave"]},{"check":"seenNow"},{"check":"samePlace"}],
	"hypotheses":[{"id":"h1","name":"H1","prior":"p1","likelihood":["r","m"]},{"id":"h2","name":"H2","prior":"p2","likelihood":["c","b"]}],
	"factors":[{"id":"p1","name":"P1","class":"assumed","hint":"h"},{"id":"p2","name":"P2","class":"assumed","hint":"h"},
	{"id":"seen","name":"S","class":"assumed","hint":"h"},
	{"id":"r","name":"R","class":"published","cumulative":true,"studies":[` + study + `]},
	{"id":"c","name":"C","class":"published","minYears":1,"maxYears":2,"studies":[{"citation":{"authors":"a","title":"t","journal":"j","year":2020,"volume":"1","pages":"1","doi":"10.1/y"},"patients":9,"population":"p","outcome":"o","rates":[{"percent":10}],"checkedAgainst":"fullText"}]},
	{"id":"m","name":"M","class":"measured","measure":"positionReproduced"},
	{"id":"b","name":"B","class":"measured","measure":"scansBetweenPresent","uses":["seen"]}]}`

// A table is refused as a whole when a scenario in it cannot be used.
func TestLoadScenarios(t *testing.T) {
	if s, err := LoadScenarios(strings.NewReader("[" + good + "]")); err != nil || len(s) != 1 {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"no citation":           {`"citation":{"authors":"a","title":"t","journal":"j","year":2020,"volume":"1","pages":"1","doi":"10.1/x"},`, ``},
		"no DOI":                {`"doi":"10.1/x"`, `"doi":""`},
		"no patients":           {`"patients":50`, `"patients":0`},
		"no rates":              {`"rates":[{"percent":10}]`, `"rates":[]`},
		"two rates":             {`"rates":[{"percent":10}]`, `"rates":[{"percent":10},{"percent":11}]`},
		"no percent":            {`{"years":3,"percent":30}`, `{"years":3}`},
		"interval":              {`"lowPercent":5`, `"lowPercent":15`},
		"falling":               {`{"years":3,"percent":30}`, `{"years":3,"percent":3}`},
		"years":                 {`{"years":3,`, `{"years":1,`},
		"not checked":           {`"checkedAgainst":"abstract"`, `"checkedAgainst":"memory"`},
		"no study":              {`"studies":[` + study + `]`, `"studies":[]`},
		"no time":               {`"minYears":1,"maxYears":2`, `"minYears":2,"maxYears":2`},
		"no hint":               {`"class":"assumed","hint":"h"`, `"class":"assumed"`},
		"assumed with study":    {`"class":"assumed","hint":"h"`, `"class":"assumed","hint":"h","maxYears":3`},
		"assumed with measure":  {`"class":"assumed","hint":"h"`, `"class":"assumed","hint":"h","measure":"positionReproduced"`},
		"default value":         {`"class":"assumed","hint":"h"`, `"class":"assumed","hint":"h","value":0.5`},
		"class":                 {`"class":"assumed"`, `"class":"guess"`},
		"measure":               {`positionReproduced`, `age`},
		"uses nothing":          {`,"uses":["seen"]`, ``},
		"uses the wrong class":  {`"uses":["seen"]`, `"uses":["r"]`},
		"factor twice":          {`"id":"p2","name"`, `"id":"p1","name"`},
		"no name":               {`"name":"n"`, `"name":""`},
		"one hypothesis":        {`,{"id":"h2","name":"H2","prior":"p2","likelihood":["c","b"]}`, ``},
		"unknown check":         {`{"check":"samePlace"}`, `{"check":"age"}`},
		"no place check":        {`,{"check":"samePlace"}`, ``},
		"no treatment":          {`{"check":"treatment","kinds":["shockWave"]},`, ``},
		"no kinds":              {`,"kinds":["shockWave"]`, ``},
		"unknown kind":          {`["shockWave"]`, `["other"]`},
		"hypothesis twice":      {`"id":"h2"`, `"id":"h1"`},
		"prior twice":           {`"prior":"p2"`, `"prior":"p1"`},
		"measured prior":        {`"prior":"p2"`, `"prior":"m"`},
		"unknown likelihood":    {`"likelihood":["r","m"]`, `"likelihood":["r","x"]`},
		"likelihood twice":      {`"likelihood":["r","m"]`, `"likelihood":["r","m","m"]`},
		"factor without a role": {`"likelihood":["r","m"]`, `"likelihood":["m"]`},
	} {
		if !strings.Contains(good, change[0]) {
			t.Fatalf("%s: nothing to change", name)
		}
		if _, err := LoadScenarios(strings.NewReader("[" + strings.Replace(good, change[0], change[1], 1) + "]")); !errors.Is(err, ErrScenario) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := LoadScenarios(strings.NewReader("[" + good + "," + good + "]")); !errors.Is(err, ErrScenario) {
		t.Error("two scenarios have the same id")
	}
	raw, _ := json.Marshal(Scenarios())
	if again, err := LoadScenarios(strings.NewReader(string(raw))); err != nil || len(again) != 1 {
		t.Error(err)
	}
}
