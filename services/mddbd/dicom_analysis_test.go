package main

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/bodycomp"
	"mddb/internal/phantom"
)

const trunkPair = `"beforeKey":"` + trunkBefore + `","afterKey":"` + trunkAfter + `"`

func near(got, want, within float64) bool { return math.Abs(got-want) <= within }

func TestDicomSpineMeasuresTheDrawnTrunk(t *testing.T) {
	s := trunkServer(t)
	plain := anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	if plain.StudyDate != "2024-01-10" || plain.Disclaimer != dicomAnalysisDisclaimer || plain.Masks != nil || !plain.Spine.LabelsCertain || len(plain.Spine.LevelsToReview) != 0 {
		t.Errorf("%+v", plain)
	}
	for _, v := range plain.Spine.Vertebrae {
		if !near(v.Heights.AnteriorMm, 28, 2) || !near(v.Heights.PosteriorMm, 28, 2) {
			t.Errorf("%s: %+v", v.Label, v.Heights)
		}
	}
	c := anaAsk[dicomSpineComparison](t, s, "spine/compare", trunkPair)
	marked := map[string]bool{}
	for _, v := range c.Comparison.ChangesToReview {
		marked[v.Label+" "+v.Measurement] = true
	}
	if c.BeforeDate != "2024-01-10" || c.AfterDate != "2025-01-09" || !marked["L2 anteriorMm"] {
		t.Errorf("%+v, marked %v", c.dicomPairAnswer, marked)
	}
	// A higher limit marks less.
	c = anaAsk[dicomSpineComparison](t, s, "spine/compare", trunkPair+`,"compareOptions":{"bodyHeightChangeMm":20}`)
	for _, v := range c.Comparison.ChangesToReview {
		if v.Label == "L2" && v.Measurement == "anteriorMm" {
			t.Errorf("%+v is below the limit", v)
		}
	}
}

func TestDicomAortaMeasuresTheDrawnTrunk(t *testing.T) {
	s := trunkServer(t)
	before := anaAsk[dicomAortaAnswer](t, s, "aorta", `"key":"`+trunkBefore+`"`)
	if before.SpineUsed || before.Masks != nil || !near(before.Aorta.Summary.MaxMm, 22, 2.5) {
		t.Errorf("used %v, %+v", before.SpineUsed, before.Aorta.Summary)
	}
	// The spine of the series goes in once it is measured.
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	if again := anaAsk[dicomAortaAnswer](t, s, "aorta", `"key":"`+trunkBefore+`"`); !again.SpineUsed || !again.Aorta.ZonesCertain {
		t.Errorf("used %v, zones certain %v", again.SpineUsed, again.Aorta.ZonesCertain)
	}
	c := anaAsk[dicomAortaComparison](t, s, "aorta/compare", trunkPair+`,"compareOptions":{"intervalDays":1}`)
	if len(c.Comparison.ChangesToReview) == 0 || c.Comparison.Options.IntervalDays != 365 {
		t.Errorf("%+v", c.Comparison.Options)
	}
	for _, m := range c.Comparison.Maximum {
		if m.PerYear == nil {
			t.Errorf("%+v has no change in a year", m)
		}
	}
}

