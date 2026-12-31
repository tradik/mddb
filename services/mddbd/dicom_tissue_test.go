package main

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"mddb/internal/appendix"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
	"mddb/internal/entheses"
	"mddb/internal/wall"
)

const trunkBoth = `"beforeKey":"` + trunkBefore + `","afterKey":"` + trunkAfter + `"`

// The drawn trunk has no bowel and no pelvis, so nothing can be judged in it, and the
// answers say so.
func TestDicomTissueOfTheDrawnTrunk(t *testing.T) {
	s := trunkServer(t)
	a := anaAsk[dicomAppendixAnswer](t, s, "appendix", `"key":"`+trunkAfter+`"`)
	if a.Appendix.Status != appendix.StatusNotAssessable || len(a.Appendix.Reasons) == 0 || !a.BowelUsed || !a.SpineUsed || a.StudyDate != "2025-01-09" || a.Disclaimer != dicomAnalysisDisclaimer {
		t.Errorf("%+v", a)
	}
	e := anaAsk[dicomEnthesesAnswer](t, s, "entheses", `"key":"`+trunkAfter+`"`)
	if e.Entheses.Status != entheses.StatusNotAssessable || len(e.Entheses.Reasons) == 0 || e.VesselsUsed || e.Disclaimer != dicomAnalysisDisclaimer {
		t.Errorf("%+v", e)
	}
	c := anaAsk[dicomAppendixComparison](t, s, "appendix/compare", trunkBoth)
	if c.Comparison.Status != appendix.StatusNeither || c.BeforeDate != "2024-01-10" || c.Comparison.LengthMm != nil {
		t.Errorf("%+v", c)
	}
	onlyStored(t, func() {
		if again := anaAsk[dicomAppendixComparison](t, s, "appendix/compare", trunkBoth); !reflect.DeepEqual(again, c) {
			t.Error("a comparison of stored results differs from the first one")
		}
	})
	if c := anaAsk[dicomEnthesesComparison](t, s, "entheses/compare", trunkBoth); len(c.Comparison.Foci) != 0 || len(c.Comparison.Limits) == 0 {
		t.Errorf("%+v", c)
	}
}

// The appendix takes the bowel, and the attachments the vessels that were followed.
func TestDicomTissueUsesWhatIsKnown(t *testing.T) {
	s := trunkServer(t)
	defer fullResults(t, 0)()
	analyseAppendix = func(_ context.Context, in appendix.Input, o appendix.Options) (*appendix.Appendix, error) {
		if in.Bowel == nil || in.Spine == nil || o.MaxBytes <= 0 {
			t.Errorf("%+v %+v", in, o)
		}
		return fullAppendix(true), nil
	}
	anaAsk[dicomAppendixAnswer](t, s, "appendix", `"key":"`+trunkAfter+`"`)
	anaAsk[dicomVesselsAnswer](t, s, "vessels", `"key":"`+trunkAfter+`"`)
	stations := 0
	for _, system := range fullVessels(true).Systems {
		for i := range system.Segments {
			stations += len(system.Segments[i].Stations)
		}
	}
	analyseEntheses = func(_ context.Context, in entheses.Input, o entheses.Options) (*entheses.Entheses, error) {
		if len(in.Vessels) != stations || stations == 0 || o.MaxBytes <= 0 {
			t.Errorf("%d vessels, want %d", len(in.Vessels), stations)
		}
		return fullEntheses(true), nil
	}
	if e := anaAsk[dicomEnthesesAnswer](t, s, "entheses", `"key":"`+trunkAfter+`"`); !e.VesselsUsed {
		t.Error("the vessels were not used")
	}
}

func TestDicomTissueRefusals(t *testing.T) {
	s := trunkServer(t)
	none := fullTissue(0)
	defer none()
	for _, path := range []string{"appendix", "entheses"} {
		anaRefused(t, anaCall(t, s, path, `"key":"dicom/none/1"`), http.StatusNotFound, "")
		anaRefused(t, anaCall(t, s, path+"/compare", `"beforeKey":"dicom/none/1","afterKey":"`+trunkAfter+`"`), http.StatusNotFound, "")
		anaRefused(t, anaCall(t, s, path+"/compare", `"beforeKey":"`+trunkAfter+`","afterKey":"`+trunkBefore+`"`), http.StatusBadRequest, "")
	}
	none()
	for path, options := range map[string]string{"appendix": `{"denseHu":-1}`, "entheses": `{"factor":-1}`} {
		body := anaRefused(t, anaCall(t, s, path, `"key":"`+trunkBefore+`","options":`+options), http.StatusBadRequest, "")
		if text := body["error"].(string); strings.Contains(text, path+": ") || strings.Contains(text, "invalid options") {
			t.Errorf("%s: %s", path, text)
		}
	}
	// Averaged voxels would hide what is looked for, so there is no smaller volume.
	large := trunk.RefuseSize(2<<30, 1<<30)
	analyseAppendix = func(context.Context, appendix.Input, appendix.Options) (*appendix.Appendix, error) { return nil, large }
	analyseEntheses = func(context.Context, entheses.Input, entheses.Options) (*entheses.Entheses, error) { return nil, large }
	for _, path := range []string{"appendix", "entheses"} {
		anaRefused(t, anaCall(t, s, path, `"key":"`+trunkBefore+`","options":{"factor":3}`), http.StatusRequestEntityTooLarge, "tooLarge")
	}
}

