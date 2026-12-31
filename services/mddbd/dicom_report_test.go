package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/audit"
	"mddb/internal/phantom"
	"mddb/internal/stats"
)

func repCall(s *Server, more string) *httptest.ResponseRecorder {
	return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study="+expStudy+more, nil, nil)
}

func repOf(t *testing.T, s *Server, more string) *dicomReport {
	t.Helper()
	return mskDecode[*dicomReport](t, repCall(s, more), http.StatusOK)
}

// valueOf finds a measure in a list.
func valueOf(t *testing.T, list []dicomReportMeasure, name string) *dicomReportMeasure {
	t.Helper()
	o := dicomReportOrgan{Measures: list}
	m := o.value(name)
	if m == nil {
		t.Fatalf("no %s in %+v", name, list)
	}
	return m
}

func TestReportHoldsWhatTheReviewSays(t *testing.T) {
	s, _, a := expServer(t)
	stone, other := &a.DenseFoci[0], &a.DenseFoci[1]
	expDecide(t, s, "focus-left-kidney"+centrePlace(stone.Centre), "confirmed")
	expDecide(t, s, "focus-left-kidney"+centrePlace(other.Centre), "rejected")
	r := repOf(t, s, "")
	if r.SchemaVersion != dicomReportSchema || r.Software != "mddbd "+VERSION || r.Deidentified || r.Study.SubjectID != "S1" || r.Study.StudyDate != revSecond ||
		len(r.Series) != 1 || len(r.Organs) != 1 || r.Disclaimer == "" || len(r.Limits) <= len(dicomReportLimits) {
		t.Fatalf("%+v", r)
	}
	if made, err := time.Parse(time.RFC3339, r.GeneratedAt); err != nil || time.Since(made) > time.Hour {
		t.Errorf("generated at %s", r.GeneratedAt)
	}
	organ := &r.Organs[0]
	volume, mean := valueOf(t, organ.Measures, "volumeMl"), valueOf(t, organ.Measures, "meanHu")
	if volume.Value != roundTo(*a.Mask.VolumeMm3/1000, 2) || volume.Uncertainty == nil || volume.Unit != "ml" || mean.Value != a.Density.Mean ||
		mean.Uncertainty.PlusMinus != a.Uncertainty["meanHu"].PlusMinus || organ.SeriesRef != r.Series[0].Ref || organ.MaskKey != a.Mask.Key {
		t.Errorf("%+v", organ)
	}
	if len(r.Findings.Confirmed) != 1 || len(r.Findings.Rejected) != 1 {
		t.Fatalf("%+v", r.Findings)
	}
	f := &r.Findings.Confirmed[0]
	if f.ID != "F1" || f.DecidedAt == "" || !strings.HasSuffix(f.DecisionKey, centrePlace(stone.Centre)) || *f.Confidence != stone.Confidence || !slices.Equal(f.Reasons, stone.Reasons) ||
		valueOf(t, f.Measures, "maxHu").ComparedWith.Value != a.Rules.DenseMinHu || valueOf(t, f.Measures, "zRobust").Value != *stone.Deviation.ZRobust {
		t.Errorf("%+v", f)
	}
	over := f.OverTime
	if len(over.Dates) != 2 || *over.Dates[0].DaysBefore != 181 || over.Dates[0].Classification != "detected" || len(over.Changes) != 1 || over.TrendNote == "" {
		t.Fatalf("%+v", over)
	}
	grown := &over.Changes[0].Differences[0]
	if grown.Name != "maxDiameterMm" || grown.Difference.Value <= 0 || grown.Difference.Uncertainty == nil || grown.Percent.Value <= 0 || grown.Percent.Uncertainty == nil ||
		grown.PerYear.Value <= grown.Difference.Value || grown.PerYear.Uncertainty.PlusMinus <= grown.Difference.Uncertainty.PlusMinus || grown.Beyond == nil {
		t.Errorf("%+v", grown)
	}
	if density := over.Changes[0].Differences[2]; density.Name != "coreHu" || density.Percent != nil {
		t.Errorf("a density changed by a percentage: %+v", density)
	}
	if len(r.References) != 3 || !r.References[2].Insufficient || r.References[2].Set != noveltyContralateral {
		t.Errorf("%+v", r.References)
	}
	// The other focus is new, and nothing was seen earlier only.
	if len(r.Findings.SeenBefore) != 0 || r.Findings.Rejected[0].OverTime.Dates[0].Classification == "detected" {
		t.Errorf("%+v", r.Findings)
	}
}

