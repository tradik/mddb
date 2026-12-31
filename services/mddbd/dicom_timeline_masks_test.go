package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestDicomTimelineListsMasks(t *testing.T) {
	s := dicomTestServer(t)
	addTestDoc(t, s, "docs", "dicom/2.25.1", dicomDocumentLang, "A study.", map[string][]string{
		metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {"2025-01-10"}})
	for _, key := range []string{serKey, serKey + "1", serKey + "2"} {
		c := serCT()
		c.meta[metaParent], c.meta[dicomMetaSubjectID] = "dicom/2.25.1", "S1"
		c.store(t, s, "docs", key)
	}
	mskStored(t, s, "docs", serKey, "Box")
	mskStored(t, s, "docs", serKey+"2", "Box")
	other := serCT()
	other.place(0, 2, 4, 6, 8, 10, 12)
	other.storePixels(t, s, "docs", mskDocID(serKey+"2"))

	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/timeline?collection=docs&subjectId=S1", nil, nil)
	got := mskDecode[dicomTimelineResponse](t, rec, http.StatusOK)
	series := got.Studies[0].Series
	if len(series) != 3 || len(series[0].Masks) != 1 || len(series[1].Masks) != 0 || len(series[2].Masks) != 1 {
		t.Fatalf("%s", rec.Body.String())
	}
	want := dicomTimelineMask{Key: serKey + "/masks/box", Label: "Box", Method: "regionGrow", VoxelCount: mskBoxVoxels, VolumeMm3: new(96.0),
		MeanHu: serDense, ReviewStatus: "candidate", HuMin: new(400), HuMax: new(600), OpeningRadius: new(0), SizeMm: []float64{4, 3, 8}, Source: dicomSourceSeeds, Current: true}
	if u := series[0].Masks[0].Uncertainty; u["volumeMm3"] == nil || u["volumeMm3"].PlusMinus <= 0 {
		t.Errorf("the error of the volume: %+v", u)
	}
	want.Uncertainty = series[0].Masks[0].Uncertainty
	if !reflect.DeepEqual(series[0].Masks[0], want) {
		t.Errorf("%+v, want %+v", series[0].Masks[0], want)
	}
	if !series[2].Masks[0].Stale {
		t.Error("the mask of the changed series is not marked")
	}
	if !strings.Contains(rec.Body.String(), `"masks":[]`) {
		t.Error("no list for a series without masks")
	}
	// Without readable pixels a mask is of no use either.
	s.deleteVolume("docs", mskDocID(serKey))
	resp, err := s.dicomTimeline(t.Context(), &dicomTimelineRequest{Collection: "docs", SubjectID: "S1"})
	if err != nil || !resp.Studies[0].Series[0].Masks[0].Stale {
		t.Errorf("%+v %v", resp, err)
	}
	cmpBreakDoc(t, s, serKey+"/masks/box", dicomDocumentLang)
	if _, err := s.dicomTimeline(t.Context(), &dicomTimelineRequest{Collection: "docs", SubjectID: "S1"}); err == nil {
		t.Error("a mask document that cannot be read is no error")
	}
}
