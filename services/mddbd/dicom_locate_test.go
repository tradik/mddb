package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/volume"
)

// phaOrgans are the organs phantom.Plain draws.
var phaOrgans = []locate.Organ{locate.Liver, locate.Spleen, locate.LeftKidney, locate.RightKidney, locate.Gallbladder}

// phaOrgan asks the server to find an organ and returns the mask.
func phaOrgan(t *testing.T, s *Server, key string, organ locate.Organ) *dicomMaskAnswer {
	t.Helper()
	return mskDecode[*dicomMaskAnswer](t, mskCall(t, s, "/v1/dicom/segment", "application/json",
		`{"collection":"docs","key":"`+key+`","organ":"`+string(organ)+`"}`), http.StatusCreated)
}

func TestDicomSegmentFindsEveryOrgan(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	for _, organ := range phaOrgans {
		a := phaOrgan(t, s, serKey, organ)
		if want := phantom.Organs[string(organ)].VolumeMl() * 1000; a.VolumeMm3 == nil || math.Abs(*a.VolumeMm3/want-1) > 0.2 {
			t.Errorf("%s: %v mm³, drawn %.0f", organ, a.VolumeMm3, want)
		}
		if a.Organ != string(organ) || a.Label != dicomOrganLabels[organ] || a.Located != dicomLocatedAutomatically || a.Method != dicomMaskGrown ||
			a.Confidence == nil || a.Incomplete || len(a.Seeds) != 1 || len(a.Checks) < 7 || a.Report == nil || a.Caveats[0] != dicomCaveatLocated {
			t.Errorf("%s: %+v", organ, a)
		}
	}
	timeline := timRead(t, s)
	for _, m := range timeline {
		if m.Organ == "" || m.Located != dicomLocatedAutomatically || m.Confidence == nil || m.Incomplete || m.Stale {
			t.Errorf("in the timeline: %+v", m)
		}
	}
	if len(timeline) != len(phaOrgans) {
		t.Errorf("%d masks in the timeline", len(timeline))
	}
	doc, err := s.loadDocByRef("docs", dicomMaskKey(serKey, "left-kidney"), dicomDocumentLang)
	if err != nil || !strings.Contains(doc.ContentMD, "found by the server") || first(doc.Meta[dicomMetaOrgan]) != "leftKidney" {
		t.Errorf("%v %+v", err, doc)
	}
	// A label and a name of the caller, as with seeds.
	a := mskDecode[*dicomMaskAnswer](t, mskCall(t, s, "/v1/dicom/segment", "application/json",
		`{"collection":"docs","key":"`+serKey+`","organ":"spleen","label":"Śledziona","name":"mine"}`), http.StatusCreated)
	if a.Label != "Śledziona" || !strings.HasSuffix(a.Key, "/masks/mine") {
		t.Errorf("%+v", a)
	}
}

// timRead are the masks of the one series of S1.
func timRead(t *testing.T, s *Server) []dicomTimelineMask {
	t.Helper()
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	masks, err := s.dicomDocsByMeta("docs", dicomKindMask, map[string][]string{metaParent: {serKey}})
	if err != nil {
		t.Fatal(err)
	}
	var series dicomTimelineSeries
	s.addStoredState("docs", doc, &series, masks, nil)
	return series.Masks
}

func TestDicomSegmentSaysThatAnOrganIsCut(t *testing.T) {
	s := dicomTestServer(t)
	b := phantom.Plain()
	b.High = 40
	phaStore(t, s, serKey, "2025-01-10", b)
	a := phaOrgan(t, s, serKey, locate.Liver)
	if !a.Incomplete || !slices.Contains(a.Caveats, dicomCaveatIncomplete) || !timRead(t, s)[0].Incomplete {
		t.Errorf("%+v", a)
	}
}

