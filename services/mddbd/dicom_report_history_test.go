package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/spine"
	"mddb/internal/stats"
	"mddb/internal/storage"
)

// threeDates is a server with three scans of a subject. measured has the dates
// all three analyses were made at.
func threeDates(t *testing.T, measured ...string) *Server {
	t.Helper()
	s := trunkServer(t)
	drawnTrunk{fat: 20, bulge: 12, plain: true}.store(t, s, trunkPlain, "2026-01-08", "S7")
	trunkStudy(t, s, trunkPlain, "2026-01-08", "S7", "85")
	for _, key := range measured {
		for _, path := range trunkAnalyses {
			anaAsk[map[string]any](t, s, path, `"key":"`+key+`"`)
		}
	}
	restarted()
	return s
}

// latestReport is that of the last of the dates.
func latestReport(t *testing.T, s *Server, more string) *dicomReport {
	t.Helper()
	return new(mskDecode[dicomReport](t, askReport(s, "dicom/74", more), http.StatusOK))
}

func askReport(s *Server, study, more string) *httptest.ResponseRecorder {
	return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study="+study+more, nil, nil)
}

func measureAt(d *dicomReportDate, name, at string) *dicomReportMeasure {
	for i := range d.Measures {
		if m := &d.Measures[i]; m.Name == name && m.At == at {
			return m
		}
	}
	return &dicomReportMeasure{Value: -1}
}

func TestReportFollowsTheAnalyses(t *testing.T) {
	s := threeDates(t, trunkBefore, trunkAfter, trunkPlain)
	r := latestReport(t, s, "")
	for i, section := range r.analyses() {
		o := section.OverTime
		if o == nil || len(o.Dates) != 3 || len(o.Changes) != 3 || !o.Changes[2].Overall || *o.Changes[2].Days != 729 || o.Changes[0].Overall || len(o.Trends) == 0 {
			t.Fatalf("%s: %+v", dicomAnalysisKinds[i], o)
		}
		if o.Dates[0].SeriesKey != trunkBefore || o.Dates[0].StudyDate != "2024-01-10" || *o.Dates[2].DaysBefore != 0 {
			t.Errorf("%+v", o.Dates)
		}
		for _, trend := range o.Trends {
			if trend.Points != 3 || trend.StandardError < 0 || !strings.HasSuffix(trend.Unit, "/year") {
				t.Errorf("%+v", trend)
			}
		}
	}
	back := r.Spine.OverTime
	if h := measureAt(&back.Dates[1], "vertebraHeightFrontMm", "L2").Value; !near(h, 19, 2) || len(back.Dates[1].ToReview) == 0 {
		t.Errorf("L2 is %g mm high in front, %v", h, back.Dates[1].ToReview)
	}
	if !slices.Contains(back.Changes[0].Flagged, "L2, height in front") {
		t.Errorf("%v", back.Changes[0].Flagged)
	}
	for _, d := range r.Aorta.OverTime.Changes[0].Differences {
		if d.Name == "aortaMaxMm" && (!near(*d.After-*d.Before, 15, 4) || d.Beyond == nil || !*d.Beyond || d.PerYear.Uncertainty == nil) {
			t.Errorf("%+v", d)
		}
	}
	// Contrast agent and position differ, so neither is followed by a line.
	for _, trend := range r.Body.OverTime.Trends {
		if trend.Name == "muscleMeanHu" || trend.Name == "circumferenceMm" {
			t.Errorf("%+v", trend)
		}
	}

	text := askReport(s, "dicom/74", "&format=text").Body.String()
	for _, want := range []string{"  over time:\n", "2025-01-09, about 12 months before this scan:", "2026-01-08, this scan:", "L2, height in front: 29.", "729 days, first to last:",
		"to review:\n", "larger than the error; to review", "not held against the error", "more differences did not reach a limit", "trend, L2, height in front: ", " per year, standard error ",
		"The two scans were matched by the names of the vertebrae."} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the text", want)
		}
	}
	_, text, _ = strings.Cut(text, "\nSpine\n")
	text, _, _ = strings.Cut(text, "\nFindings ")
	for _, name := range []string{"..", "abdominalAboveRenal", "abdominalBelowRenal", "voxelSize", "maxMm", "wideningRatio", "visceralFatCm2", "HeightFrontMm", "/year"} {
		if strings.Contains(text, name) {
			t.Errorf("%q is in the text", name)
		}
	}

	out := latestReport(t, s, "&deidentify=true")
	for _, section := range out.analyses() {
		for _, d := range section.OverTime.Dates {
			if d.StudyDate != "" || d.SeriesKey != "" || d.DaysBefore == nil || d.When == "" {
				t.Errorf("%+v", d)
			}
		}
		for _, c := range section.OverTime.Changes {
			if c.FromDate != "" || c.ToDate != "" || c.Days == nil {
				t.Errorf("%+v", c)
			}
		}
	}
	for _, more := range []string{"&deidentify=true", "&deidentify=true&format=text"} {
		text := askReport(s, "dicom/74", more).Body.String()
		for _, secret := range []string{"2024-01-10", "2025-01-09", "2026-01-08", "dicom/7", "S7"} {
			if strings.Contains(text, secret) {
				t.Errorf("%s has %s", more, secret)
			}
		}
	}
}

