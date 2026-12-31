package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	json "mddb/internal/jsonx"
	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// orgMm is the size of its voxels.
const orgMm = 3.0

// orgStore stores phantom.Whole as serKey, with an analysis of its spine that
// knows where the sacrum begins.
func orgStore(t *testing.T, s *Server, b *phantom.Body) {
	t.Helper()
	c := phaScan(b.Scan(phantom.Supine, orgMm, orgMm, phantom.Half))
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = "2025-01-10", "S1", "dicom/2025-01-10"
	c.store(t, s, "docs", serKey)
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	end := spine.Endplate{Normal: [3]float64{0, 0, 1}}
	end.Centre.Voxel = segment.Point{
		Slice: (phantom.LumbarEnd-b.Low)/orgMm - 0.5, Row: float64(d.manifest.Rows-1)/2 + 45/orgMm, Column: float64(d.manifest.Cols-1) / 2,
	}
	dicomAnalyses.keep(d.analysisName(dicomAnalysisSpine), &spine.Spine{LabelBasis: spine.BasisSacrum, Vertebrae: []spine.Vertebra{{Label: "L5", LowerEndplate: end}}})
}

func orgAsk(t *testing.T, s *Server, more string) *dicomOrgansAnswer {
	t.Helper()
	return mskDecode[*dicomOrgansAnswer](t, mskCall(t, s, "/v1/dicom/organs", "application/json", `{"collection":"docs","key":"`+serKey+`"`+more+`}`), http.StatusOK)
}

func orgOf(t *testing.T, a *dicomOrgansAnswer, organ locate.Organ) dicomOrganResult {
	t.Helper()
	i := slices.IndexFunc(a.Organs, func(r dicomOrganResult) bool { return r.Organ == string(organ) })
	if i < 0 {
		t.Fatalf("no %s in %+v", organ, a.Organs)
	}
	return a.Organs[i]
}

func TestDicomOrgansFindsAllInAWholeScan(t *testing.T) {
	s := dicomTestServer(t)
	b := phantom.Whole()
	b.Missing[phantom.Gallbladder] = true
	orgStore(t, s, b)
	a := orgAsk(t, s, "")
	if len(a.Organs) != len(locate.Organs()) || len(a.NotLocated) == 0 || a.Disclaimer == "" || !slices.Contains(a.Caveats, dicomCaveatNotFound) {
		t.Fatalf("%+v", a)
	}
	for _, r := range a.Organs {
		switch {
		case r.Organ == phantom.Gallbladder:
			if r.Status != dicomOrganNotFound || r.Reason != locate.ReasonNotFound || r.Message == "" || r.MaskKey != "" {
				t.Errorf("%+v", r)
			}
		case r.Status != dicomOrganFound:
			t.Errorf("%+v", r)
		case r.Label != dicomOrganLabels[locate.Organ(r.Organ)] || r.MaskKey == "" || r.Source != dicomSourceBuiltin || r.Kept || r.Confidence == nil ||
			len(r.Checks) == 0 || r.VolumeMl == nil || r.MeanHu == nil || r.Uncertainty["volumeMl"] == nil:
			t.Errorf("%+v", r)
		}
	}
	// The second time the masks are there.
	again := orgAsk(t, s, `,"organs":["liver","leftRibs","gallbladder"]`)
	for i, r := range again.Organs {
		if i < 2 && (!r.Kept || *r.VolumeMl != *orgOf(t, a, locate.Organ(r.Organ)).VolumeMl || r.Uncertainty["meanHu"] == nil) || i == 2 && r.Status != dicomOrganNotFound {
			t.Errorf("%+v", r)
		}
	}
	if r := orgAsk(t, s, `,"organs":["sacrum"],"replace":true`).Organs[0]; r.Kept || r.Status != dicomOrganFound {
		t.Errorf("%+v", r)
	}
	orgReview(t, s)
	orgReport(t, s)
}

