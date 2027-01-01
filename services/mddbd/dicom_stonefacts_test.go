package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/reference"
	"mddb/internal/review"
	"mddb/internal/stonefacts"
)

const stnMask = regLater + "/masks/left-kidney"

func TestDicomStoneFactsOfAReview(t *testing.T) {
	s, _, a := expServer(t)
	for i := range a.DenseFoci {
		f := a.DenseFoci[i].StoneFacts
		if f == nil || f.Side != stonefacts.SideLeft || f.Statement != stonefacts.Statement || len(f.PlanningFactors) != 4 || len(f.OutcomeEstimates) != len(shippedStoneModels()) || f.Position.Third == "" {
			t.Fatalf("%+v", f)
		}
	}
	var followed *stonefacts.History
	for i := range a.FocusHistory {
		if h := a.FocusHistory[i].History; h != nil && len(h.Intervals) > 0 {
			followed = h
		}
	}
	if followed == nil || len(followed.Dates) != 2 || followed.Intervals[0].Days != 181 {
		t.Fatalf("%+v", followed)
	}
	grown := followed.Intervals[0].Changes[0]
	if grown.Measure != stonefacts.MeasureLargestDiameter || grown.Change.Change <= 0 {
		t.Errorf("%+v", grown)
	}
	own := revAsk(t, s, regLater, stnMask, `,"stoneFacts":{"sizeMarksMm":[2],"densityMarkHu":500,"skinDistanceMarkMm":50,"positionMark":"middle","models":[]}`).DenseFoci[0].StoneFacts
	if len(own.OutcomeEstimates) != 0 || own.PlanningFactors[0].Relation != stonefacts.RelationAbove || own.PlanningFactors[3].Reference != stonefacts.ThirdMiddle {
		t.Errorf("%+v", own)
	}
	for _, wrong := range []string{`{"positionMark":"left"}`, `{"models":["nobody"]}`, `{"sizeMarksMm":[20,10]}`} {
		rec := mskCall(t, s, "/v1/dicom/review", "application/json", `{"collection":"docs","key":"`+regLater+`","mask":"`+stnMask+`","stoneFacts":`+wrong+`}`)
		if body := mskDecode[map[string]any](t, rec, http.StatusBadRequest); !strings.Contains(hisJSON(body), "stoneFacts: ") {
			t.Errorf("%s: %v", wrong, body)
		}
	}
	most := dicomStoneMaxFoci
	defer func() { dicomStoneMaxFoci = most }()
	dicomStoneMaxFoci = 1
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	b := revAsk(t, s, regLater, stnMask, "")
	if b.DenseFoci[1].StoneFacts != nil || !strings.Contains(b.DenseFoci[1].StoneFactsReason, "only the 1 largest by volume of the ") {
		t.Errorf("%+v", b.DenseFoci[1])
	}
	r := repOf(t, s, "")
	if len(r.StoneFacts) != 1 || !strings.Contains(strings.Join(r.Limits, "\n"), "not measured as possible stones: only the 1 largest by volume of the ") {
		t.Errorf("%+v", r.Limits)
	}
}

