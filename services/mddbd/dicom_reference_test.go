package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	json "mddb/internal/jsonx"
	"mddb/internal/reference"
	"mddb/internal/spine"
	"mddb/internal/stats"
)

func TestDicomReferenceChoice(t *testing.T) {
	for text, want := range map[string]struct {
		off  bool
		only int
	}{`true`: {}, `false`: {off: true}, `[]`: {off: true}, `["a","b"]`: {only: 2}} {
		var c dicomReferenceChoice
		if err := json.Unmarshal([]byte(text), &c); err != nil || c.off != want.off || len(c.only) != want.only {
			t.Errorf("%s: %+v %v", text, c, err)
		}
	}
	if err := json.Unmarshal([]byte(`"all"`), &dicomReferenceChoice{}); err == nil {
		t.Error("a text was taken")
	}
	if c := queryReferences("a,b"); c.off || len(c.only) != 2 {
		t.Errorf("%+v", c)
	}
	if !queryReferences("false").off || queryReferences("").off || queryReferences("true").off {
		t.Error("true, false and nothing are not told apart")
	}
}

// resultOf finds the comparison with an entry.
func resultOf(t *testing.T, list []reference.Assessment, entry string) *reference.Result {
	t.Helper()
	for i := range list {
		for j := range list[i].Results {
			if list[i].Results[j].EntryID == entry {
				return &list[i].Results[j]
			}
		}
	}
	t.Fatalf("no %s in %s", entry, hisJSON(list))
	return nil
}

func TestDicomReviewSetsTheVolumeBesideStudies(t *testing.T) {
	s, _, _ := expServer(t)
	mask := regLater + "/masks/left-kidney"
	study, _ := s.loadDocByRef("docs", expStudy, dicomDocumentLang)
	study.Meta[dicomMetaPatientSex] = []string{"F"}
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", study.Meta)
	facSet(t, s, `{"fact":"patientBirthYear","value":1970},{"fact":"patientHeightM","value":1.7,"date":"`+revSecond+`"},{"fact":"patientWeightKg","value":70,"date":"`+revSecond+`"}`, http.StatusOK)
	a := revAsk(t, s, regLater, mask, "")
	if len(a.References) != 1 || a.References[0].Measurement.Place != reference.Kidney || a.References[0].Measurement.Value.Value != roundTo(*a.Mask.VolumeMm3/1000, 2) ||
		a.References[0].Statement != reference.Statement {
		t.Fatalf("%+v", a.References)
	}
	if r := resultOf(t, a.References, "gao2011KidneyVolume"); slices.Contains(r.MissingFacts, reference.FactSex) || slices.Contains(r.MissingFacts, reference.FactAge) {
		t.Errorf("known facts are missing: %+v", r)
	}
	if a = revAsk(t, s, regLater, mask, `,"references":false`); a.References != nil {
		t.Errorf("%+v", a.References)
	}
	if a = revAsk(t, s, regLater, mask, `,"references":["perez2022"]`); a.References != nil {
		t.Errorf("a study without kidneys: %+v", a.References)
	}
	wrong := `{"collection":"docs","key":"` + regLater + `","mask":"` + mask + `","references":["nobody"]}`
	mskDecode[any](t, mskCall(t, s, "/v1/dicom/review", "application/json", wrong), http.StatusBadRequest)
	for _, kind := range []string{"spine", "aorta", "body"} {
		mskDecode[any](t, anaCall(t, s, kind, `"key":"`+regLater+`","references":["nobody"]`), http.StatusBadRequest)
	}
	if rec := repCall(s, "&references=nobody"); rec.Code != http.StatusBadRequest {
		t.Errorf("the report: %d", rec.Code)
	}
}