// A date nobody measured is there and says so, and measureMissing measures it.
func TestReportOfDatesThatWereNotMeasured(t *testing.T) {
	s := threeDates(t, trunkBefore, trunkAfter)
	// The study of the report has no result of its own.
	r := latestReport(t, s, "")
	o := r.Spine.OverTime
	if len(r.Spine.Measures) != 0 || !slices.Contains(r.Spine.Notes, dicomNotInThisStudy) || len(o.Changes) != 1 || len(o.Trends) != 0 || !strings.Contains(o.TrendNote, "there are 2") {
		t.Errorf("%+v", r.Spine)
	}
	if d := o.Dates[2]; d.NotMeasured != dicomNotMeasured || d.SeriesKey != trunkPlain || len(d.Measures) != 0 {
		t.Errorf("%+v", d)
	}
	if text := askReport(s, "dicom/74", "&format=text").Body.String(); !strings.Contains(text, "      not measured\n") {
		t.Error("the text does not say that a date was not measured")
	}
	// A study in which nothing can be measured is passed over.
	trunkStudy(t, s, "dicom/70/1", "2023-01-10", "S7", "80")
	// All places are taken: the report comes, with the reason.
	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	r = latestReport(t, s, "&measureMissing=true")
	free()
	if d := r.Aorta.OverTime.Dates[2]; !strings.Contains(d.NotMeasured, "ask again later") {
		t.Errorf("%+v", d)
	}
	r = latestReport(t, s, "&measureMissing=true")
	for _, section := range r.analyses() {
		if len(section.OverTime.Dates) != 3 || len(section.OverTime.Changes) != 3 || section.OverTime.Dates[2].NotMeasured != "" {
			t.Errorf("%+v", section.OverTime.Dates)
		}
	}
	if savedDoc(t, s, trunkPlain, dicomAnalysisBody) == nil {
		t.Error("the new result is not stored")
	}
	if rec := askReport(s, "dicom/74", "&measureMissing=yes"); rec.Code != http.StatusBadRequest {
		t.Errorf("%d", rec.Code)
	}
}

