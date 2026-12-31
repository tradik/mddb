package reference

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
)

func ptr[T any](v T) *T { return &v }

func value(name, place string, v, plusMinus float64) Measurement {
	return Measurement{name, place, measured.New(v, 2, measured.Even("test", plusMinus))}
}

func woman(age string, height, weight float64) Subject {
	return Subject{SexFemale, ParseAge(age), &height, &weight}
}

// numbers is a table with one entry of volumeMl of the liver in this form.
func numbers(t *testing.T, form string) Options {
	t.Helper()
	return Options{Table: load(t, replace(t, goodEntry, `"distribution":{"mean":100,"sd":10}`, form))}
}

func only(t *testing.T, m Measurement, s Subject, o Options) Result {
	t.Helper()
	got := Assess(m, s, o).Results
	if len(got) != 1 {
		t.Fatalf("%d results", len(got))
	}
	return got[0]
}

func TestDistribution(t *testing.T) {
	liver := value(VolumeMl, Liver, 120, 5)
	r := only(t, liver, woman("40-44", 160, 60), numbers(t, `"distribution":{"mean":100,"sd":10}`))
	if !r.Applicable || r.ZScore.Value != 2 || r.ZScore.Low != 1.5 || *r.ZScore.High != 2.5 {
		t.Fatalf("%+v", r)
	}
	if p := r.Percentile; p.Value.Percent != 97.7 || p.Low.Percent != 93.3 || p.High.Percent != 99.4 {
		t.Errorf("%+v", p)
	}
	if r.Expected.Value != 100 || r.Range.Side != SideAbove || r.Range.BeyondMeasurementError || *r.Range.From != 80.4 || *r.Range.To != 119.6 {
		t.Errorf("%+v %+v", r.Expected, r.Range)
	}
	// The same spread as half of the central 95 %.
	if r := only(t, liver, woman("40", 160, 60), numbers(t, `"distribution":{"mean":100,"halfWidth95":19.6}`)); r.ZScore.Value != 2 {
		t.Errorf("%+v", r.ZScore)
	}
	far := only(t, value(VolumeMl, Liver, 200, 5), woman("40", 160, 60), numbers(t, `"distribution":{"mean":100,"sd":10}`))
	if far.Percentile.Low != (Rank{99.9, SideAbove}) || !far.Range.BeyondMeasurementError {
		t.Errorf("%+v", far.Percentile)
	}
	if low := only(t, value(VolumeMl, Liver, 10, 5), woman("40", 160, 60), numbers(t, `"distribution":{"mean":100,"sd":10}`)); low.Percentile.High != (Rank{0.1, SideBelow}) || low.Range.Side != SideBelow {
		t.Errorf("%+v", low.Percentile)
	}
}

// A body that reaches beyond the scan has no upper end, and JSON has to hold it.
func TestLowerBound(t *testing.T) {
	m := value(VolumeMl, Liver, 100, 5)
	m.Value.LowerBound = true
	a := Assess(m, woman("40", 160, 60), numbers(t, `"distribution":{"mean":100,"sd":10}`))
	r := a.Results[0]
	if r.ZScore.High != nil || r.Percentile.High.Edge != SideAbove || r.Range.BeyondMeasurementError {
		t.Errorf("%+v", r)
	}
	if _, err := json.Marshal(a); err != nil {
		t.Error(err)
	}
	if text := RenderText(a, ""); !strings.Contains(text, "at least 100 ml") {
		t.Error(text)
	}
}