// What is withheld from a client reads the same whether the facts are known or not.
func TestDicomReferencesHideThePatient(t *testing.T) {
	s := &Server{Dicom: defaultDicomConfig()}
	hidden, err := s.newReferences(dicomReferenceChoice{personHidden: true}, func() (*dicomPerson, error) { return nil, errors.New("asked for the patient") })
	if err != nil {
		t.Fatal(err)
	}
	volume := []reference.Measurement{{Name: reference.VolumeMl, Place: reference.Kidney, Value: referenceValue(150, &stats.Uncertainty{PlusMinus: 5, Basis: []stats.Term{{Source: stats.SourceVoxel, PlusMinus: 5}}})}}
	r := resultOf(t, hidden.of(dicomScanFacts{}, volume), "gao2011KidneyVolume")
	if r.Applicable || r.Reasons[len(r.Reasons)-1] != dicomFactsWithheld || !slices.Equal(r.MissingFacts, []string{reference.FactContrast}) {
		t.Errorf("%+v", r)
	}
	if n := strings.Count(strings.Join(r.Reasons, ";"), dicomFactsWithheld); n != 1 {
		t.Errorf("said %d times: %v", n, r.Reasons)
	}
	person := &dicomPerson{date: "2025-07-10", ageBand: "50-54", facts: map[string]*dicomUsedFact{
		dicomFactBirthYear:     {dicomFactValue: dicomFactValue{Value: new(1970.0)}},
		dicomMetaPatientHeight: {dicomFactValue: dicomFactValue{Value: new(1.7)}},
	}}
	if exact, band := person.referenceSubject(false), person.referenceSubject(true); exact.Age.String() != "54-55" || band.Age.String() != "50-54" || *band.HeightCm != 170 {
		t.Errorf("%s %s", exact.Age, band.Age)
	}
	if v := referenceValue(5, nil); v.Uncertainty.Low != 0 || v.Uncertainty.Sources == nil {
		t.Errorf("%+v", v)
	}
	if v := referenceValue(5, &stats.Uncertainty{Interval: &stats.Interval{Low: 6, High: 9}}); v.Uncertainty.Low != 5 || v.Uncertainty.High != 9 {
		t.Errorf("%+v", v)
	}
}

// A place that is not certain, not clear or beside metal is not compared.
func TestDicomReferencesNeedTheirPlace(t *testing.T) {
	volume := 150000.0
	if organReferences("leftKidney", &dicomMaskInfo{VolumeMm3: &volume, Incomplete: true}) != nil || organReferences("gallbladder", &dicomMaskInfo{VolumeMm3: &volume}) != nil {
		t.Error("an organ the scan cuts off, or one without studies, was compared")
	}
	b := &bodycomp.Body{}
	b.Reference.Level, b.Reference.LevelCertain = "L3", false
	if bodyReferences(b) != nil {
		t.Error("a level that is not certain was compared")
	}
	b.Reference.LevelCertain, b.Reference.Slab.MuscleCm2 = true, measured.Value{Value: 150}
	if got := bodyReferences(b); len(got) != 3 || got[0].Name != reference.MuscleCm2 {
		t.Errorf("%+v", got) // the density of the muscles is not known
	}
	a := &aorta.Aorta{Bifurcation: &aorta.Bifurcation{DistanceMm: 300}, Stations: []aorta.Station{
		{DistanceMm: 251, EquivalentMm: 18, BoundaryClear: true}, {DistanceMm: 295, EquivalentMm: 16, BoundaryClear: true, Metal: true},
	}}
	if aortaReferences(a) != nil {
		t.Error("a bifurcation that is not certain was used")
	}
	a.Bifurcation.Certain = true
	if got := aortaReferences(a); len(got) != 1 || got[0].Place != reference.AortaAboveBifurcation5cm || got[0].Value.Value != 18 {
		t.Errorf("%+v", got)
	}
	density := 150.0
	sp := &spine.Spine{SliceMm: 2, Vertebrae: []spine.Vertebra{{Label: "L1", Level: 1, TrabecularHu: &density}, {Label: "L2", Level: 2}, {Label: "L3", Level: 3, Metal: true}},
		Discs: []spine.Disc{{Label: "L1/L2", UpperLevel: 1, LowerLevel: 2, Heights: spine.Heights{AnteriorMm: 8, MiddleMm: 9, PosteriorMm: 1}}, {Label: "L2/L3", UpperLevel: 2, LowerLevel: 3}}}
	if spineReferences(sp, new(4.0)) != nil || firstLumbar(sp) != nil {
		t.Error("names that are not certain were used")
	}
	sp.LabelsCertain = true
	got := spineReferences(sp, new(3.0))
	if len(got) != 4 || got[0].Name != reference.TrabecularHu || got[0].Value.Uncertainty.High != 155 || got[3].Value.Uncertainty.Low != 0 {
		t.Errorf("%+v", got)
	}
	if list, contrast, err := (&Server{}).analysisMeasurements(t.Context(), "docs", "k", nil); list != nil || contrast != nil || err != nil {
		t.Error("something that is not measured was compared")
	}
}

