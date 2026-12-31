package main

import (
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/spine"
)

func trunkReport(t *testing.T, s *Server, more string, status int) string {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72"+more, nil, nil)
	if rec.Code != status {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// A report has the analyses that were made, and does not make them.
func TestReportHasTheAnalyses(t *testing.T) {
	s := trunkServer(t)
	trunkReport(t, s, "", http.StatusConflict)
	addTestDoc(t, s, "docs", "dicom/72/0", dicomDocumentLang, "No pixels.", map[string][]string{metaKind: {dicomKindSeries}, metaParent: {"dicom/72"},
		dicomMetaImportState: {dicomImportComplete}, dicomMetaSubjectID: {"S7"}})
	key := `"key":"` + trunkAfter + `"`
	anaAsk[dicomSpineAnswer](t, s, "spine", key+`,"storeMasks":true`)
	r := mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72", nil, nil), http.StatusOK)
	if r.Spine == nil || r.Aorta != nil || r.Body != nil || len(r.Organs) != 0 || len(r.Series) != 1 || r.Series[0].Key != trunkAfter {
		t.Fatalf("%+v", r)
	}
	anaAsk[dicomAortaAnswer](t, s, "aorta", key)
	anaAsk[dicomBodyAnswer](t, s, "body", key)
	text := trunkReport(t, s, "&format=text", http.StatusOK)
	for _, want := range []string{"\nSpine\n", "\nAorta\n", "\nBody\n", "Measured in series1.", "vertebral bodies measured: 7", "L3, height in front: ", "L2/L3, disc space in front: ",
		"To review, L2: ", "largest diameter of the aorta, in the abdominal part", " +/- ", "left common iliac artery, largest diameter of the artery: ", "No calcium score: ", "area of fat under the skin: ",
		"to each side of the level L3, found by the vertebrae", "volume of calcium in the wall [aortaCalciumMm3]: Volume of the calcium"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the text", want)
		}
	}
	for _, more := range []string{"&deidentify=true", "&deidentify=true&format=text"} {
		if text := trunkReport(t, s, more, http.StatusOK); strings.Contains(text, trunkAfter) || strings.Contains(text, "2025-01-09") || !strings.Contains(text, "aortaMaxMm") {
			t.Errorf("%s: %s", more, text)
		}
	}
	// Results of slices that are not those of the series are not shown.
	restarted()
	for _, kind := range trunkAnalyses {
		doc := savedDoc(t, s, trunkAfter, kind)
		doc.Meta = maps.Clone(doc.Meta)
		doc.Meta[dicomMetaSeriesDigest] = []string{"old"}
		addTestDoc(t, s, "docs", doc.Key, doc.Lang, string(doc.ContentMD), doc.Meta)
	}
	trunkReport(t, s, "", http.StatusConflict)
}

// A document that cannot be read is an error of the report, not a series
// without results.
func TestReportOfAnUnreadableSeries(t *testing.T) {
	s := trunkServer(t)
	study, err := s.loadDocByRef("docs", "dicom/72", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	cmpBreakDoc(t, s, trunkAfter, dicomDocumentLang)
	err = s.addAnalyses(t.Context(), "docs", &dicomReport{}, study, nil)
	if !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}

func TestReportSectionsSayWhatIsNotCertain(t *testing.T) {
	has := func(s *dicomReportSection, texts ...string) {
		t.Helper()
		for _, want := range texts {
			if !strings.Contains(strings.Join(s.Notes, "\n"), want) {
				t.Errorf("no %q in %q", want, s.Notes)
			}
		}
	}
	has(reportSpine(&spine.Spine{Warnings: []string{"metal"}}), "names of the vertebrae are not certain", dicomNothingMarked, "Warning: metal")
	has(reportAorta(&aorta.Aorta{PlacesToReview: []aorta.Review{{Reason: "wide", Comparison: new(20.0)}}}), "parts of the aorta are not certain", "compared with 20")
	has(reportAorta(&aorta.Aorta{}), dicomNothingMarked)
	b := &bodycomp.Body{}
	b.Reference.Slab.BodyAreaCm2 = measured.Value{Value: 300, LowerBound: true}
	s := reportBody(b)
	has(s, "Area of the trunk is at least this large", "which is not certain")
	for _, m := range s.Measures {
		if m.Name == "muscleMeanHu" || m.Name == "visceralToSubcutaneous" {
			t.Errorf("%+v was not measured", m)
		}
	}
}