// The glossary explains each measure, each has a unit from the catalogue, and
// docs/DICOM.md has all of them.
func TestReportMeasuresAreDocumented(t *testing.T) {
	s, _, _ := expServer(t)
	r := repOf(t, s, "")
	explained := map[string]bool{}
	for _, g := range r.Glossary {
		explained[g.Term] = g.Meaning != ""
	}
	r.eachMeasures(func(list []dicomReportMeasure) {
		for _, m := range list {
			if kind, known := dicomReportCatalog[m.Name]; !known || !explained[m.Name] || m.Unit != kind.unit {
				t.Errorf("%+v is not explained", m)
			}
		}
	})
	docs, err := os.ReadFile("../../docs/DICOM.md")
	if err != nil {
		t.Fatal(err)
	}
	for name, kind := range dicomReportCatalog {
		if !strings.Contains(string(docs), "| `"+name+"` | "+kind.meaning+" |") {
			t.Errorf("docs/DICOM.md has no row: | `%s` | %s |", name, kind.meaning)
		}
	}
}

func TestReportWithoutThePatient(t *testing.T) {
	s, _, a := expServer(t)
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	study, _ := s.loadDocByRef("docs", expStudy, dicomDocumentLang)
	study.Meta[dicomMetaBodyPart], study.Meta[dicomMetaPatientSex] = []string{"Kowalska"}, []string{"F"}
	study.Meta[dicomMetaPatientWeight], study.Meta[dicomMetaPatientHeight] = []string{"64"}, []string{"1.71"}
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", study.Meta)
	rec := repCall(s, "&deidentify=true")
	secrets := append(slices.Clone(expSecrets), "2026", "Kowalska", "dicom/")
	noneOf(t, "the report", rec.Body.String(), secrets...)
	r := mskDecode[*dicomReport](t, rec, http.StatusOK)
	if !r.Deidentified || r.GeneratedAt != "" || r.Study.SubjectID != "" || r.Study.PatientSex != "F" || *r.Study.PatientWeightKg != 65 || r.Organs[0].OverTime.Dates[0].When == "" {
		t.Errorf("%+v", r)
	}
	noneOf(t, "the text", repCall(s, "&deidentify=true&format=text").Body.String(), secrets...)
	if got := withoutDates("The study of 2025-01-10 was left out.", revSecond); got != "The study of the time of about 6 months before this scan was left out." {
		t.Error(got)
	}
}

func TestReportAsText(t *testing.T) {
	s, _, a := expServer(t)
	expDecide(t, s, "focus-left-kidney"+centrePlace(a.DenseFoci[0].Centre), "confirmed")
	rec := repCall(s, "&format=text")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	allOf(t, "the text", rec.Body.String(), "Organ: left kidney", "possible stone", "Findings a clinician confirmed: 1", "at this date: found",
		"difference, longest diameter: ", " %", " per year", "larger than the error", "voxel size [voxelSize]: ", "Glossary", dicomReportLimits[0])
	r := repOf(t, s, "")
	first := r.text()
	for range 5 {
		if r.text() != first {
			t.Fatal("the text changes")
		}
	}
	// Every value of the JSON is in the text.
	r.eachMeasures(func(list []dicomReportMeasure) {
		for _, m := range list {
			if !strings.Contains(first, dicomReportLabels[m.Name]+": "+dicomNumber(m.Value)) {
				t.Errorf("%s %g is not in the text", m.Name, m.Value)
			}
		}
	})
}

