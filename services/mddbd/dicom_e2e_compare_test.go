package main

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
)

// The comparison steps of the end-to-end test.

const e2ePlantedMeasure = "volumeMm3:100..300"

// e2eCandidates requires that the planted change, and no other date, is up for
// review on the given basis.
func e2eCandidates(t *testing.T, got imgcompare.Result, basis imgcompare.Basis) {
	t.Helper()
	found := false
	for _, c := range got.Summary.Candidates {
		if c.StudyDate != e2eHistory[2].date || c.SeriesKey != e2eHistory[2].key() || c.Basis != basis {
			t.Errorf("candidate %+v", c)
		}
		if c.Measure == e2ePlantedMeasure {
			found = true
			if want := float64(e2ePlanted) * e2eVoxelMm3; math.Abs(c.Value-want) > 1e-6 {
				t.Errorf("%g mm³, want %g", c.Value, want)
			}
		}
	}
	if !found {
		t.Errorf("the change is no candidate: %+v", got.Summary)
	}
}

// e2eSeriesList is the JSON list of the studies' series keys.
func e2eSeriesList(studies ...e2eStudy) string {
	keys := make([]string, len(studies))
	for i, c := range studies {
		keys[i] = fmt.Sprintf("%q", c.key())
	}
	return "[" + strings.Join(keys, ",") + "]"
}

func e2eCompare(t *testing.T, e *e2eEnv, subject string) {
	var got imgcompare.Result
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare",
		fmt.Sprintf(`{"collection":"scans","subjectId":%q,"bodyPart":"CHEST","modality":"CT"}`, subject), &got)
	if s := got.Summary; s.Points != len(e2eHistory) || s.Comparable != len(e2eHistory) || !s.ValuesCompared || s.Baseline.SeriesKey != e2eHistory[0].key() {
		t.Errorf("by subject: %+v", s)
	}
	e2eCandidates(t, got, "history")
	// The study without pixels is not passed over in silence.
	allOf(t, "the caveats", strings.Join(got.Summary.Caveats, "\n"), "1 of the matching studies is not listed")

	got = imgcompare.Result{}
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare", `{"collection":"scans","series":`+e2eSeriesList(e2eHistory...)+`}`, &got)
	e2eCandidates(t, got, "history")
	got = imgcompare.Result{}
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare", `{"collection":"scans","series":`+e2eSeriesList(e2eHistory[:3]...)+`}`, &got)
	e2eCandidates(t, got, "threshold")
}

func e2eCompareWithoutValues(t *testing.T, e *e2eEnv, subject string) {
	var got imgcompare.Result
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare",
		fmt.Sprintf(`{"collection":"scans","subjectId":%q,"bodyPart":"CHEST","modality":"DX"}`, subject), &got)
	if got.Summary.ValuesCompared || len(got.Summary.Candidates) != 0 || len(got.Points) != 1 {
		t.Errorf("X-ray alone: %+v", got.Summary)
	}
	got = imgcompare.Result{}
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare",
		`{"collection":"scans","series":`+e2eSeriesList(append(slices.Clone(e2eHistory), e2eXray)...)+`}`, &got)
	e2eCandidates(t, got, "history")
	if len(got.Summary.LeftOut) != 1 || got.Summary.LeftOut[0].SeriesKey != e2eXray.key() {
		t.Errorf("X-ray among CT: %+v", got.Summary)
	}
	reply := e.want(http.StatusConflict, http.MethodPost, "/v1/dicom/compare",
		`{"collection":"scans","series":`+e2eSeriesList(e2eHistory[0], e2eLossless)+`}`, nil)
	allOf(t, "the refusal", string(reply.body), "series[1]", "pixels")
}