func TestDicomBodyMeasuresTheDrawnTrunk(t *testing.T) {
	s := trunkServer(t)
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	b := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`"`)
	// Less than drawn: the spinous processes reach into the fat of the back.
	fat := math.Pi * ((95+15)*(70+15) - 95*70) / 100
	if !b.SpineUsed || !b.Body.Reference.LevelCertain || !near(b.Body.Reference.Slab.SubcutaneousFatCm2.Value, fat, fat/4) {
		t.Errorf("used %v, %+v, want fat of %.0f cm²", b.SpineUsed, b.Body.Reference, fat)
	}
	if b.Stated == nil || *b.Stated.WeightKg != 80 || *b.Stated.HeightM != 1.8 {
		t.Errorf("stated %+v", b.Stated)
	}
	// The vertebrae of one series alone match nothing.
	body := anaRefused(t, anaCall(t, s, "body/compare", trunkPair), http.StatusConflict, "noMatch")
	if text := body["error"].(string); !strings.Contains(text, "measure the spine of both series first") {
		t.Error(text)
	}
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkAfter+`"`)
	c := anaAsk[dicomBodyComparison](t, s, "body/compare", trunkPair)
	if c.SideBySide.Dates != [2]string{"2024-01-10", "2025-01-09"} || c.SideBySide.Days != 365 || len(c.SideBySide.Rows) == 0 {
		t.Errorf("%+v", c.SideBySide)
	}
	for _, d := range c.Comparison.AtLevel {
		if d.Measure == "subcutaneousFatCm2" && (d.Change.Change < 40 || !d.BeyondMeasurementError) {
			t.Errorf("%+v", d)
		}
	}
	// Without the study there is nothing stated, without a date no time between.
	drawnTrunk{fat: 15}.store(t, s, "dicom/75/1", "", "S7")
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"dicom/75/1"`)
	c = anaAsk[dicomBodyComparison](t, s, "body/compare", `"beforeKey":"dicom/75/1","afterKey":"`+trunkAfter+`"`)
	if c.SideBySide.Dates != [2]string{"", "2025-01-09"} || c.SideBySide.Days != 0 {
		t.Errorf("%+v", c.SideBySide)
	}
	if b = anaAsk[dicomBodyAnswer](t, s, "body", `"key":"dicom/75/1"`); b.Stated != nil {
		t.Errorf("stated %+v", b.Stated)
	}
	addTestDoc(t, s, "docs", "dicom/75", dicomDocumentLang, "a study", map[string][]string{metaKind: {dicomKindStudy}})
	if b = anaAsk[dicomBodyAnswer](t, s, "body", `"key":"dicom/75/1"`); b.Stated != nil {
		t.Errorf("stated %+v", b.Stated)
	}
}

// Without names for the vertebrae the masks of the kidneys give the level.
func TestDicomBodyTakesTheKidneys(t *testing.T) {
	s := dicomTestServer(t)
	t.Cleanup(func() { dicomAnalyses.forget("") })
	drawnTrunk{fat: 15, bare: true}.store(t, s, trunkBare, "2024-06-10", "S8")
	ask := func() *bodycomp.Body {
		return anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBare+`"`).Body
	}
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBare+`"`)
	if b := ask(); b.Reference.LevelCertain || b.Reference.Basis == bodycomp.BasisKidneyPoles {
		t.Errorf("without anything to go by: %+v", b.Reference)
	}
	for label, from := range map[string]int{"Left kidney": 40, "Right kidney": 44, "Liver": 20} {
		s3StoreMask(t, s, "docs", trunkBare, label, func(slice, row, col int) bool { return slice >= from && slice < 70 && row < 30 && col < 30 })
	}
	if b := ask(); b.Reference.Basis != bodycomp.BasisKidneyPoles {
		t.Errorf("with both kidneys: %+v", b.Reference)
	}
}

func TestDicomAnalysisKeepsResults(t *testing.T) {
	s := trunkServer(t)
	ask := func(more string) *dicomSpineAnswer {
		return anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`+more)
	}
	kept := func() int {
		dicomAnalyses.mu.Lock()
		defer dicomAnalyses.mu.Unlock()
		return len(dicomAnalyses.kept)
	}
	ask("")
	// A kept result takes no place, and other options are another result.
	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	ask("")
	free()
	if ask(`,"options":{"maxOffsetMm":9}`); kept() != 2 {
		t.Errorf("%d results kept", kept())
	}
	// It goes with the series.
	dicomVolumes.forget(string(newVolumeRef(t, s, trunkBefore)))
	if kept() != 0 {
		t.Errorf("%d results left of a deleted series", kept())
	}

	c := &dicomAnalysisCache{}
	for i := range dicomMaxAnalyses + 1 {
		c.keep(dicomAnalysisName{kind: fmt.Sprint(i)}, i)
		c.find(dicomAnalysisName{kind: "0"})
	}
	if c.find(dicomAnalysisName{kind: "0"}) == nil || c.find(dicomAnalysisName{kind: "1"}) != nil || len(c.kept) != dicomMaxAnalyses {
		t.Errorf("the result used last must stay: %d", len(c.kept))
	}
}

// newVolumeRef is the start of the keys a series is stored under.
func newVolumeRef(t *testing.T, s *Server, key string) []byte {
	t.Helper()
	d, err := s.openDicomSeries(context.Background(), "docs", key)
	if err != nil {
		t.Fatal(err)
	}
	return d.reader.ref.key("")
}

// The body of the phantom of the organs has no vertebrae: all three refuse it.
func TestDicomAnalysisOfAnotherBody(t *testing.T) {
	s := dicomTestServer(t)
	revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{})
	for _, path := range []string{"spine", "aorta"} {
		body := anaRefused(t, anaCall(t, s, path, `"key":"`+serKey+`"`), http.StatusUnprocessableEntity, "")
		if body["reason"] == nil || body["message"] != body["error"] {
			t.Errorf("%s: %v", path, body)
		}
	}
}
