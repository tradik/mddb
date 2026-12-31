package stonefacts

import (
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// factsWith are facts with given measurements, each with an even error.
func factsWith(density, densityError, skin, skinError, diameter, volume float64) *Facts {
	mean := measured.New(skin, 0, measured.Even("test", skinError))
	return &Facts{
		Density: Density{MeanHu: measured.New(density, 0, measured.Even("test", densityError))},
		Size: Size{
			LargestDiameterMm: measured.New(diameter, 1, measured.Even("test", 0.5)), VolumeMm3: measured.New(volume, 1),
			EllipsoidVolumeMm3: measured.New(volume, 1, measured.Even("test", 5)),
		},
		SkinDistance: SkinDistance{MeanMm: &mean},
	}
}

func estimatesOf(t *testing.T, f *Facts, in *Input) map[string]OutcomeEstimate {
	t.Helper()
	o, err := Options{}.resolve()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]OutcomeEstimate{}
	for _, e := range f.estimates(in, &o) {
		out[e.Model] = e
	}
	return out
}

func scores(e OutcomeEstimate) (out []int) {
	for _, g := range e.Possible {
		out = append(out, g.Score)
	}
	return out
}

// A measurement whose interval holds a limit gives both scores and both rates.
func TestLimitWithinError(t *testing.T) {
	e := estimatesOf(t, factsWith(590, 30, 90, 4, 15, 500), &Input{})["tripleD2015"]
	if !e.Applicable || e.Estimate.Score != 2 || e.Estimate.Percent != 78.7 || !slices.Equal(scores(e), []int{1, 2}) || *e.LowPercent != 41.3 || *e.HighPercent != 78.7 {
		t.Errorf("density at the limit: %+v", e)
	}
	if !e.Inputs[1].WithinError || !e.Inputs[1].Met || e.Inputs[2].WithinError || e.Citation.DOI == "" || e.Estimate.IntervalBasis != intervalNone {
		t.Errorf("%+v", e.Inputs)
	}
	e = estimatesOf(t, factsWith(500, 30, 90, 4, 15, 500), &Input{})["tripleD2015"]
	if !slices.Equal(scores(e), []int{2}) || *e.LowPercent != *e.HighPercent {
		t.Errorf("no limit within an error: %+v", e.Possible)
	}
	// Two limits within their errors give four combinations.
	e = estimatesOf(t, factsWith(890, 30, 89, 4, 15, 500), &Input{FociInKidney: new(1)})["attenuationAndDistance2008"]
	if len(e.Possible) != 4 || e.Estimate.Percent != 91 || *e.LowPercent != 41 || *e.HighPercent != 91 {
		t.Errorf("two limits: %+v", e.Possible)
	}
}

// A model is not applied outside its study group.
func TestPopulation(t *testing.T) {
	number := func(v float64) *float64 { return &v }
	count := func(v int) *int { return &v }
	why := func(e OutcomeEstimate, applicable bool, text string) {
		t.Helper()
		all := strings.Join(slices.Concat(e.Reasons, e.Notes), "; ")
		if e.Applicable != applicable || !strings.Contains(all, text) || (e.Estimate != nil) != applicable {
			t.Errorf("%s: applicable %v, %s", e.Model, e.Applicable, all)
		}
	}
	small := estimatesOf(t, factsWith(500, 30, 90, 4, 6, 100), &Input{})
	why(small["tripleD2019"], false, "below the 10 mm")
	why(small["attenuationAndDistance2008"], false, "number of stones not known")
	why(small["tripleD2015"], true, "states no limits of stone size")
	why(estimatesOf(t, factsWith(500, 30, 90, 4, 25, 4000), &Input{})["tripleD2019"], false, "above the 20 mm")
	why(estimatesOf(t, factsWith(500, 30, 90, 4, 10.2, 300), &Input{})["tripleD2019"], true, "lower limit")
	why(estimatesOf(t, factsWith(500, 30, 90, 4, 19.8, 3000), &Input{})["tripleD2019"], true, "upper limit")
	f := factsWith(500, 30, 90, 4, 15, 1000)
	f.Position = Position{Third: ThirdMiddle, ThirdsPossible: []string{ThirdMiddle}, Along: &measured.Value{}}
	why(estimatesOf(t, f, &Input{})["quadrupleD2022"], false, "age not known")
	why(estimatesOf(t, f, &Input{Age: &AgeRange{From: 18}})["quadrupleD2022"], true, "")
	why(estimatesOf(t, f, &Input{Age: &AgeRange{From: 15, To: number(19)}})["quadrupleD2022"], false, "age not known exactly enough")
	why(estimatesOf(t, f, &Input{Age: &AgeRange{From: 12, To: number(13)}})["quadrupleD2022"], false, "younger than")
	why(estimatesOf(t, f, &Input{FociInKidney: count(2)})["attenuationAndDistance2008"], false, "2 foci")
	old := Population{MaxAgeYears: number(60)}
	e := OutcomeEstimate{}
	for _, age := range []AgeRange{{From: 70}, {From: 55}, {From: 55, To: number(65)}} {
		old.match(&e, f, &Input{Age: &age})
	}
	if len(e.Reasons) != 3 || !strings.Contains(e.Reasons[0], "older than") || !strings.Contains(e.Reasons[2], "exactly enough") {
		t.Errorf("%+v", e.Reasons)
	}
	f.contrastUnknown = true
	why(estimatesOf(t, f, &Input{})["tripleD2015"], false, "contrast agent not known")
	f.SkinDistance.MeanMm = nil
	why(estimatesOf(t, f, &Input{})["tripleD2015"], false, "skinToStoneMm was not measured")
}