// repFull is a report with one of everything the scans of a test do not have.
func TestReportTextOfRareParts(t *testing.T) {
	yes := true
	r := &dicomReport{
		Study:           dicomReportStudy{PatientWeightKg: new(64.0), PatientHeightM: new(1.71)},
		NotReviewed:     []dicomReportSkipped{{"spleen", "the mask is out of date"}},
		KidneyAsymmetry: []dicomReportMeasure{newMeasure("volumeRatio", 1.1, nil)},
		Organs: []dicomReportOrgan{{Organ: "liver", Located: true, Confidence: new(0.7), OverTime: dicomReportTime{
			Trends: []dicomReportTrend{{Name: "volumeMl", Unit: "ml/year", Trend: stats.Trend{Points: 3, SlopePerYear: 2, StandardError: 1, CI95: stats.Interval{Low: -1, High: 5}}}},
			Changes: []dicomReportChange{{From: "a", To: "b", Flagged: []string{"meanHu"}, Limits: []string{"why"}, Differences: []dicomReportDifference{
				{Name: "meanHu", Unit: "HU", Difference: dicomReportValue{Value: 3}}, {Name: "volumeMl", Beyond: &yes}, {Name: "coreHu", Beyond: new(false)},
			}}},
		}}},
		References: []dicomReportReference{{Organ: "liver", Set: "reference", ReferenceSize: 9, Insufficient: true, Reason: "small",
			Demographics: &dicomNoveltyDemographics{Filter: noveltyFilterBoth}, ExpectedFalseMarkRate: &dicomFalseMarks{stats.RateOf(1, 100), "cubes"}}},
	}
	r.Findings.Unconfirmed = []dicomReportFinding{{Kind: "unusualRegion", UnlikeSets: []string{"self", "prior"}, Percentiles: []dicomNoveltyPercentile{{"prior", 99, 50}}}}
	allOf(t, "the text", r.text(), "weight: 64 kg", "height: 1.71 m", "Not reviewed: spleen, because the mask is out of date", "left volume over right volume: 1.1\n",
		"confidence of the outline: 0.7", "trend, volume: 2 ml per year, standard error 1, 95 % confidence interval -1 to 5, from 3 dates", "3 HU; the error is not known",
		"0; larger than the error", "0; within the error", "its error: mean density", "9 cubes, too few: small, filter: only the same sex and age band", "expected rate of false marks 0.01",
		"unlike: the same organ, earlier scans", "percentile among cubes of earlier scans: 99, of 50 cubes")
}

func TestReportOfTwoKidneysAndEarlierFoci(t *testing.T) {
	s, _ := dscServer(t)
	if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	// A stone at the first date only.
	revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 3))
	revStore(t, s, regLater, revSecond, phantom.Plain(), -90, [3]float64{})
	phaOrgan(t, s, regLater, phantom.RightKidney)
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {revSecond}})
	r := repOf(t, s, "")
	if len(r.Series) != 1 || len(r.Organs) != 2 || len(r.KidneyAsymmetry) != 3 || r.KidneyAsymmetry[0].Uncertainty == nil {
		t.Fatalf("%+v", r)
	}
	if ratio := valueOf(t, r.KidneyAsymmetry, "volumeRatio"); ratio.Value < 0.9 || ratio.Value > 1.1 {
		t.Errorf("two kidneys of one size: %+v", ratio)
	}
	if gone := r.Findings.SeenBefore; len(gone) != 1 || gone[0].OverTime.Dates[1].Classification != "notRaised" || len(gone[0].OverTime.Changes) != 0 {
		t.Errorf("%+v", gone)
	}
	// Seen from the first date, the second one is not there yet.
	study := expStudy + "-first"
	addTestDoc(t, s, "docs", study, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaStudyDate: {revFirst}})
	doc, _ := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	doc.Meta[metaParent] = []string{study}
	addTestDoc(t, s, "docs", serKey, dicomDocumentLang, doc.ContentMD, doc.Meta)
	early := mskDecode[*dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study="+study, nil, nil), http.StatusOK)
	if o := early.Organs[0].OverTime; len(o.Dates) != 1 || len(o.Changes) != 0 || len(early.Findings.Unconfirmed[0].OverTime.Dates) != 1 {
		t.Errorf("%+v", early)
	}
}