func TestRegression(t *testing.T) {
	const form = `"regression":{"intercept":10,"terms":[{"covariate":"weightKg","slope":2},{"covariate":"ageYears","slope":-1}],"residualSd":5}`
	r := only(t, value(VolumeMl, Liver, 100, 5), woman("40", 160, 60), numbers(t, form))
	if r.Expected.Value != 90 || r.ZScore.Value != 2 || r.ZScore.Low != 1 || *r.ZScore.High != 3 {
		t.Errorf("%+v %+v", r.Expected, r.ZScore)
	}
	// The years of the band widen the range.
	r = only(t, value(VolumeMl, Liver, 100, 5), woman("40-44", 160, 60), numbers(t, form))
	if r.Expected.Low != 86 || *r.Expected.High != 90 || r.Expected.Value != 88 || r.ZScore.Low != 1 || *r.ZScore.High != 3.8 {
		t.Errorf("%+v %+v", r.Expected, r.ZScore)
	}
	r = only(t, value(VolumeMl, Liver, 100, 5), Subject{Sex: SexFemale, Age: ParseAge("40")}, numbers(t, form))
	if r.Applicable || !slices.Equal(r.MissingFacts, []string{FactWeight}) {
		t.Errorf("%+v", r)
	}
	open := numbers(t, form)
	open.Table[0].Study.Population.Covers[0].To = nil
	if r = only(t, value(VolumeMl, Liver, 100, 5), woman("50+", 160, 60), open); r.Applicable || !strings.Contains(r.Reasons[0], "has no end") {
		t.Errorf("%+v", r.Reasons)
	}
	// Both errors of a study may be stated; then the standard deviation counts.
	mae := `"regression":{"intercept":0,"terms":[{"covariate":"weightKg","slope":2}],"meanAbsoluteError":30}`
	r = only(t, value(VolumeMl, Liver, 100, 5), woman("40", 160, 60), numbers(t, mae))
	if !r.Applicable || r.Percentile != nil || r.Expected.Value != 120 || !strings.Contains(strings.Join(r.Notes, " "), "30 ml away") {
		t.Errorf("%+v", r)
	}
}