// Without a bowel the appendix has no caecum to start at; a measurement that broke off
// ends the request.
func TestDicomAppendixAndWhatComesBefore(t *testing.T) {
	s := trunkServer(t)
	defer fullResults(t, 0)()
	analyseBowel = func(context.Context, bowel.Input, bowel.Options) (*bowel.Bowel, error) {
		return nil, &trunk.Refusal{Reason: "notAbdomen", Message: "no abdomen"}
	}
	if a := anaAsk[dicomAppendixAnswer](t, s, "appendix", `"key":"`+trunkBefore+`"`); a.BowelUsed {
		t.Error("a bowel that was refused is used")
	}
	analyseWall = func(context.Context, wall.Series, wall.Options) (*wall.Wall, error) { return nil, context.Canceled }
	if rec := anaCall(t, s, "appendix", `"key":"`+trunkAfter+`"`); rec.Code == http.StatusOK {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestReportHasTheAppendixAndTheAttachments(t *testing.T) {
	s := trunkServer(t)
	defer fullResults(t, drawnTrunk{fat: 15}.series().header.Cols)()
	get := func(more string) string {
		t.Helper()
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72&measureMissing=true"+more, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	text := get("&format=text")
	wants(t, text, "\nAppendix\n", "\nTendon attachments\n", "A tube at the caecum was followed.", "There is little fat.", "Not assessed: inflammation.",
		"It runs down into the pelvis.", "One pocket of fluid lies near it.", "1 of 2 checks were passed. That is the confidence of the algorithm and no probability.",
		"dense object, possibly an appendicolith: It is dense; it is compact.", "Limit: The appendix is not called healthy.",
		"Not assessed, left ischial tuberosity: the scan does not show the whole site.", "Not assessed: tears and inflammation of tendons.",
		"Focus 2, pubic symphysis: small round focus that may be a vein stone. It is not among the places to review.",
		"Limit: A list without foci does not mean that the tendons are healthy.", "The iliopsoas muscles were measured between the femoral heads and the iliac spines.")
	for _, name := range []string{"possibleAppendicolith", "possibleTendonCalcification", "greaterTrochanter", "appendixDiameterMm: "} {
		if strings.Contains(text[:strings.Index(text, "Glossary.")], name) {
			t.Errorf("%q is in the text", name)
		}
	}
	if strings.Count(text[:strings.Index(text, "Glossary.")], "There is little fat.") > 2 { // the study and its date
		t.Error("a reason is repeated as a warning")
	}
}

// What a clinician decided about a place of the two analyses is read in the report.
func TestReportReadsDecisionsAboutTheAppendixAndTheAttachments(t *testing.T) {
	s := trunkServer(t)
	defer fullResults(t, drawnTrunk{fat: 15}.series().header.Cols)()
	report := func() dicomReport {
		t.Helper()
		return mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72&measureMissing=true&deidentify=false", nil, nil), http.StatusOK)
	}
	report() // makes the results
	d, err := s.openDicomSeries(t.Context(), "docs", trunkAfter)
	if err != nil {
		t.Fatal(err)
	}
	place := func(kind string) dicomMarkPlace {
		result, _ := s.latestAnalysis("docs", d, kind)
		return dicomMarkPlaces[kind](result)[0]
	}
	key := decide(t, s, trunkAfter, dicomAnalysisAppendix, place(dicomAnalysisAppendix), "confirmed")
	decide(t, s, trunkAfter, dicomAnalysisEntheses, place(dicomAnalysisEntheses), "rejected")

	r := report()
	if got := r.Appendix.Decisions; len(got) != 1 || got[0].Status != "confirmed" || got[0].DecisionKey != key || !strings.Contains(got[0].Place, "appendicolith") {
		t.Errorf("appendix: %+v", got)
	}
	if got := r.Entheses.Decisions; len(got) != 1 || got[0].Status != "rejected" || !strings.Contains(got[0].Place, "greater trochanter") {
		t.Errorf("entheses: %+v", got)
	}
	wants(t, strings.Join(r.Appendix.Notes, "\n"), "Confirmed by a clinician on ")
	wants(t, strings.Join(r.Entheses.Notes, "\n"), "Rejected by a clinician on ")
}

func TestAppendixOverTime(t *testing.T) {
	c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	appendixBetween(fullAppendix(false), fullAppendix(true), &c)
	flagged := map[string]bool{}
	for _, d := range c.Differences {
		flagged[d.Name] = d.Flagged
	}
	if len(flagged) != 4 || !flagged["appendixDiameterMm"] || flagged["appendixLengthMm"] {
		t.Errorf("%v", flagged)
	}
	none := &appendix.Appendix{Status: appendix.StatusNotAssessable, Statement: "The scan does not allow an answer."}
	c = newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	appendixBetween(none, fullAppendix(true), &c)
	wants(t, strings.Join(c.Limits, "\n"), "found at the later of the two dates only")
	d := dicomReportDate{}
	appendixAtDate(fullAppendix(true), &d)
	if m := measureAt(&d, "appendixDenseLongestMm", "dense object 1"); m.Value != 5 || len(d.ToReview) != 2 || !strings.HasPrefix(d.Limits[0], "A tube") {
		t.Errorf("%+v", d)
	}
	section := reportAppendix(none)
	if len(section.Measures) != 0 || section.Notes[0] != none.Statement {
		t.Errorf("%+v", section)
	}
	unclear := fullAppendix(true)
	unclear.Position = appendix.Position{Reason: "it turns"}
	wants(t, strings.Join(reportAppendix(unclear).Notes, "\n"), "Its position is not given: it turns.")
	if names, reason := appendixTrends(nil); names != nil || reason == "" {
		t.Error("a trend of the appendix")
	}
}

func TestEnthesesOverTime(t *testing.T) {
	c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	enthesesBetween(fullEntheses(false), fullEntheses(true), &c)
	flagged := map[string]bool{}
	for _, d := range c.Differences {
		flagged[d.Name+" "+d.At] = d.Flagged
	}
	if !flagged["enthesisLongestMm right greater trochanter, focus 1"] || !flagged["iliopsoasAreaCm2 right"] || flagged["iliopsoasAreaCm2 left"] {
		t.Errorf("%v", flagged)
	}
	wants(t, strings.Join(c.Limits, "\n"), "Left iliac crest", "found at the earlier of the two dates only", "Left ischial tuberosity: a focus is not compared")
	d := dicomReportDate{}
	enthesesAtDate(fullEntheses(true), &d)
	if m := measureAt(&d, "iliopsoasAreaCm2", "right"); m.Value != 20 || len(d.ToReview) != 1 {
		t.Errorf("%+v", d)
	}
	none := &entheses.Entheses{Status: entheses.StatusNotAssessable, Statement: "The sites cannot be judged."}
	if section := reportEntheses(none); len(section.Measures) != 0 || section.Notes[0] != none.Statement {
		t.Errorf("%+v", section)
	}
	side := fullEntheses(true)
	side.Iliopsoas.Left = entheses.Muscle{Reason: "it touches the bowel"}
	wants(t, strings.Join(reportEntheses(side).Notes, "\n"), "Not measured, left iliopsoas: it touches the bowel.")
	if names, _ := enthesesTrends(nil); !reflect.DeepEqual(names, []string{"iliopsoasAreaCm2"}) {
		t.Errorf("%v", names)
	}
}

func TestBriefOfTissue(t *testing.T) {
	if b := newDicomAppendixBrief(&appendix.Appendix{}); len(b.Measures) != 0 || len(b.PlacesToReview) != 0 || b.FatRaised != nil {
		t.Errorf("%+v", b)
	}
	b := newDicomEnthesesBrief(fullEntheses(true))
	if b.OtherFoci[entheses.KindPhlebolith] != 1 || b.SitesAssessed != 3 || len(b.SitesNotAssessed) != 1 || len(b.Iliopsoas.Measures) != 6 {
		t.Errorf("%+v", b)
	}
}

// Version 1 listed parts of the bone as foci. Such a result is not shown, and the next
// request measures again.
func TestEnthesesOfAnOlderVersionAreNotServed(t *testing.T) {
	s := trunkServer(t)
	made := 0
	defer fullResults(t, 0)()
	analyseEntheses = func(context.Context, entheses.Input, entheses.Options) (*entheses.Entheses, error) {
		made++
		return fullEntheses(true), nil
	}
	const key = `"key":"` + trunkAfter + `"`
	anaAsk[dicomEnthesesAnswer](t, s, "entheses", key)
	doc := savedDoc(t, s, trunkAfter, dicomAnalysisEntheses)
	doc.Meta = maps.Clone(doc.Meta)
	doc.Meta[dicomMetaAnalysisVersion] = []string{"1"}
	addTestDoc(t, s, "docs", doc.Key, doc.Lang, string(doc.ContentMD), doc.Meta)
	restarted()
	d, err := s.openDicomSeries(t.Context(), "docs", trunkAfter)
	if err != nil {
		t.Fatal(err)
	}
	if result, _ := s.latestAnalysis("docs", d, dicomAnalysisEntheses); result != nil {
		t.Error("a report would show the older result")
	}
	for range 2 { // measured once more, and stored
		anaAsk[dicomEnthesesAnswer](t, s, "entheses", key)
		restarted()
	}
	if made != 2 {
		t.Errorf("measured %d times", made)
	}
}