func TestReportTrends(t *testing.T) {
	var over dicomReportTime
	over.init()
	for i, date := range []string{"2023-07-10", "2024-07-10", revSecond, "unknown"} {
		d := newReportDate(date, revSecond)
		d.Measures = []dicomReportMeasure{newMeasure("volumeMl", 100+10*float64(i), nil)}
		over.Dates = append(over.Dates, d)
	}
	over.fitTrends("volumeMl", "meanHu")
	if len(over.Trends) != 1 || over.TrendNote != "" || over.Trends[0].Points != 3 || roundTo(over.Trends[0].SlopePerYear, 0) != 10 || over.Trends[0].Unit != "ml/year" {
		t.Errorf("%+v", over)
	}
	short := newReportChange("2025-07-01", revSecond, revSecond)
	short.add("volumeMl", 5, nil, percentChange(0, 5, nil, nil))
	if d := short.Differences[0]; d.PerYear != nil || d.Percent != nil || d.Beyond != nil {
		t.Errorf("%+v", d)
	}
	a := &dicomReviewAnswer{StudyDate: revFirst, FocusHistory: []dicomFocusHistory{{Dates: []dicomFocusAtDate{{StudyDate: revSecond, Focus: &dicomDenseFocus{}}}}}}
	r := &dicomReport{}
	if r.putSeenBefore(a, &a.FocusHistory[0]); len(r.Findings.SeenBefore) != 0 || a.reportHistory(&a.FocusHistory[0]) != nil {
		t.Error("a focus of a later scan is listed")
	}
}

// Contrast agent, a cut-off organ and parts of another density.
func TestReportNotes(t *testing.T) {
	a := &dicomReviewAnswer{
		Organ: "liver", StudyDate: revSecond, ContrastReason: "it is dense", Caveats: []string{"The study of 2025-01-10 was left out.", "Common."},
		Candidates: []dicomReviewRegion{{Direction: "lower"}},
		Novelty:    &dicomNovelty{Regions: []dicomNoveltyRegion{{Score: 7, FlaggedBy: []string{noveltySelf}, Density: &stats.Density{}, Deviation: &stats.Deviation{}}, {}}},
		LiverDensity: &dicomLiverDensity{dicomLiverValues: dicomLiverValues{ContrastReason: "it shines"},
			Changes: []dicomLiverChange{{FromDate: revFirst, ToDate: revSecond, LiverMinusSpleenDifferenceHu: new(3.0), Limits: []string{"kvp"}}}},
		Changes: []dicomReviewChange{{FromDate: revFirst, ToDate: revSecond}, {FromDate: revSecond, ToDate: "2026-01-01"}},
	}
	r := &dicomReport{}
	r.addOrgan(a, &dicomMaskInfo{Method: dicomMaskGrown, Incomplete: true}, "S1", nil)
	r.addFindings(a, newDicomDecisions(nil))
	notes := strings.Join(r.Organs[0].Notes, "\n")
	allOf(t, "the notes", notes, dicomCaveatGrown, dicomCaveatIncomplete, "Dense foci cannot be told: it is dense.", "it shines", "2025-01-10")
	if over := r.Organs[0].OverTime; !slices.Equal(r.Limits, []string{"Common."}) || len(over.Changes) != 1 || len(over.Changes[0].Differences) != 2 || !slices.Equal(over.Changes[0].Limits, []string{"kvp"}) {
		t.Errorf("%+v", r)
	}
	if got := r.Findings.Unconfirmed; len(got) != 3 || got[1].Kind != "unusualRegion" || len(got[1].Measures) <= len(got[2].Measures) {
		t.Errorf("%+v", got)
	}
	r.compareKidneys()
	if r.KidneyAsymmetry != nil {
		t.Errorf("%+v", r.KidneyAsymmetry)
	}
}