// orgReview reviews organs whose kinds differ.
func orgReview(t *testing.T, s *Server) {
	t.Helper()
	review := func(organ locate.Organ, more string) *dicomReviewAnswer {
		return revAsk(t, s, serKey, dicomMaskKey(serKey, dicomMaskSlug(dicomOrganLabels[organ])), more)
	}
	p := review(locate.Pancreas, "").PancreasDensity
	if p == nil || math.Abs(p.BodyThicknessMm-22) > 6 || p.SpleenMaskKey == "" || math.Abs(*p.PancreasMinusSpleenHu+10) > 8 ||
		p.Uncertainty["pancreasMinusSpleenHu"] == nil || len(p.Beyond) != 1 {
		t.Errorf("%+v", p)
	}
	bone := review(locate.Sacrum, "")
	if len(bone.Candidates) != 0 || !slices.Contains(bone.Caveats, dicomCaveatUneven) || bone.PancreasDensity != nil {
		t.Errorf("%+v", bone)
	}
	muscle := review(locate.LeftPsoas, `,"novelty":{"sets":["contralateral"]}`)
	if set := muscle.Novelty.Sets[0]; len(set.Masks) != 1 || !strings.HasSuffix(set.Masks[0], "right-psoas-muscle") {
		t.Errorf("%+v", set)
	}
}

// orgReport makes a report of all of them.
func orgReport(t *testing.T, s *Server) {
	t.Helper()
	demStudy(t, s, "dicom/2025-01-10/1", "S1", "M", "50-54")
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/2025-01-10", nil, nil)
	report := mskDecode[*dicomReport](t, rec, http.StatusOK)
	if len(report.Organs) != len(locate.Organs())-1 {
		t.Errorf("%d organs in the report, not reviewed %+v", len(report.Organs), report.NotReviewed)
	}
	for i := range report.Organs {
		o := &report.Organs[i]
		if o.Organ == "" {
			t.Errorf("an organ without a name: %+v", o)
		}
		if o.Organ == dicomReportOrgans[string(locate.Pancreas)] && (o.value("pancreasMinusSpleenHu") == nil || !slices.Contains(o.Notes, dicomCaveatPancreas)) {
			t.Errorf("%+v", o)
		}
	}
}

func TestDicomOrgansWithoutAPelvisOrASpleen(t *testing.T) {
	s := dicomTestServer(t)
	b := phantom.Whole()
	b.Low, b.Missing[phantom.Spleen] = -160, true
	phaStore(t, s, serKey, "2025-01-10", b)
	b.Density[phantom.LeftKidney], b.Density[phantom.RightKidney] = 240, 240 // nearly as dense as bone
	phaStore(t, s, "dicom/72/9", "2025-01-10", b)
	a := mskDecode[*dicomOrgansAnswer](t, mskCall(t, s, "/v1/dicom/organs", "application/json", `{"collection":"docs","key":"dicom/72/9"}`), http.StatusOK)
	if len(a.Organs) != len(locate.Organs()) {
		t.Errorf("%+v", a.Organs)
	}
	for _, r := range a.Organs {
		if (r.Status == dicomOrganFound) != (r.MaskKey != "") || r.Status != dicomOrganFound && (r.Reason == "" || r.Reason == dicomReasonFailed || r.Message == "") {
			t.Errorf("%+v", r)
		}
	}
	for _, organ := range []locate.Organ{locate.UrinaryBladder, locate.LeftHipBone, locate.RightHipBone, locate.Sacrum, locate.LeftFemoralHead} {
		if r := orgOf(t, a, organ); r.Status != dicomOrganNotAssessable || r.Reason != locate.ReasonOutsideRange {
			t.Errorf("%+v", r)
		}
	}
	a = orgAsk(t, s, `,"organs":["pancreas"]`)
	// What lies in the place of the spleen is judged, and refused.
	if r := orgAsk(t, s, `,"organs":["spleen"]`).Organs[0]; r.Status == dicomOrganFound || r.Confidence == nil || len(r.Checks) == 0 {
		t.Errorf("%+v", r)
	}
	p := revAsk(t, s, serKey, a.Organs[0].MaskKey, "").PancreasDensity
	if p == nil || p.SpleenMeanHu != nil || !slices.Contains(p.Caveats, dicomCaveatNoSpleen) {
		t.Errorf("%+v", p)
	}
}