func TestDicomSegmentRefusesAnOrgan(t *testing.T) {
	s := dicomTestServer(t)
	none := phantom.Plain()
	none.Missing = map[string]bool{phantom.LeftKidney: true}
	phaStore(t, s, serKey, "2025-01-10", none)
	serXray().store(t, s, "docs", "dicom/x")
	uneven := phaCT(phantom.Plain(), phantom.Supine)
	uneven.header.GeometryIssues = []string{volume.IssueIrregularSpacing}
	uneven.slices[7].ImagePosition[2] += 4
	uneven.store(t, s, "docs", "dicom/uneven")
	refused := func(key, organ string) map[string]any {
		return mskDecode[map[string]any](t, mskCall(t, s, "/v1/dicom/segment", "application/json",
			`{"collection":"docs","key":"`+key+`","organ":"`+organ+`"}`), http.StatusConflict)
	}
	for key, want := range map[string][]string{
		serKey: {locate.ReasonNotFound, locate.ReasonAmbiguous}, "dicom/x": {dicomReasonNotCT}, "dicom/uneven": {locate.ReasonGeometry},
	} {
		got := refused(key, "leftKidney")
		reason, _ := got["reason"].(string)
		if !slices.Contains(want, reason) || got["organ"] != "leftKidney" || got["error"] == "" {
			t.Errorf("%s: %v", key, got)
		}
	}
	if masks := timRead(t, s); len(masks) != 0 {
		t.Errorf("a refused organ was stored: %v", masks)
	}
	checked := dicomErrorDetail(dicomLocateError("liver", &locate.Refusal{Reason: "r", Confidence: 0.3, Checks: []locate.Check{{Name: "volume"}}}))
	if checked["confidence"] != 0.3 || checked["checks"] == nil {
		t.Errorf("%v", checked)
	}
	if err := errors.New("other"); dicomLocateError("liver", err) != err {
		t.Error("an error of the series was changed")
	}
	for _, more := range []string{`"organ":"heart"`, `"organ":"liver","seeds":[{"slice":1,"row":1,"column":1}]`, `"organ":"liver","huMin":1`,
		`"organ":"liver","openingRadius":1`, `"organ":"liver","maxVoxels":5`} {
		if rec := mskCall(t, s, "/v1/dicom/segment", "application/json", `{"collection":"docs","key":"`+serKey+`",`+more+`}`); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", more, rec.Code, rec.Body.String())
		}
	}
}

// What goes wrong on the way is not taken for a missing organ.
func TestDicomLocateErrors(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	req := &dicomSegmentRequest{Collection: "docs", Key: serKey, Organ: "liver"}
	if err := req.validate(); err != nil {
		t.Fatal(err)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	memory := &dicomMemory{}
	defer memory.release()
	if _, err := d.locate(ctx, req, memory); !errors.Is(err, context.Canceled) {
		t.Errorf("a client that left: %v", err)
	}
	huge := *d.manifest
	huge.Rows, huge.Cols = 8192, 8192
	large := &dicomSeries{calibrated: true, manifest: &huge, reader: d.reader}
	if _, err := large.locate(t.Context(), req, memory); !errors.Is(err, errDicomSegmentTooLarge) {
		t.Errorf("a series too large: %v", err)
	}
	// The context ends while the region grows and while it is measured.
	for looks := 1; looks < 2000; looks++ {
		if _, err := d.locate(&phaCountdown{t.Context(), looks}, req, memory); err == nil {
			return
		} else if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		looks += looks / 8
	}
	t.Error("the organ was never found")
}

// phaCountdown is a context that is cancelled after some looks at it.
type phaCountdown struct {
	context.Context
	left int
}

func (c *phaCountdown) Err() error {
	if c.left--; c.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestFeaturesSayThatOrgansAreFound(t *testing.T) {
	s := dicomTestServer(t)
	raw, err := json.Marshal(s.FeaturesList())
	if err != nil || !strings.Contains(string(raw), `"dicomLocate":true`) {
		t.Errorf("%v %s", err, raw)
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	if s.FeaturesList().DicomLocate {
		t.Error("organs are found with the module off")
	}
}