func TestDicomStoneFactsInTheReport(t *testing.T) {
	s, _, a := expServer(t)
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[1].Centre), "rejected")
	r := repOf(t, s, "")
	if len(r.StoneFacts) != 1 {
		t.Fatalf("a rejected focus is among them, or none: %+v", r.StoneFacts)
	}
	f := &r.StoneFacts[0]
	if f.Finding != r.Findings.Confirmed[0].ID || f.Organ != "left kidney" || f.History == nil || len(f.OutcomeEstimates) == 0 || f.Statement == "" ||
		valueOf(t, f.Measures, "stoneLargestDiameterMm").Value != a.DenseFoci[0].StoneFacts.Size.LargestDiameterMm.Value || valueOf(t, f.Measures, "stoneMeanHu").Uncertainty == nil {
		t.Errorf("%+v", f)
	}
	text := r.text()
	for _, want := range []string{
		"Dense foci of the kidneys measured as possible stones", "largest diameter of the possible stone: ", "beside marks for planning:", "published rate, Triple D score", "source: ",
		"from " + revFirst + " to " + revSecond + ", 181 days:", stonefacts.Statement,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in\n%s", want, text)
		}
	}
	rec := repCall(s, "&deidentify=true")
	apart := mskDecode[*dicomReport](t, rec, http.StatusOK)
	if h := apart.StoneFacts[0].History; h.Dates[0].Date != "about 6 months before this scan" || strings.Contains(rec.Body.String(), revFirst) || h.Intervals[0].From != h.Dates[0].Date {
		t.Errorf("%+v", h)
	}
	if r = repOf(t, s, "&references=false"); r.Organs[0].References != nil {
		t.Error("published values nobody asked for")
	}
}

// Rates of study groups reach the model that writes for the patient only when the
// clinician says so, and only for what was confirmed.
func TestDicomOutcomeEstimatesForThePatient(t *testing.T) {
	s, m, a := expServer(t)
	call := func(fields string) string {
		t.Helper()
		mskDecode[any](t, expCall(t, s, fields), http.StatusOK)
		return m.bodies[len(m.bodies)-1]
	}
	if sent := call(""); strings.Contains(sent, "stoneLargestDiameterMm") {
		t.Error("a focus nobody confirmed was sent")
	}
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	if sent := call(""); !strings.Contains(sent, "stoneLargestDiameterMm") || strings.Contains(sent, "Triple D") || strings.Contains(sent, "kidneyVolume") {
		t.Error("the measurements are missing, or the rates were sent")
	}
	if sent := call(`,"includeOutcomeEstimates":true`); !strings.Contains(sent, "Triple D") {
		t.Error("the rates the clinician asked for were not sent")
	}
}