func TestDicomAnalysesSetMeasurementsBesideStudies(t *testing.T) {
	s := trunkServer(t)
	sp := anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	resultOf(t, sp.References, "castillo2023Trabecular")
	resultOf(t, sp.References, "shin2025MiddleL1L2")
	body := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`","references":["derstine2018"]`)
	if len(body.References) != 2 {
		t.Errorf("%s", hisJSON(body.References))
	}
	vessel := anaAsk[dicomAortaAnswer](t, s, "aorta", `"key":"`+trunkBefore+`"`)
	if r := resultOf(t, vessel.References, "hu2022Lower"); slices.Contains(r.MissingFacts, reference.FactContrast) {
		t.Errorf("the contrast agent the scan shows is not used: %+v", r)
	}
	anaCall(t, s, "spine", `"key":"`+trunkAfter+`"`)
	anaCall(t, s, "body", `"key":"`+trunkAfter+`"`) // of the latest study, which the question is about
	facts := hisGet[dicomFactsNeeded](t, s, "facts/needed", "subjectId=S7", http.StatusOK)
	at := slices.IndexFunc(facts.Needed, func(n dicomFactNeeded) bool { return n.Fact == dicomMetaPatientSex })
	if at < 0 || len(facts.Needed[at].References) == 0 {
		t.Errorf("%+v", facts.Needed)
	}
	r := mskDecode[*dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/71", nil, nil), http.StatusOK)
	if len(r.Spine.References) == 0 || len(r.Aorta.References) == 0 || len(r.Body.References) == 0 {
		t.Error("the report has no published values")
	}
	text := r.text()
	if strings.Count(text, reference.Statement) != 1 || !strings.Contains(text, "not applicable") || strings.Contains(strings.ToLower(text), "abnormal") {
		t.Errorf("%s", text)
	}
}

func TestDicomReferencesStopAtEveryStep(t *testing.T) {
	s := trunkServer(t)
	sp := anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`).Spine
	study, err := s.loadDicomStudyDoc(t.Context(), "docs", "dicom/71")
	if err != nil {
		t.Fatal(err)
	}
	person := personAt(nil, "", "")
	revSweep(t, 1, func(ctx context.Context) error {
		_, err := s.analysisReferences(ctx, &dicomAnalysisTarget{Collection: "docs", Key: trunkBefore}, dicomReferenceChoice{}, nil, sp)
		if err == nil {
			_, _, err = s.referencesWaiting(ctx, "docs", study, person)
		}
		return err
	})
	if noise, err := s.spineNoise(t.Context(), "docs", trunkBefore, &spine.Spine{}); noise != nil || err != nil {
		t.Errorf("a spine without a first lumbar vertebra: %v %v", noise, err)
	}
	if _, err := s.personOfSeries(t.Context(), "docs", "dicom/404/1"); err == nil {
		t.Error("a series that is not there has a patient")
	}
	if err := s.deleteDocumentInternal("docs", "dicom/71", dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	if p, err := s.personOfSeries(t.Context(), "docs", trunkBefore); err != nil || len(p.facts) > 0 {
		t.Errorf("a series without its study: %+v %v", p, err)
	}
	if _, err := s.sectionReferences(t.Context(), "docs", &dicomReport{}, "dicom/404/1", nil); err == nil {
		t.Error("a series that is not there was compared")
	}
}
