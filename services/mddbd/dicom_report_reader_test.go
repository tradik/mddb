package main

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/phantom"
	"mddb/internal/segmenter"
	"mddb/internal/stats"
)

// What a reader of the text of a report stumbles over.

// linesOf are the lines of a text with a part of it.
func linesOf(text, part string) (out []string) {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, part) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// camelCase finds the name of a field.
var camelCase = regexp.MustCompile(`\b[a-z]+[0-9]*[A-Z][A-Za-z0-9]*\b`)

// checkWords holds the words of a text against its glossary, both ways.
func checkWords(t *testing.T, r *dicomReport) {
	t.Helper()
	text := r.text()
	body, glossary, found := strings.Cut(text, "\nGlossary.")
	if !found {
		t.Fatal(text)
	}
	glossary, _, _ = strings.Cut(glossary, "\nLimits:")
	for line := range strings.SplitSeq(body, "\n") {
		if name := camelCase.FindString(line); name != "" && !strings.Contains(line, "key") && !strings.Contains(line, "reasons") {
			t.Errorf("the name of a field in %q", line)
		}
	}
	r.eachMeasures(func(list []dicomReportMeasure) {
		for i := range list {
			if words := dicomReportLabels[list[i].Name]; words == "" || strings.Contains(body, words+":") && !strings.Contains(glossary, "  "+words+" ["+list[i].Name+"]: ") {
				t.Errorf("%s, %q is not in the glossary", list[i].Name, words)
			}
		}
	})
	for _, line := range linesOf(glossary, "]: ") {
		if words, _, _ := strings.Cut(line, " ["); !strings.Contains(body, words) {
			t.Errorf("the text does not use %q", line)
		}
	}
}

func TestReportWordsAreThoseOfTheGlossary(t *testing.T) {
	s, _, _ := expServer(t)
	checkWords(t, repOf(t, s, ""))
	trunk := trunkServer(t)
	for _, kind := range []string{"spine", "aorta", "body"} {
		anaCall(t, trunk, kind, `"key":"`+trunkBefore+`"`)
		anaCall(t, trunk, kind, `"key":"`+trunkAfter+`"`)
	}
	checkWords(t, mskDecode[*dicomReport](t, owuiCall(trunk, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72", nil, nil), http.StatusOK))
	seen := map[string]string{}
	for name := range dicomReportCatalog {
		words := dicomReportLabels[name]
		if words == "" || seen[words] != "" {
			t.Errorf("%s has the words %q, like %s", name, words, seen[words])
		}
		seen[words] = name
	}
	for source, words := range dicomErrorLabels {
		if dicomErrorMeanings[source] == "" || seen[words] != "" {
			t.Errorf("the source %s, %q", source, words)
		}
	}
}

// Two kidneys whose outlines were stored without errors still have the error of
// their difference, and a value without one has no sign for it.
func TestReportErrorOfTwoKidneys(t *testing.T) {
	s, _ := dscServer(t)
	revStore(t, s, regLater, revSecond, phantom.Plain(), -90, [3]float64{})
	phaOrgan(t, s, regLater, phantom.RightKidney)
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {revSecond}})
	docs, err := s.dicomDocsByMeta("docs", dicomKindMask, map[string][]string{metaParent: {regLater}})
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		delete(doc.Meta, dicomMetaVolumeError)
		delete(doc.Meta, dicomMetaMeanHuError)
		addTestDoc(t, s, "docs", doc.Key, doc.Lang, string(doc.ContentMD), doc.Meta)
	}
	r := repOf(t, s, "")
	if len(r.KidneyAsymmetry) != 3 {
		t.Fatalf("%+v", r.KidneyAsymmetry)
	}
	for _, m := range r.KidneyAsymmetry {
		if m.Uncertainty == nil || !(m.Uncertainty.PlusMinus > 0) || len(m.Uncertainty.Basis) != 2 {
			t.Errorf("%s: %+v", m.Name, m.Uncertainty)
		}
	}
	if line := linesOf(r.text(), "difference of the volumes: "); len(line) != 1 || !strings.Contains(line[0], " ml +/- ") || strings.Contains(r.text(), "-0\n") {
		t.Errorf("%q", line)
	}
	for text, u := range map[string]*stats.Uncertainty{"3 ml": nil, "3 ml ": stats.Combine(2)} {
		if got := amount(3, "ml", u); got != strings.TrimSpace(text) {
			t.Errorf("%q", got)
		}
	}
	none := &dicomReport{Organs: []dicomReportOrgan{
		{Organ: "left kidney", Measures: []dicomReportMeasure{newMeasure("meanHu", 30, nil)}}, {Organ: "right kidney", Measures: []dicomReportMeasure{newMeasure("meanHu", 31, nil)}},
	}}
	if none.compareKidneys(); none.KidneyAsymmetry[0].Uncertainty != nil {
		t.Errorf("%+v", none.KidneyAsymmetry)
	}
}

