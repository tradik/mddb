package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
)

func cmpTimeline(t *testing.T, s *Server, query string) (dicomTimelineResponse, string) {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/timeline?collection=docs&"+query, nil, nil)
	var resp dicomTimelineResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body.String())
	}
	return resp, rec.Body.String()
}

func TestDicomTimeline(t *testing.T) {
	s := dicomTestServer(t)
	cmpStoredStudy(t, s, 2, "2025-07-09", nil)
	first := cmpStoredStudy(t, s, 1, "2025-01-10", map[string][]string{dicomMetaDescription: {"a text"}})
	cmpStoredStudy(t, s, 3, "2025-03-01", map[string][]string{dicomMetaModality: {"DX"}, dicomMetaBodyPart: {"PART-B"}})
	cmpStoredStudy(t, s, 4, "2025-02-01", map[string][]string{dicomMetaSubjectID: {"S2"}})
	key := cmpStoredSeries(t, s, cmpSeries{study: 1, series: 1, date: "2025-01-10", noPixels: true, meta: map[string][]string{
		dicomMetaGeometryIssues: {"irregularSpacing"}, dicomMetaDescription: {"b text"}, dicomMetaKernel: {"K40", "3"}}})
	bare := map[string][]string{dicomMetaImportState: {dicomImportPartial}, dicomMetaSliceThickness: {"thin"}, dicomMetaPixelSpacing: {"1"},
		dicomMetaCoverageMm: nil, dicomMetaOrientation: {`1\0\0\0\NaN\0`}, dicomMetaKvp: nil, dicomMetaContrast: nil, dicomMetaBurnedIn: {"maybe"},
		dicomMetaSliceCount: {"-1"}, dicomMetaCalibrated: nil}
	cmpStoredSeries(t, s, cmpSeries{study: 1, series: 2, date: "2025-01-10", noPixels: true, meta: bare})
	addTestDoc(t, s, cmpCollection, key+"/findings/a", "en", "Text A.", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {key},
		dicomMetaSliceIndex: {"3"}, dicomMetaSource: {"agent"}, dicomMetaReviewStatus: {"confirmed"}})
	addTestDoc(t, s, cmpCollection, key+"/findings/b", "en", "Text B.", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {key}})

	resp, _ := cmpTimeline(t, s, "subjectId=S1")
	var dates []string
	for _, study := range resp.Studies {
		dates = append(dates, study.StudyDate)
	}
	if !slices.Equal(dates, []string{"2025-01-10", "2025-03-01", "2025-07-09"}) || resp.Total != 3 || resp.Truncated {
		t.Errorf("%v of %d", dates, resp.Total)
	}
	study := resp.Studies[0]
	if study.Key != first || study.StudyInstanceUID != "1.1" || study.Description != "a text" || study.Modality != "CT" || study.BodyPart != "PART-A" || len(study.Series) != 2 {
		t.Fatalf("%+v", study)
	}
	full := study.Series[0]
	if full.Key != key || full.SeriesInstanceUID != "2.1.1" || full.FrameOfReferenceUID != "3.1" || full.SliceCount != 4 || *full.SliceThickness != 2 ||
		!slices.Equal(full.PixelSpacing, []float64{0.5, 0.5}) || *full.CoverageMm != 8 || !slices.Equal(full.Orientation, []float64{1, 0, 0, 0, 1, 0}) ||
		full.Kernel != `K40\3` || *full.KVP != 120 || full.Contrast != "no" || full.BurnedIn != "no" || !full.Calibrated || !full.HasPixels ||
		full.ImportState != "complete" || full.Description != "b text" || !slices.Equal(full.GeometryIssues, []string{"irregularSpacing"}) {
		t.Errorf("%+v", full)
	}
	if f := full.Findings; len(f) != 2 || *f[0].SliceIndex != 3 || f[0].Source != "agent" || f[0].ReviewStatus != "confirmed" || f[0].Text != "Text A." ||
		f[1].SliceIndex != nil || f[1].ReviewStatus != "candidate" {
		t.Errorf("%+v", f)
	}
	// What cannot be read is left out, and a partial import has no pixels yet.
	if p := study.Series[1]; p.SliceThickness != nil || p.PixelSpacing != nil || p.CoverageMm != nil || p.Orientation != nil || p.KVP != nil ||
		p.Contrast != "unknown" || p.BurnedIn != "unknown" || p.Calibrated || p.HasPixels || p.SliceCount != 0 || p.ImportState != "partial" {
		t.Errorf("%+v", p)
	}

	for query, want := range map[string]string{
		"subjectId=S1&modality=DX": "2025-03-01", "subjectId=S1&bodyPart=PART-B": "2025-03-01", "subjectId=S2": "2025-02-01",
	} {
		if resp, _ := cmpTimeline(t, s, query); len(resp.Studies) != 1 || resp.Studies[0].StudyDate != want {
			t.Errorf("%s: %+v", query, resp)
		}
	}
	// Lists are empty, never null.
	if _, body := cmpTimeline(t, s, "subjectId=S9"); body != `{"collection":"docs","subjectId":"S9","total":0,"truncated":false,"studies":[]}` {
		t.Error(body)
	}
	if _, body := cmpTimeline(t, s, "subjectId=S1"); strings.Contains(body, "null") {
		t.Error(body)
	}
}

// The newest studies are kept, those without a date go first.
func TestDicomTimelineTruncates(t *testing.T) {
	s := dicomTestServer(t)
	for n := range dicomTimelineMaxStudies {
		cmpStoredStudy(t, s, n, fmt.Sprintf("20%02d-%02d-01", n/12, n%12+1), nil)
	}
	cmpStoredStudy(t, s, 900, "1999-01-01", nil)
	cmpStoredStudy(t, s, 901, "", nil)
	resp, _ := cmpTimeline(t, s, "subjectId=S1")
	if !resp.Truncated || resp.Total != 502 || len(resp.Studies) != 500 || resp.Studies[0].StudyDate != "2000-01-01" || resp.Studies[499].StudyDate != "2041-08-01" {
		t.Errorf("%v %d %d", resp.Truncated, resp.Total, len(resp.Studies))
	}
}

func TestDicomTimelineErrors(t *testing.T) {
	s := dicomTestServer(t)
	q := &dicomTimelineRequest{Collection: cmpCollection, SubjectID: "S1"}
	study := cmpStoredStudy(t, s, 1, "2025-01-10", nil)
	key := cmpStoredSeries(t, s, cmpSeries{study: 1, series: 1, date: "2025-01-10", noPixels: true})
	finding := key + "/findings/a"
	addTestDoc(t, s, cmpCollection, finding, "en", "Text.", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {key}})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.dicomTimeline(cancelled, q); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	for _, broken := range [][2]string{{finding, "en"}, {key, dicomDocumentLang}, {study, dicomDocumentLang}} {
		cmpBreakDoc(t, s, broken[0], broken[1])
		if _, err := s.dicomTimeline(context.Background(), q); err == nil || strings.Contains(err.Error(), "dicom/") {
			t.Errorf("%s: %v", broken[0], err)
		}
	}
}