func TestReportRefusals(t *testing.T) {
	s, _, _ := expServer(t)
	refused := func(name string, rec *httptest.ResponseRecorder, status int, text string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), text) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	at := func(query string) *httptest.ResponseRecorder {
		return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?"+query, nil, nil)
	}
	refused("format", repCall(s, "&format=pdf"), 400, "format")
	refused("deidentify", repCall(s, "&deidentify=yes"), 400, "deidentify")
	refused("no study", at("collection=docs&study=x"), 404, "no such study")
	refused("no key", at("collection=docs"), 400, "missing key")
	refused("reference", repCall(s, "&referenceCollection=private"), 403, "")
	addTestDoc(t, s, "docs", "dicom/empty", dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}})
	refused("nothing measured", at("collection=docs&study=dicom/empty"), 409, "nothingMeasured")
	release, err := dicomReports.take(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	refused("busy", repCall(s, ""), 503, "as many reports")
	release()
	// A mask that is out of date is named.
	doc, _ := s.loadDocByRef("docs", regLater+dicomMasksOf+"left-kidney", dicomDocumentLang)
	doc.Key, doc.Meta[dicomMetaLabel], doc.Meta[dicomMetaSeriesDigest] = regLater+dicomMasksOf+"spleen", []string{"Spleen"}, []string{"old"}
	delete(doc.Meta, dicomMetaOrgan)
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, "A mask.", doc.Meta)
	if r := repOf(t, s, "&deidentify=false"); len(r.Organs) != 1 || len(r.NotReviewed) != 1 || r.NotReviewed[0].Organ != "spleen" || r.NotReviewed[0].Reason == "" {
		t.Errorf("%+v", r.NotReviewed)
	}
}

func TestReportIsAudited(t *testing.T) {
	s, _, _ := expServer(t)
	events := auditedDuring(t, s, func() { repOf(t, s, "&deidentify=true") })
	if !slices.ContainsFunc(events, func(e audit.AuditEvent) bool {
		return e.Action == "dicom.report" && e.Actor == "alice" && e.Detail == `{"status":200,"subjectId":"S1"}`
	}) {
		t.Errorf("%+v", events)
	}
}

// The tool leaves out who the patient is unless the server allows it.
func TestReportTool(t *testing.T) {
	s, _, _ := expServer(t)
	study, _ := s.loadDocByRef("docs", expStudy, dicomDocumentLang)
	study.Meta[dicomMetaPatientSex] = []string{"F"}
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", study.Meta)
	tools := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRW}
	call := func(args map[string]any) string {
		args["collection"], args["study"] = "docs", expStudy
		text, err := tools.toolDicomReport(asContext(&JWTClaims{Username: "alice"}), args)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	noneOf(t, "the tool", call(map[string]any{}), "2025", "patientSex", "dicom/")
	noneOf(t, "with dates", call(map[string]any{"deidentify": false}), "patientSex")
	s.Dicom.McpIdentifiers = true
	allOf(t, "allowed", call(map[string]any{"deidentify": false}), `"patientSex":"F"`, revSecond)
}

func TestPercentChange(t *testing.T) {
	five := stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 5})
	if p := percentChange(100, 120, five, five); p.Value != 20 || p.Uncertainty == nil || p.Uncertainty.PlusMinus < 7 || p.Uncertainty.PlusMinus > 9 {
		t.Errorf("%+v", p)
	}
	if p := percentChange(100, 120, nil, five); p.Uncertainty != nil {
		t.Errorf("%+v", p)
	}
}