func TestPercentiles(t *testing.T) {
	o := numbers(t, `"percentiles":[{"percent":5,"value":50},{"percent":50,"value":100},{"percent":95,"value":200}]`)
	at := func(v, e float64) Result {
		return only(t, value(VolumeMl, Liver, v, e), woman("40", 160, 60), o)
	}
	if r := at(150, 10); r.Percentile.Value.Percent != 72.5 || r.Percentile.Low.Percent != 68 || r.Percentile.High.Percent != 77 || r.Expected.Value != 100 ||
		r.ZScore != nil || r.Range.Side != SideWithin || !r.Range.BeyondMeasurementError {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
	if r := at(45, 10); r.Percentile.Value != (Rank{5, SideBelow}) || r.Percentile.High.Edge != "" || r.Range.Side != SideBelow || r.Range.BeyondMeasurementError {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
	if r := at(250, 10); r.Percentile.Value != (Rank{95, SideAbove}) || r.Range.Side != SideAbove || !r.Range.BeyondMeasurementError {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
	// The two ends of an interval tell nothing about the percentiles between them.
	o = numbers(t, `"percentiles":[{"percent":2.5,"value":50},{"percent":97.5,"value":200}]`)
	if r := at(60, 5); r.Percentile != nil || r.Range.Side != SideWithin || !r.Range.BeyondMeasurementError {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
	o = numbers(t, `"percentiles":[{"percent":5,"value":50}]`)
	if r := at(50, 0); r.Percentile.Value != (Rank{Percent: 5}) || r.Range.To != nil || r.Range.Side != SideWithin {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
	o = numbers(t, `"percentiles":[{"percent":95,"value":50}]`)
	if r := at(60, 0); r.Range.From != nil || r.Range.Side != SideAbove || r.Percentile.Value.Edge != SideAbove {
		t.Errorf("%+v %+v", r.Percentile, r.Range)
	}
}

func TestCutOffs(t *testing.T) {
	spleen := func(v, e, weight float64) CutOffResult {
		r := only(t, value(VolumeMl, Spleen, v, e), woman("50", 170, weight), Options{Only: []string{"perez2023SpleenVolumeByWeight"}})
		return r.CutOffs[0]
	}
	if c := spleen(400, 20, 70); c.Value != 337.7 || c.Side != SideAbove || !c.BeyondMeasurementError {
		t.Errorf("%+v", c)
	}
	if c := spleen(330, 20, 70); c.Side != SideBelow || c.BeyondMeasurementError {
		t.Errorf("%+v", c)
	}
	// Above 125 kg the study has one value for all.
	if c := spleen(503, 0, 140); c.Value != 503 || c.Side != SideAbove || c.BeyondMeasurementError {
		t.Errorf("%+v", c)
	}
	density := Assess(value(TrabecularHu, "L1", 120, 4), woman("60-64", 160, 60), Options{Only: []string{"pickhardt2013"}})
	sides := []string{}
	for _, c := range density.Results[0].CutOffs {
		sides = append(sides, c.Side)
	}
	if !slices.Equal(sides, []string{SideBelow, SideBelow, SideAbove}) || density.Agreement != nil {
		t.Errorf("%v %+v", sides, density.Agreement)
	}
	if text := RenderText(density, ""); !strings.Contains(text, "The value lies below the cut-off of 160 HU published by Pickhardt PJ et al. 2013, and so does the whole interval of the measurement error") {
		t.Error(text)
	}
}

// Numbers from the publications, worked out by hand.
func TestShippedNumbers(t *testing.T) {
	r := only(t, value(EquivalentMm, AortaDescending, 26.3, 0), Subject{SexMale, ParseAge("55-59"), ptr(180.), ptr(80.)}, Options{Only: []string{"rogers2013"}})
	if !r.Applicable || r.Percentile.Value.Percent != 50 || r.Expected.Value != 26.3 { // 2.00 m²
		t.Errorf("%+v %+v", r.Percentile, r.Reasons)
	}
	// 160 cm² at 1.60 m are 62.5 cm²/m².
	r = only(t, value(VisceralFatCm2, LevelL3, 160, 10), woman("50-54", 160, 60), Options{Only: []string{"weston2024"}})
	if r.Compared.Value != 62.5 || r.Compared.Uncertainty.Low != 58.6 || r.Unit != "cm²/m²" || r.Percentile.Value.Percent != 65.9 {
		t.Errorf("%+v %+v", r.Compared, r.Percentile)
	}
	r = only(t, value(VolumeMl, Kidney, 145.72, 5), Subject{Sex: SexMale, Age: ParseAge("43")}, Options{ContrastAgent: ptr(false)})
	if !r.Applicable || math.Abs(r.ZScore.Value) > 0 || *r.Range.From != 91.4 {
		t.Errorf("%+v", r)
	}
}

func TestTwoStudies(t *testing.T) {
	m, s := value(EquivalentMm, AortaDescending, 30, 0.5), woman("60-64", 165, 65)
	a := Assess(m, s, Options{})
	if len(a.Results) != 2 || !a.Results[0].Applicable || !a.Results[1].Applicable {
		t.Fatalf("%+v", a.Results)
	}
	if g := a.Agreement; g == nil || g.Studies != 2 || g.Lowest != (Rank{Percent: 90, Edge: SideAbove}) || g.Highest.Percent != 93.7 || !g.Differ {
		t.Errorf("%+v", a.Agreement)
	}
	if text := RenderText(a, ""); !strings.Contains(text, "2 studies give a percentile; they range from above the 90th percentile to 94th. They place") {
		t.Error(text)
	}
	low := Assess(value(EquivalentMm, AortaDescending, 18, 0.5), s, Options{})
	if low.Agreement.Lowest.Percent != 0.7 || low.Agreement.Highest != (Rank{25, SideBelow}) || low.Agreement.Differ {
		t.Errorf("%+v", low.Agreement)
	}
}

func TestRenderedText(t *testing.T) {
	table := Entries()
	verdict := regexp.MustCompile(`(?i)\b(ab)?normal|patholog|disease[ds]? patient|healthy patient`)
	for i := range table {
		e := &table[i]
		m := value(e.Measurement, e.Place, 50, 3)
		for _, s := range []Subject{woman("30-34", 165, 65), {SexMale, ParseAge("60-64"), ptr(180.), ptr(80.)}, {}} {
			for _, contrast := range []bool{true, false} {
				a := Assess(m, s, Options{Table: table, ContrastAgent: &contrast, KVp: ptr(120.)})
				text := RenderText(a, "")
				if verdict.MatchString(text) {
					t.Fatalf("%s: %q in\n%s", e.ID, verdict.FindString(text), text)
				}
				if !strings.HasSuffix(text, Statement+"\n") || strings.Contains(text, "%!") || text != RenderText(a, "xx") {
					t.Fatal(text)
				}
			}
		}
	}
}

func TestSentences(t *testing.T) {
	text := func(m Measurement, form string) string {
		return RenderText(Assess(m, woman("40-44", 160, 60), numbers(t, form)), "en")
	}
	const spread, one, last = `"distribution":{"mean":100,"sd":10}`, `"percentiles":[{"percent":5,"value":50}]`, `"percentiles":[{"percent":95,"value":50}]`
	const many = `"percentiles":[{"percent":5,"value":50},{"percent":95,"value":200}]`
	const byAge = `"regression":{"intercept":100,"terms":[{"covariate":"ageYears","slope":-1}],"residualSd":5}`
	uneven := Measurement{VolumeMl, Liver, measured.New(100, 0, measured.Source{Basis: "x", Minus: 1, Plus: 5})}
	for _, c := range []struct {
		text, want string
	}{
		{text(value(VolumeMl, Liver, 105, 5), spread), "Volume, liver: 105 ± 5 ml.\n- In the cited study group (women and men, X) this lies at the 69th percentile (range: 50th to 84th, given the measurement error); the expected value is 100 ml."},
		{text(value(VolumeMl, Liver, 105, 5), spread), "The value lies within the central 95 % of the cited study group (80.4 to 119.6 ml), and so does the whole interval of the measurement error."},
		{text(uneven, spread), "Volume, liver: 100 ml (99 to 105 given the measurement error)."},
		{text(value(VolumeMl, Liver, 125, 0), spread), "at the 99.4th percentile"},
		{text(value(VolumeMl, Liver, 49, 5), byAge), "the expected value is 58 (56 to 60) ml"},
		{text(value(VolumeMl, Liver, 49, 5), one), "this lies below the 5th percentile"},
		{text(value(VolumeMl, Liver, 49, 5), one), "The value lies below the 5th percentile of the cited study group (50 ml), but the interval of the measurement error reaches across a limit."},
		{text(value(VolumeMl, Liver, 60, 5), one), "The value lies above the 5th percentile"},
		{text(value(VolumeMl, Liver, 60, 5), last), "The value lies above the 95th percentile"},
		{text(value(VolumeMl, Liver, 40, 5), last), "The value lies below the 95th percentile"},
		{text(value(VolumeMl, Liver, 40, 5), many), "The value lies below the 5th percentile"},
		{text(value(VolumeMl, Liver, 240, 5), many), "The value lies above the 95th percentile"},
		{text(value(VolumeMl, Liver, 90, 5), many), "The value lies between the 5th and the 95th percentile of the cited study group (50 to 200 ml)"},
		{text(value(VolumeMl, "tail", 90, 5), many), "Volume, tail: 90 ± 5.\nThe table has no reference values"},
		{RenderText(Assess(value(VolumeMl, Liver, 90, 5), Subject{}, numbers(t, spread)), ""), "- A B 2020: not applicable, because it is not known: the age at the scan."},
	} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%q is not in\n%s", c.want, c.text)
		}
	}
	for v, want := range map[float64]string{1: "1st", 2: "2nd", 3: "3rd", 11: "11th", 13: "13th", 22: "22nd", 97.5: "97.5th"} {
		if got := ordinal(v); got != want {
			t.Errorf("%s for %g", got, v)
		}
	}
}