func TestDicomOrgansRefusals(t *testing.T) {
	s := dicomTestServer(t)
	ct := serCT()
	ct.store(t, s, "docs", serKey)
	for body, want := range map[string]int{
		`{"collection":"docs"}`: http.StatusBadRequest,
		`{"collection":"docs","key":"` + serKey + `","organs":["heart"]}`:                      http.StatusBadRequest,
		`{"collection":"docs","key":"` + serKey + `","organs":["liver","liver"]}`:              http.StatusBadRequest,
		`{"collection":"docs","key":"` + serKey + `","prefer":"x"}`:                            http.StatusBadRequest,
		`{"collection":"docs","key":"dicom/none/1"}`:                                           http.StatusNotFound,
		`{"collection":"docs","key":"` + serKey + `","organs":["liver"],"prefer":"segmenter"}`: http.StatusOK,
	} {
		rec := mskCall(t, s, "/v1/dicom/organs", "application/json", body)
		if rec.Code != want {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
		if rec.Code != http.StatusOK {
			continue
		}
		var a dicomOrgansAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		if r := a.Organs[0]; r.Status != dicomOrganNotAssessable || r.Reason == "" || r.Fallback == nil {
			t.Errorf("%+v", r)
		}
	}
}

func TestDicomReviewToolWithoutAMask(t *testing.T) {
	args := map[string]any{"collection": "docs", "key": serKey, "mask": serKey + dicomMasksOf + "none"}
	res, _ := mcpCallAs(dicomTestServer(t), &JWTClaims{Username: "alice"}, "dicom_review", args)["result"].(map[string]any)
	if res["isError"] != true {
		t.Errorf("%v", res)
	}
}

// The time of an organ, a full server and the end of the request.
func TestDicomOrgansEndsInTime(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	q := &dicomOrgansRequest{Collection: "docs", Key: serKey, Organs: []string{"liver"}}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	deadline, wait := dicomSegmentDeadline, dicomSegmentWait
	t.Cleanup(func() { dicomSegmentDeadline, dicomSegmentWait = deadline, wait })
	dicomSegmentDeadline, dicomSegmentWait = time.Nanosecond, time.Millisecond
	a, err := s.dicomOrgans(t.Context(), q)
	if err != nil || a.Organs[0].Reason != dicomReasonTooLong || a.Organs[0].Status != dicomOrganNotAssessable {
		t.Errorf("%+v %v", a, err)
	}
	dicomSegmentDeadline = deadline
	// Without memory every organ fails by itself, and each is in the answer.
	if !dicomMaskMemory.TryAcquire(dicomMaskMemoryBytes) {
		t.Fatal("memory is taken")
	}
	a, err = s.dicomOrgans(t.Context(), &dicomOrgansRequest{Collection: "docs", Key: serKey, Organs: []string{"sacrum", "liver"}})
	dicomMaskMemory.Release(dicomMaskMemoryBytes)
	if err != nil || len(a.Organs) != 2 || a.Organs[0].Reason != dicomReasonFailed || a.Organs[1].Reason != dicomReasonFailed {
		t.Errorf("%+v %v", a, err)
	}
	if !dicomSegmentPlaces.TryAcquire(dicomMaxSegments) {
		t.Fatal("no places")
	}
	if _, err := s.dicomOrgans(t.Context(), q); err != errDicomSegmentBusy {
		t.Error(err)
	}
	dicomSegmentPlaces.Release(dicomMaxSegments)
	for _, organ := range []string{"liver", "sacrum"} {
		for looks := range 12 {
			ctx, cancel := context.WithTimeout(t.Context(), time.Duration(looks)*time.Millisecond)
			_, err := s.dicomOrgans(ctx, &dicomOrgansRequest{Collection: "docs", Key: serKey, Organs: []string{organ}, Replace: true})
			cancel()
			if err == nil {
				t.Errorf("%s: no error of a request that ended", organ)
			}
		}
	}
}

func TestSidesOfOrgans(t *testing.T) {
	for organ, want := range map[string][2]string{
		"leftKidney": {"left", "rightKidney"}, "rightHipBone": {"right", "leftHipBone"}, "liver": {}, "leftSomething": {},
	} {
		if got := [2]string{dicomOrganSide(organ), dicomOtherSide(organ)}; got != want {
			t.Errorf("%s: %q", organ, got)
		}
	}
	req := &dicomSegmentRequest{Organ: "liver", Label: "Liver"}
	for err, want := range map[error]dicomOrganResult{
		errors.New("a secret"): {Reason: dicomReasonFailed, Message: "the search failed; the log of the server says why"},
		errDicomSegmentBusy:    {Reason: dicomReasonFailed, Message: errDicomSegmentBusy.Error()},
		errDicomSegmentTooLong: {Reason: dicomReasonTooLong, Message: "the time ran out; search for this organ again"},
	} {
		want.Organ, want.Label, want.Status = "liver", "Liver", dicomOrganNotAssessable
		if got := organWithout(t.Context(), req, err); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	if sacrumOf(&spine.Spine{LabelBasis: spine.BasisRibs}) != nil {
		t.Error("a sacrum nobody saw")
	}
	for _, organ := range locate.Organs() {
		if dicomOrganLabels[organ] == "" || dicomReportOrgans[string(organ)] == "" {
			t.Errorf("%s has no words", organ)
		}
	}
}