func TestReportBodyHasTheVolumes(t *testing.T) {
	b := &bodycomp.Body{}
	b.Totals.BodyMl, b.Totals.VisceralFatMl = measured.New(12000, 0, measured.Even("a", 100)), measured.New(900, 0, measured.Even("a", 30))
	w := &reportText{}
	w.section("Body", reportBody(b))
	allOf(t, "the summary", w.String(), "volume of the trunk: 12000 ml +/- 100", "volume of fat inside the abdomen: 900 ml +/- 30", "volume of fat under the skin: 0 ml")
}

// zonedAorta is widest in the chest, and wide above the renal arteries too.
func zonedAorta() *aorta.Aorta {
	u := *stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 1})
	a := &aorta.Aorta{ZonesCertain: true, Stations: []aorta.Station{{Zone: aorta.ZoneThoracic, Level: "T12"}, {Zone: aorta.ZoneAboveRenal}}}
	a.Summary = aorta.Summary{MaxMm: 40, MaxUncertainty: u, Zones: []aorta.ZoneSummary{
		{Zone: aorta.ZoneThoracic, MaxMm: 40, Uncertainty: u}, {Zone: aorta.ZoneAboveRenal, MaxMm: 34, Uncertainty: u, MaxStation: 1},
	}}
	return a
}

func TestReportSaysTheLargestDiameterOnce(t *testing.T) {
	at := newReportDate(revSecond, revSecond)
	aortaAtDate(zonedAorta(), &at)
	w := &reportText{}
	w.historyDate(&at, true)
	w.section("Aorta", reportAorta(zonedAorta()))
	if got := linesOf(w.String(), "40 mm"); len(got) != 2 || !strings.HasPrefix(got[1], "largest diameter of the aorta, in the thoracic part at T12: 40 mm +/- 1") {
		t.Errorf("%q", got)
	}
	if got := linesOf(w.String(), "34 mm"); len(got) != 2 || got[0] != "abdominal aorta above the renal arteries, largest diameter of the part: 34 mm +/- 1" {
		t.Errorf("%q", got)
	}
	// Another part of the same width is another fact.
	list := []dicomReportMeasure{{Name: dicomAortaMax, At: "abdominal part", Value: 40}}
	if sameAsLargest(list, &dicomReportMeasure{Name: dicomAortaPartMax, At: dicomZoneLabels[aorta.ZoneThoracic], Value: 40}) ||
		sameAsLargest(list, &dicomReportMeasure{Name: dicomAortaPartMax, At: "elsewhere", Value: 40}) {
		t.Error("two places are one")
	}
}

func TestReportIndexOfEachPartOfTheAorta(t *testing.T) {
	facts := []dicomFactEntry{
		{Source: dicomSourceClinician, dicomFactRecord: dicomFactRecord{dicomFactValue: dicomFactValue{Fact: dicomMetaPatientHeight, Value: new(2.0), Date: revSecond}}},
		{Source: dicomSourceClinician, dicomFactRecord: dicomFactRecord{dicomFactValue: dicomFactValue{Fact: dicomMetaPatientWeight, Value: new(72.0), Date: revSecond}}},
	}
	values, _ := personAt(facts, "", revSecond).derive(measuredIn(reportAorta(zonedAorta())))
	w := &reportText{}
	w.patient(&dicomReportPatient{Derived: values})
	allOf(t, "the indexes", w.String(),
		"thoracic part at T12, diameter of the aorta over body surface area: 20 mm/m2 +/- 0.5", "abdominal aorta above the renal arteries, diameter of the aorta over body surface area: 17 mm/m2",
		"thoracic part at T12, diameter of the aorta over height: 20 mm/m", "abdominal aorta above the renal arteries, diameter of the aorta over height: 17 mm/m")
	if n := len(linesOf(w.String(), "over height")); n != 2 {
		t.Errorf("%d lines", n)
	}
}