// The place in the kidney is a criterion, open at the border of the lower third.
func TestLowerThird(t *testing.T) {
	f := factsWith(500, 30, 90, 4, 15, 1000)
	f.Position = Position{Third: ThirdLower, ThirdsPossible: []string{ThirdLower, ThirdMiddle}, Along: &measured.Value{}}
	e := estimatesOf(t, f, &Input{Age: &AgeRange{From: 40, To: new(41.0)}})["quadrupleD2022"]
	if len(e.Possible) != 2 || e.Estimate.IntervalBasis != intervalCalculated || e.Estimate.Patients == 0 {
		t.Errorf("%+v", e)
	}
	if low, high := wilson(54, 85); low < 52 || low > 54 || high < 72 || high > 74 {
		t.Errorf("Wilson's interval is %g to %g", low, high)
	}
	percent := 60.0
	m := Model{Scoring: ScoringCount, Rates: []Rate{{Score: new(int), Percent: &percent, LowPercent: &percent, HighPercent: &percent}}}
	if g := m.group(0); g.IntervalBasis != intervalPublished || *g.LowPercent != 60 {
		t.Errorf("%+v", g)
	}
}

// The models can be chosen, and the factors tell the side of their marks.
func TestSelectionAndFactors(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, -20}, Radius: round(6)})
	in := inputOf(b, scanner(bodyphantom.Supine, segment.Spacing{Slice: 3, Row: 1.5, Column: 1.5}, b))
	f := analysed(t, in, Options{Models: []string{"tripleD2019"}})
	if len(f.OutcomeEstimates) != 1 || f.OutcomeEstimates[0].Model != "tripleD2019" || f.Statement != Statement {
		t.Errorf("%+v", f.OutcomeEstimates)
	}
	relations := map[string]string{}
	for _, p := range f.PlanningFactors {
		relations[p.Name] = p.Relation
	}
	if relations[FactorSize] != RelationBetween || relations[FactorDensity] != RelationBelow || relations[FactorSkin] != RelationBelow || relations[FactorPosition] != RelationSame {
		t.Errorf("%v", relations)
	}
	in.Kidney = nil
	f = analysed(t, in, Options{Models: []string{}, SizeMarksMm: []float64{5}, DensityMarkHu: f.Density.MeanHu.Value})
	if p := f.PlanningFactors; len(f.OutcomeEstimates) != 0 || p[0].Relation != RelationAbove || !p[1].WithinError || p[1].Relation != RelationAbove || p[3].Relation != RelationNotMeasured {
		t.Errorf("%+v", p)
	}
	f.SkinDistance.MeanMm = nil
	f.Position = Position{Third: ThirdMiddle, ThirdsPossible: []string{ThirdLower, ThirdMiddle}}
	f.Density.Bias = BiasLow
	o, _ := Options{}.resolve()
	if p := f.factors(&o); p[1].Reason == "" || p[2].Relation != RelationNotMeasured || p[3].Relation != RelationOther || !p[3].WithinError {
		t.Errorf("%+v", p)
	}
}