func TestDicomStoneFactsStop(t *testing.T) {
	s, _, _ := expServer(t)
	mask, err := s.loadDicomMask(t.Context(), "docs", stnMask)
	if err != nil {
		t.Fatal(err)
	}
	q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: stnMask, Organ: "leftKidney"}
	err = s.readDicomSeries(t.Context(), "docs", regLater, func(d *dicomSeries) error {
		revSweep(t, 1, func(ctx context.Context) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			_, _, err := s.stoneInput(ctx, d, q, mask, 1, true)
			return err
		})
		uneven := *d.manifest
		uneven.Geometry = nil
		bent := *d
		bent.manifest = &uneven
		stones, err := s.measureStones(t.Context(), &bent, q, &dicomKidneyFoci{mask: mask, list: make([]review.DenseFocus, 1), own: true}, revMemory(t))
		if err != nil || stones[0].facts != nil || stones[0].reason != errDicomNotEven.Error() {
			t.Errorf("%+v %v", stones, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.reviewReferences(t.Context(), &dicomReviewRequest{fociOnly: true}, nil, nil); err != nil {
		t.Error(err)
	}
	if (&dicomReviewed{}).stone(0) != (dicomStone{}) {
		t.Error("a focus that was not measured has facts")
	}
	if stoneHistory([]dicomFocusAtDate{{StudyDate: ""}, {StudyDate: revSecond}, {StudyDate: revFirst}}, revFirst) != nil {
		t.Error("a history without a measurement")
	}
}

func TestDicomAgeForModels(t *testing.T) {
	at := func(band string) *stonefacts.AgeRange { return (&dicomPerson{ageBand: band}).ageForModels() }
	if at("") != nil || at("90+").To != nil || at("90+").From != 90 || at("40-44").From != 40 || *at("40-44").To != 44 {
		t.Errorf("%+v %+v", at("90+"), at("40-44"))
	}
}

// Foci beyond the bound are counted, for the reviewed date and for the others.
func TestDicomStonesLeftOut(t *testing.T) {
	left := "only the 20 largest by volume of the 23 dense foci of this date were measured as possible stones, and 3 were not"
	stones := make([]dicomStone, 23)
	for i := dicomStoneMaxFoci; i < len(stones); i++ {
		stones[i].reason = stonesLeftOut(len(stones))
	}
	date := func(day string, stones []dicomStone) *dicomReviewDate {
		return &dicomReviewDate{mask: &dicomMaskInfo{StudyDate: day}, seen: &dicomReviewed{stones: stones}, current: day == revSecond}
	}
	a := &dicomReviewAnswer{Organ: "leftKidney"}
	uneven := make([]dicomStone, 23)
	uneven[20].reason = "the slices are uneven"
	a.addFoci(&dicomReviewed{}, []*dicomReviewDate{{mask: &dicomMaskInfo{}}, date("2020-01-01", stones[:1]), date("2021-01-01", uneven), date(revFirst, stones), date(revSecond, stones)}, nil, nil)
	caveats := strings.Join(a.Caveats, "\n")
	allOf(t, "the caveats", caveats, revFirst+": "+left+".", revSecond+": "+left+".")
	if strings.Count(caveats, "largest by volume") != 2 {
		t.Error(caveats)
	}
	r := &dicomReport{}
	r.addStones(a)
	if want := "Dense foci of the left kidney of " + revFirst + ": " + left + "."; len(r.Limits) != 1 || r.Limits[0] != want {
		t.Errorf("%q", r.Limits)
	}
}

// Every form a possible stone can take in the text, without the name of a field.
func TestDicomStoneText(t *testing.T) {
	value := func(v float64) *measured.Value {
		return &measured.Value{Value: v, Uncertainty: measured.Interval{Low: v - 1, High: v + 2}}
	}
	group := stonefacts.Group{Score: 2, Percent: 78.7, LowPercent: new(70.0), HighPercent: new(85.0), IntervalBasis: "published"}
	model := stonefacts.OutcomeEstimate{
		Name: "A score", Treatment: "shock waves", Outcome: "stone free", Population: stonefacts.Population{Patients: 1, Description: "One centre."},
		Citation: stonefacts.Citation{Authors: "Tran TY", Title: "T", Journal: "J", Year: 2015, Volume: "1", Pages: "2", DOI: "10.1/y"}, CheckedAgainst: "abstract",
	}
	fits, not := model, model
	fits.Estimate, fits.Possible, fits.LowPercent, fits.HighPercent, fits.Notes = &group, []stonefacts.Group{group, {Percent: 41.3}}, new(41.3), new(78.7), []string{"No limits."}
	fits.Inputs = []stonefacts.ModelInput{
		{Measure: stonefacts.MeasureDensity, Value: value(500), Below: 600, Met: true}, {Measure: stonefacts.MeasureSkin, Value: value(121), Below: 120, WithinError: true},
		{Measure: stonefacts.MeasureLowerThird, Value: value(1)}, {Measure: stonefacts.MeasureVolume},
	}
	not.Reasons = []string{"skinToStoneMm was not measured", "there are 2 foci"}
	history := &dicomStoneHistory{stonefacts.History{
		Dates: []stonefacts.AtDate{{Date: "2024-01-01", State: review.StatePresent, MeanHu: value(500)}, {Date: "2024-02-01", State: review.StateAbsent}, {Date: "2024-06-01", State: review.StatePresent}},
		Intervals: []stonefacts.Interval{{From: "2024-01-01", To: "2024-06-01", Days: 152, Changes: []stonefacts.Difference{
			{Measure: "meanHu", Unit: "HU", Change: measured.Change{Change: 5, NotJudged: "another voltage"}, PerYear: &measured.Rate{PerYear: 12}},
			{Measure: stonefacts.MeasureShift, Unit: "mm", Change: measured.Change{Change: 1, Uncertainty: measured.Interval{High: 2}}}, {Measure: stonefacts.MeasureVolume, Unit: "mm3", Change: measured.Change{Change: 9, Percent: new(50.0), BeyondMeasurementError: true}},
		}}},
		Overall: &stonefacts.Interval{From: "2024-01-01", To: "2024-06-01", Days: 152}, Absent: []string{"2024-02-01"},
	}}
	w := &reportText{}
	w.stones([]dicomReportStoneFacts{{
		Finding: "F1", Organ: "left kidney", OutcomeEstimates: []stonefacts.OutcomeEstimate{fits, not}, History: history, Statement: "The clinician decides.", Notes: []string{"Dense."},
		PlanningFactors: []stonefacts.Factor{
			{Name: stonefacts.FactorSize, Value: value(12), Unit: "mm", References: []float64{10, 20}, Relation: stonefacts.RelationBetween},
			{Name: stonefacts.FactorDensity, Value: value(999), Unit: "HU", References: []float64{1000}, Relation: stonefacts.RelationBelow, WithinError: true, Reason: "contrast agent"},
			{Name: stonefacts.FactorSize, Value: value(25), Unit: "mm", References: []float64{10, 20}, Relation: stonefacts.RelationAbove},
			{Name: stonefacts.FactorSkin, Relation: stonefacts.RelationNotMeasured, Reason: stonefacts.ReasonSkinOutsideField},
			{Name: stonefacts.FactorPosition, Text: "middle", Reference: "lower", Relation: stonefacts.RelationOther},
		},
	}})
	text := w.String()
	for _, want := range []string{
		"largest diameter of the possible stone: 12 mm +/- 2, between 11 and 14, between the marks of 10 and 20 mm\n",
		"below the mark of 1000 HU, but a mark lies within the error; contrast agent\n", "at or above the mark of 20 mm\n",
		"distance to the skin: not measured, the skin lies outside the scanned field\n", "third of the kidney: middle, the mark is the lower third\n",
		"78.7 % of the patients of the study with a score of 2, 95 % confidence interval 70 to 85, as published\n", "rates from 41.3 to 78.7 %\n", ", below 600\n",
		", not below 120, but the limit lies within the error\n", "in the lower third: yes\n", "volume of the possible stone: not measured\n", "study group: 1 patient. One centre.\n",
		"not applicable: distance to the skin was not measured; there are 2 foci\n", "DOI 10.1/y. The numbers were compared with the abstract.\n",
		"2024-02-01: not found\n", "not held against the error: another voltage\n", "; 12 HU per year; not held", "; 50 %; larger than the error\n", "1 mm +/- 1; within the error\n", "152 days, first to last:\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in\n%s", want, text)
		}
	}
	for _, line := range linesOf(text, "") {
		if name := camelCase.FindString(line); name != "" {
			t.Errorf("the name of a field in %q", line)
		}
	}
	history.Overall.From, history.Absent[0] = dicomTimeOf+"this scan", dicomTimeOf+"this scan"
	if history.deidentify(); history.Overall.From != "this scan" || history.Absent[0] != "this scan" {
		t.Errorf("%+v", history)
	}
	d := &dicomDenseFocus{StoneFacts: &stonefacts.Facts{Density: stonefacts.Density{Saturated: true}, Position: stonefacts.Position{ThirdsPossible: []string{"middle", "lower"}}}}
	if n := newReportStone("left kidney", d).Notes; len(n) != 2 || !strings.Contains(n[1], "middle or lower third") {
		t.Errorf("%v", n)
	}
	list := []reference.Assessment{{Measurement: reference.Measurement{Name: "volumeMl", Place: "liver"}}}
	w = &reportText{}
	w.published(&dicomReport{Organs: []dicomReportOrgan{{Organ: "liver", References: list}}, Body: &dicomReportSection{References: list}})
	if text = w.String(); strings.Count(text, reference.Statement) != 1 || !strings.Contains(text, "  body:\n") {
		t.Errorf("%s", text)
	}
}