func TestReportCountsInWords(t *testing.T) {
	for n, want := range map[int]string{0: "there are 0.", 1: "there is 1.", 2: "there are 2."} {
		if got := fewDates(n); !strings.HasSuffix(got, "at least 3 dates; "+want) {
			t.Errorf("%q", got)
		}
	}
	if counted(1, "day") != "1 day" || counted(2, "more trend") != "2 more trends" {
		t.Error("counted")
	}
	if u := stats.Combine(1); 1/u.PlusMinus < 0 {
		t.Error("a negative zero")
	}
}

// A quantity that cannot be below 0 says so when its error does.
func TestReportSaysTheUpperEndOfAnError(t *testing.T) {
	of := func(plusMinus float64) *stats.Uncertainty {
		return stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: plusMinus})
	}
	skewed := of(1)
	skewed.Interval = &stats.Interval{Low: -1, High: 7}
	for want, m := range map[string]dicomReportMeasure{
		"up to 3.4 mm (voxel size 3.4)":        newMeasure("rimUpperMm", 0, of(3.4)),
		"2 mm (up to 5.4 mm) (voxel size 3.4)": newMeasure("rimUpperMm", 2, of(3.4)),
		"2 mm (up to 7 mm) (voxel size 1)":     newMeasure("rimUpperMm", 2, skewed),
		"3.4 mm +/- 3.4 (voxel size 3.4)":      newMeasure("rimUpperMm", 3.4, of(3.4)),
		"5 mm +/- 3.4 (voxel size 3.4)":        newMeasure("rimUpperMm", 5, of(3.4)),
		"0 mm +/- 3.4 (voxel size 3.4)":        newMeasure("offsetForwardMm", 0, of(3.4)),
		"0 HU +/- 3.4 (voxel size 3.4)":        newMeasure("meanHu", 0, of(3.4)),
		"0 degrees +/- 3.4 (voxel size 3.4)":   newMeasure("curveSagittalDegrees", 0, of(3.4)),
		"0 ml +/- 3.4 (voxel size 3.4)":        newMeasure("volumeDifferenceMl", 0, of(3.4)),
		"0 mm":                                 newMeasure("rimUpperMm", 0, of(0)),
		"0 mm ":                                newMeasure("rimUpperMm", 0, nil),
	} {
		if got := m.amount(m.Uncertainty); got != strings.TrimSpace(want) {
			t.Errorf("%q, not %q", got, want)
		}
	}
	if got := plainMeasure("rimUpperMm", 0, of(3.4)); got != "up to 3.4 mm" {
		t.Errorf("%q", got)
	}
	r := &dicomReport{Organs: []dicomReportOrgan{{Organ: "liver", Measures: []dicomReportMeasure{newMeasure("surfaceMm2", 0, of(3))}}}}
	r.explainTerms()
	checkWords(t, r)
	allOf(t, "the text", r.text(), "area of the surface: up to 3 mm2", "up to [uncertainty]: The error of the value reaches below 0", "area of the surface [surfaceMm2]: Area of the surface. In mm2.")
	if m := r.Organs[0].Measures[0]; m.Value != 0 || m.Uncertainty.PlusMinus != 3 {
		t.Errorf("%+v", m)
	}
}

