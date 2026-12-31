package reference

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestShippedTable(t *testing.T) {
	table := Entries()
	studies := map[string]bool{}
	for i := range table {
		e := &table[i]
		studies[e.Study.ID] = true
		if e.DefinitionMatch == MatchDifferent {
			t.Errorf("%s is shipped and cannot be used", e.ID)
		}
		if e.PerHeightSquared != strings.HasSuffix(e.Unit, perHeight) {
			t.Errorf("%s: the unit %s does not fit", e.ID, e.Unit)
		}
		if (e.Measurement == MeanHu || strings.HasSuffix(e.Measurement, "Hu")) != (e.Unit == "HU") {
			t.Errorf("%s: %s in %s", e.ID, e.Measurement, e.Unit)
		}
		w := wordsOf("")
		if w.measurements[e.Measurement] == "" {
			t.Errorf("%s: %s has no words", e.ID, e.Measurement)
		}
	}
	if len(table) < 30 || len(studies) < 15 {
		t.Errorf("%d entries of %d studies", len(table), len(studies))
	}
}

func TestMustPanics(t *testing.T) {
	defer func() {
		if err, _ := recover().(error); !errors.Is(err, ErrTable) {
			t.Error("no panic")
		}
	}()
	must(nil, ErrTable)
}

// A table with one study and one entry that is valid; the tests spoil one part.
const goodStudy = `{"id":"s","citation":{"authors":"A B","title":"T","journal":"J","year":2020,"volume":"1","pages":"2","doi":"10.1/x"},
"checkedAgainst":"abstract","population":{"n":10,"country":"X","description":"D","covers":[{"covariate":"ageYears","from":20,"to":60,"basis":"stated"}]}}`

const goodEntry = `{"id":"e","study":"s","measurement":"volumeMl","place":"liver","unit":"ml","definition":"D","definitionMatch":"same","contrast":"any",
"groups":[{"distribution":{"mean":100,"sd":10}}]}`

func tableOf(study, entry string) string {
	return `{"studies":[` + study + `],"entries":[` + entry + `]}`
}

func load(t *testing.T, entries ...string) []Entry {
	t.Helper()
	table, err := LoadEntries(strings.NewReader(tableOf(goodStudy, strings.Join(entries, ","))))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestLoadRefuses(t *testing.T) {
	if len(load(t, goodEntry)) != 1 {
		t.Fatal("the good table is refused")
	}
	study := func(old, new string) string { return tableOf(replace(t, goodStudy, old, new), goodEntry) }
	entry := func(old, new string) string { return tableOf(goodStudy, replace(t, goodEntry, old, new)) }
	const numbers = `"distribution":{"mean":100,"sd":10}`
	const cover = `{"covariate":"ageYears","from":20,"to":60,"basis":"stated"}`
	for name, table := range map[string]string{
		"not JSON":              `[`,
		"unknown field":         `{"rows":[]}`,
		"something after":       tableOf(goodStudy, goodEntry) + `{}`,
		"study without id":      study(`"id":"s"`, `"id":""`),
		"no authors":            study(`"A B"`, `""`),
		"no doi":                study(`"10.1/x"`, `""`),
		"no year":               study(`2020`, `0`),
		"not checked":           study(`"abstract"`, `"memory"`),
		"no size":               study(`"n":10`, `"n":0`),
		"no country":            study(`"X"`, `""`),
		"no ages":               study(cover, ``),
		"no basis":              study(`"stated"`, `""`),
		"unknown cover":         study(cover, cover+`,{"covariate":"shoes","from":1,"basis":"stated"}`),
		"cover twice":           study(cover, cover+`,`+cover),
		"cover without end":     study(`"from":20,"to":60,`, ``),
		"cover turned":          study(`"from":20`, `"from":80`),
		"two studies":           tableOf(goodStudy+`,`+goodStudy, goodEntry),
		"unknown study":         entry(`"study":"s"`, `"study":"z"`),
		"two entries":           tableOf(goodStudy, goodEntry+`,`+goodEntry),
		"no definition":         entry(`"definition":"D"`, `"definition":""`),
		"no match":              entry(`"same"`, `"maybe"`),
		"difference not named":  entry(`"same"`, `"close"`),
		"difference of same":    entry(`"definition":"D"`, `"definition":"D","definitionDifference":"d"`),
		"no contrast":           entry(`"any"`, `""`),
		"kvp 0":                 entry(`"any"`, `"any","kvp":0`),
		"density without kvp":   entry(`"ml"`, `"HU"`),
		"no groups":             entry(`{`+numbers+`}`, ``),
		"no numbers":            entry(numbers, ``),
		"two forms":             entry(numbers, numbers+`,"percentiles":[{"percent":5,"value":1}]`),
		"unknown sex":           entry(numbers, numbers+`,"sex":"X"`),
		"n below 0":             entry(numbers, numbers+`,"n":-1`),
		"unknown stratum":       entry(numbers, numbers+`,"strata":[{"covariate":"shoes","from":1}]`),
		"no spread":             entry(`,"sd":10`, ``),
		"spread 0":              entry(`"sd":10`, `"sd":0`),
		"two spreads":           entry(`"sd":10`, `"sd":10,"halfWidth95":20`),
		"no percentile":         entry(numbers, `"percentiles":[]`),
		"percentile 0":          entry(numbers, `"percentiles":[{"percent":0,"value":1}]`),
		"percentiles fall":      entry(numbers, `"percentiles":[{"percent":5,"value":2},{"percent":95,"value":1}]`),
		"percentiles on a side": entry(numbers, `"percentiles":[{"percent":5,"value":1},{"percent":25,"value":2}]`),
		"no term":               entry(numbers, `"regression":{"intercept":1,"residualSd":1}`),
		"no residual":           entry(numbers, `"regression":{"intercept":1,"terms":[{"covariate":"weightKg","slope":1}]}`),
		"residual 0":            entry(numbers, `"regression":{"intercept":1,"terms":[{"covariate":"weightKg","slope":1}],"residualSd":0}`),
		"slope 0":               entry(numbers, `"regression":{"intercept":1,"terms":[{"covariate":"weightKg","slope":0}],"residualSd":1}`),
		"no cut-off":            entry(numbers, `"cutOffs":[]`),
		"cut-off without side":  entry(numbers, `"cutOffs":[{"intercept":1,"derivedAgainst":"x"}]`),
		"cut-off without basis": entry(numbers, `"cutOffs":[{"intercept":1,"marks":"above"}]`),
		"cut-off, odd term":     entry(numbers, `"cutOffs":[{"intercept":1,"marks":"above","derivedAgainst":"x","terms":[{"covariate":"shoes","slope":1}]}]`),
		"cut-off, odd cap":      entry(numbers, `"cutOffs":[{"intercept":1,"marks":"above","derivedAgainst":"x","cap":{"covariate":"shoes","above":1,"value":1}}]`),
	} {
		if got, err := LoadEntries(strings.NewReader(table)); !errors.Is(err, ErrTable) || got != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func replace(t *testing.T, text, old, new string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("%q is in the text %d times", old, strings.Count(text, old))
	}
	return strings.Replace(text, old, new, 1)
}

// An operator reads the entries through the API in the form of the table.
func TestEntryAsJSON(t *testing.T) {
	text, err := json.Marshal(Entries()[0])
	if err != nil || !strings.Contains(string(text), `"definitionMatch":"close"`) || !strings.Contains(string(text), `"doi":"10.1148/radiol.2021210531"`) {
		t.Error(string(text), err)
	}
}