func TestMeasuringTheMissingFails(t *testing.T) {
	s := threeDates(t)
	study, err := s.loadDocByRef("docs", "dicom/74", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.measureMissing(gone, "docs", study); err == nil {
		t.Error("measured for a request that ended")
	}
	missed := dicomMissed{{"a", dicomAnalysisSpine}: "why"}
	if missed.reason(&dicomAnalysedStudy{key: "a", best: "x"}, dicomAnalysisSpine) != "why" || missed.reason(&dicomAnalysedStudy{key: "a"}, dicomAnalysisSpine) != dicomNotMeasurable {
		t.Error("the wrong reason")
	}
	if got := missedReason(&dicomError{status: http.StatusUnprocessableEntity, message: "no spine"}); got != "no spine" {
		t.Error(got)
	}
	cmpBreakDoc(t, s, trunkBefore, dicomDocumentLang)
	if rec := askReport(s, "dicom/74", "&measureMissing=true"); rec.Code != http.StatusInternalServerError {
		t.Errorf("a series that cannot be read: %d", rec.Code)
	}
}

// Results that are not certain give no trend, and those of nothing in common no
// comparison.
func TestReportHistoryOfUncertainResults(t *testing.T) {
	if names, reason := spineTrends([]any{&spine.Spine{}}); names != nil || reason == "" {
		t.Errorf("%v %q", names, reason)
	}
	if names, _ := aortaTrends([]any{&aorta.Aorta{}, &aorta.Aorta{Contrast: true}}); len(names) != 1 {
		t.Errorf("%v", names)
	}
	level := &bodycomp.Body{}
	if names, reason := bodyTrends([]any{level}); names != nil || reason == "" {
		t.Errorf("%v %q", names, reason)
	}
	level.Reference.LevelCertain = true
	if names, _ := bodyTrends([]any{level}); !slices.Contains(names, "muscleMeanHu") || !slices.Contains(names, "circumferenceMm") {
		t.Errorf("%v", names)
	}
	middle := &bodycomp.Body{}
	middle.Reference.Basis = bodycomp.BasisMiddle
	for kind, pair := range map[string]any{dicomAnalysisSpine: &spine.Spine{}, dicomAnalysisAorta: &aorta.Aorta{}, dicomAnalysisBody: middle} {
		c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
		dicomAnalysisHistories[kind].change(pair, pair, &c)
		if len(c.Limits) == 0 || !strings.HasPrefix(c.Limits[0], "The two dates are not compared: ") || strings.Contains(c.Limits[0], kind+": ") {
			t.Errorf("%s: %v", kind, c.Limits)
		}
	}
	d := dicomReportDate{}
	spineAtDate(&spine.Spine{}, &d)
	if len(d.Limits) != 1 {
		t.Errorf("%v", d.Limits)
	}
	aortaAtDate(&aorta.Aorta{}, &d)
	if len(d.Limits) != 1 {
		t.Errorf("%v", d.Limits)
	}
	cut := &bodycomp.Body{}
	cut.Reference.Slab.BodyAreaCm2.LowerBound = true
	d.Limits = nil
	bodyAtDate(cut, &d)
	if len(d.Limits) != 2 {
		t.Errorf("%v", d.Limits)
	}
	// Without a date there is no time between, so no line and no rate.
	o := &dicomReportTime{Dates: []dicomReportDate{{Measures: []dicomReportMeasure{newMeasure("muscleCm2", 1, nil)}}}}
	if o.fitPlaces([]string{"muscleCm2"}); o.TrendNote == "" {
		t.Error("no word about the trend")
	}
	text := differenceWords(&dicomReportDifference{Name: "muscleCm2", Unit: "cm2", Beyond: new(false), Difference: dicomReportValue{2, &stats.Uncertainty{PlusMinus: 3}}})
	if text != "area of the muscles: 0 to 0 cm2, difference 2 cm2 +/- 3; within the error" {
		t.Error(text)
	}
	if sentenceStart("") != "" || plainAmount(2, "ratio", nil) != "2" {
		t.Error("words of nothing")
	}
}

// Series of another kind and without pixels are passed over, and a request that
// ends or a store that fails is an error.
func TestReportLooksForResults(t *testing.T) {
	s := trunkServer(t)
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkAfter+`"`)
	for i, modality := range []string{"MR", "CT"} {
		addTestDoc(t, s, "docs", "dicom/72/"+string(rune('5'+i)), dicomDocumentLang, "No pixels.", map[string][]string{metaKind: {dicomKindSeries},
			metaParent: {"dicom/72"}, dicomMetaModality: {modality}, dicomMetaImportState: {dicomImportComplete}, dicomMetaSubjectID: {"S7"}})
	}
	study, err := s.loadDocByRef("docs", "dicom/72", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	revSweep(t, 1, func(ctx context.Context) error {
		r := &dicomReport{}
		err := s.addAnalyses(ctx, "docs", r, study, nil)
		if err == nil && (len(r.Spine.OverTime.Dates) != 2 || r.Spine.OverTime.Dates[1].SeriesKey != trunkAfter) {
			t.Errorf("%+v", r.Spine)
		}
		return err
	})
	revSweep(t, 1, func(ctx context.Context) error {
		_, err := s.measureStudy(ctx, "docs", study, "", nil, dicomReferenceChoice{})
		return err
	})
	series := storage.Doc{Key: trunkAfter, Meta: map[string][]string{dicomMetaModality: {"CT"}}}
	find := func() (*dicomAnalysedStudy, error) {
		one := &dicomAnalysedStudy{results: map[string]any{}, from: map[string]string{}}
		return one, s.findResults(t.Context(), "docs", one, []storage.Doc{series, series})
	}
	if one, err := find(); err != nil || one.best != trunkAfter || one.from[dicomAnalysisSpine] != trunkAfter {
		t.Errorf("%+v %v", one, err)
	}
	closeStorage(t, s, "docs")
	if _, err := find(); err == nil {
		t.Error("found in a closed database")
	}
	if _, err := s.analysedStudies(t.Context(), "docs", study); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}