// Every measure of the catalogue writes a value below 0, and one whose error reaches
// there, in the form its sign asks for.
func TestReportNeverSaysUpToForASignedMeasure(t *testing.T) {
	three := stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 3})
	if got := plainMeasure("iliopsoasAreaDifferenceCm2", -2.8, three); got != "-2.8 cm2 +/- 3" {
		t.Errorf("%q", got)
	}
	canBeNegative := regexp.MustCompile(`(?i)\bless (the|that)\b|difference|below 0 it|angle|tail to`)
	spreads := []string{"noiseSdHu", "sdHu", "robustSdHu", "iqrHu", "partSpreadHu"}
	for name, kind := range dicomReportCatalog {
		spread := slices.Contains(spreads, name)
		if want := !spread && (kind.unit == "HU" || kind.unit == "degrees" || canBeNegative.MatchString(kind.meaning)); want && !kind.signed || spread && kind.signed {
			t.Errorf("%s, signed %v: %s", name, kind.signed, kind.meaning)
		}
		if m := newMeasure(name, 1, nil); m.Signed != kind.signed {
			t.Errorf("%+v", m)
		}
		unit := strings.TrimRight(" "+kind.unit, " ")
		reaches := "1" + unit + " (up to 4" + unit + ")"
		if kind.signed {
			reaches = "1" + unit + " +/- 3"
		}
		for value, want := range map[float64]string{-2: "-2" + unit + " +/- 3", -5: "-5" + unit + " +/- 3", 1: reaches} {
			if got := plainMeasure(name, value, three); got != want {
				t.Errorf("%s: %q, not %q", name, got, want)
			}
		}
	}
}

// The state of the place of a focus and its diameter are two lines.
func TestReportKeepsTheStateApartFromTheDiameter(t *testing.T) {
	text := repOf(t, func() *Server { s, _, _ := expServer(t); return s }(), "").text()
	states := strings.Count(text, "at this date: ") - strings.Count(text, "at this date: found")
	if missing := linesOf(text, "longest diameter: not measured"); states == 0 || len(missing) != states {
		t.Errorf("%d dates without a focus, %d without a diameter", states, len(missing))
	}
	for _, line := range linesOf(text, "longest diameter: ") {
		if !regexp.MustCompile(`: (not measured|.*[0-9].* mm.*)$`).MatchString(line) {
			t.Errorf("%q", line)
		}
	}
}

// What is stated about the patient stands in the report without being asked for, and
// so does what is missing.
func TestReportHasThePatient(t *testing.T) {
	without, _, _ := expServer(t)
	r := repOf(t, without, "")
	allOf(t, "without facts", r.text(), "\nPatient\n", "  not calculated, because a fact is missing:\n",
		"without the height: body mass index, body surface area, volume over body surface area", "without the weight: body mass index, body surface area, ")
	noneOf(t, "without facts", r.text(), dicomLimitNoFact)
	if len(r.Patient.Missing) == 0 || !slices.ContainsFunc(r.Limits, func(l string) bool { return strings.HasPrefix(l, dicomLimitNoFact) }) {
		t.Errorf("%+v, %q", r.Patient, r.Limits)
	}
	s := trunkServer(t)
	for _, kind := range []string{"spine", "aorta", "body"} {
		anaCall(t, s, kind, `"key":"`+trunkAfter+`"`)
	}
	// Without identification the weight is rounded, and so is what comes from it.
	for more, sizes := range map[string][3]string{
		"":                 {"Weight: 92.5 kg", "body mass index: 28.5 kg/m2", "body surface area: 2.15 m2"},
		"&deidentify=true": {"Weight: 95 kg", "body mass index: 29 kg/m2", "body surface area: 2.2 m2"},
	} {
		r := mskDecode[*dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72"+more, nil, nil), http.StatusOK)
		allOf(t, "with facts"+more, r.text(), "\nPatient\n", "Height: 1.8 m", sizes[0], sizes[1], sizes[2],
			"area of the muscles over the square of the height: ", "diameter of the aorta over body surface area: ")
	}
	w := &reportText{}
	if w.patient(&dicomReportPatient{}); w.String() != "" {
		t.Errorf("%q", w.String())
	}
}

// Every measurement of a line about a vertebra has its unit.
func TestReportSpineHasUnits(t *testing.T) {
	s := trunkServer(t)
	anaCall(t, s, "spine", `"key":"`+trunkAfter+`"`)
	r := mskDecode[*dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/72", nil, nil), http.StatusOK)
	rows := linesOf(r.text(), "height in front: ")
	if len(rows) == 0 {
		t.Fatal(r.text())
	}
	for _, row := range rows {
		for part := range strings.SplitSeq(row, "; ") {
			if !regexp.MustCompile(` (mm|HU|degrees|ml)\b`).MatchString(part) {
				t.Errorf("%q", part)
			}
		}
	}
	allOf(t, "the glossary", r.text(), "height in front [vertebraHeightFrontMm]: Height of a vertebral body near its front edge. In mm.", "[vertebraDensityHu]: Mean density inside a vertebral body, away from its hard shell. In HU.")
}

// A name a user gave to an outline may say who the patient is.
func TestReportHasNoNamesOfOutlines(t *testing.T) {
	s, _, _ := expServer(t)
	docs, err := s.dicomDocsByMeta("docs", dicomKindMask, nil)
	if err != nil || len(docs) == 0 {
		t.Fatal(err)
	}
	for _, doc := range docs {
		doc.Meta[dicomMetaOrgan] = []string{dicomOrganOf("", &dicomMaskInfo{Label: strings.Join(doc.Meta[dicomMetaLabel], "")})}
		doc.Meta[dicomMetaLocated] = []string{dicomLocatedAutomatically}
		doc.Meta[dicomMetaLabel] = []string{"Name of Somebody"}
		addTestDoc(t, s, "docs", doc.Key, doc.Lang, string(doc.ContentMD), doc.Meta)
	}
	for _, more := range []string{"", "&deidentify=true"} {
		r := repOf(t, s, more)
		noneOf(t, "the report"+more, r.text()+hisJSON(r), "Somebody")
		for _, list := range r.Findings.lists() {
			for i := range *list {
				if (*list)[i].Organ == "" {
					t.Errorf("no organ: %+v", (*list)[i])
				}
			}
		}
	}
}

// Whose outline was used is said in words, and the name of another one stands in
// quotes behind that. A de-identified report has no such name.
func TestReportSaysWhoseOutlineItUsed(t *testing.T) {
	made := dicomReportOrgan{
		Organ: "right kidney", Method: dicomMaskOfSegmenter, Source: dicomSourceSegmenter, Model: &segmenter.Model{ID: "organs", Version: "2"},
		OtherOutlines: []dicomOutline{
			{MaskKey: "dicom/1/2/masks/x", Label: "Name of Somebody", Source: dicomSourceSeeds, ReviewStatus: dicomReviewCandidate, CurrentSince: "2024-01-01T10:00:00Z"},
			{MaskKey: "dicom/1/2/masks/y", Source: dicomSourceImported, ReviewStatus: dicomReviewRejected},
		},
	}
	r := &dicomReport{Organs: []dicomReportOrgan{made}}
	allOf(t, "the report", r.text(), "\nOrgan: right kidney\n", "  outline: outlined by a segmentation model, organs 2\n",
		`  another outline, not used: grown from given voxels (outline "Name of Somebody"), not checked`, "  another outline, not used: imported outline, rejected by a clinician\n")
	hidden := r.deidentified(nil)
	noneOf(t, "the de-identified report", hidden.text()+hisJSON(hidden), "Somebody", "masks/", "2024-01-01")
	allOf(t, "the de-identified report", hidden.text(), "  another outline, not used: grown from given voxels, not checked\n")
	allOf(t, "a report without a source", (&dicomReport{Organs: []dicomReportOrgan{{Organ: "liver", Method: dicomMaskGrown}}}).text(), "  outline: grown from a marked place\n")
}

// Who decided about a place in an analysis is a name as well.
func TestReportHasNoNamesOfDeciders(t *testing.T) {
	r := &dicomReport{Spine: &dicomReportSection{Decisions: []dicomMarkDecision{{DecidedBy: "Somebody"}}}}
	noneOf(t, "the de-identified report", hisJSON(r.deidentified(nil)), "Somebody")
}
