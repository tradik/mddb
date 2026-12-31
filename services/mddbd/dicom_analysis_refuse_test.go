package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

func TestDicomAnalysisRefusals(t *testing.T) {
	segHurry(t)
	s := trunkServer(t)
	of := func(key string) string { return `"key":"` + key + `"` }
	plain := drawnTrunk{fat: 15}.series()
	plain.meta[dicomMetaCalibrated] = "false"
	plain.meta[dicomMetaSubjectID] = "S7"
	plain.store(t, s, "docs", "dicom/76/1")
	uneven := drawnTrunk{fat: 15}.series()
	uneven.slices[50].ImagePosition[2] += 1.4
	uneven.store(t, s, "docs", "dicom/77/1")
	drawnTrunk{fat: 15}.store(t, s, "dicom/78/1", "2025-06-10", "S9")
	for _, path := range []string{"spine", "aorta", "body"} {
		anaRefused(t, anaCall(t, s, path, `"key":""`), http.StatusBadRequest, "")
		anaRefused(t, anaCall(t, s, path, of("dicom/none/1")), http.StatusNotFound, "")
		anaRefused(t, anaCall(t, s, path, of("dicom/76/1")), http.StatusConflict, "")
		anaRefused(t, anaCall(t, s, path, of("dicom/77/1")), http.StatusUnprocessableEntity, spine.ReasonGeometry)
		compare := path + "/compare"
		for _, pair := range [][2]string{{"", trunkAfter}, {trunkBefore, ""}, {trunkBefore, trunkBefore}, {trunkAfter, trunkBefore}, {trunkBefore, "dicom/78/1"}} {
			anaRefused(t, anaCall(t, s, compare, `"beforeKey":"`+pair[0]+`","afterKey":"`+pair[1]+`"`), http.StatusBadRequest, "")
		}
		if body := anaRefused(t, anaCall(t, s, compare, `"beforeKey":"dicom/77/1","afterKey":"`+trunkAfter+`"`), 422, spine.ReasonGeometry); body["series"] != "before" {
			t.Errorf("%s: %v", compare, body)
		}
		if body := anaRefused(t, anaCall(t, s, compare, `"beforeKey":"`+trunkBefore+`","afterKey":"dicom/77/1"`), 422, spine.ReasonGeometry); body["series"] != "after" {
			t.Errorf("%s: %v", compare, body)
		}
		// Another key than those kept: the results have to be measured.
		again := of(trunkAfter) + `,"options":` + map[string]string{"spine": `{"maxOffsetMm":7}`, "aorta": `{"maxIliacMm":30}`, "body": `{"boneHu":210}`}[path]
		for _, limit := range []func() func(){
			func() func() { return segFill(t, dicomSegmentPlaces, dicomMaxSegments) },
			func() func() { return segFill(t, dicomMaskMemory, dicomMaskMemoryBytes) },
		} {
			free := limit()
			rec := anaCall(t, s, path, again)
			free()
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" {
				t.Errorf("%s with nothing free: %d %s", path, rec.Code, rec.Body)
			}
		}
	}
	for path, options := range map[string]string{"spine": `{"minCanalRatio":2}`, "aorta": `{"maxIliacMm":900}`, "body": `{"slabMm":-1}`} {
		body := anaRefused(t, anaCall(t, s, path, of(trunkBefore)+`,"options":`+options), http.StatusBadRequest, "")
		if text := body["error"].(string); strings.Contains(text, path+": ") || strings.Contains(text, "invalid options") {
			t.Errorf("%s: %s", path, text)
		}
	}
	for path, options := range map[string]string{"spine": `{"discHeightChangeMm":-1}`, "aorta": `{"diameterChangeMm":-1}`} {
		anaRefused(t, anaCall(t, s, path+"/compare", trunkPair+`,"compareOptions":`+options), http.StatusBadRequest, "")
	}
	anaRefused(t, anaCall(t, s, "spine", of(trunkBefore)+`,"options":{"maxSliceMm":1}`), http.StatusUnprocessableEntity, "thickSlices")
}

func TestDicomAnalysisTakesTooLong(t *testing.T) {
	s := trunkServer(t)
	deadline := dicomSegmentDeadline
	dicomSegmentDeadline = time.Nanosecond
	defer func() { dicomSegmentDeadline = deadline }()
	if rec := anaCall(t, s, "spine", `"key":"`+trunkBefore+`"`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "too long") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestDicomAnalysisErrors(t *testing.T) {
	other := errors.New("other")
	for _, c := range []struct {
		err    error
		status int
		reason string
	}{
		{spine.ErrNoMatch, 409, "noMatch"}, {aorta.ErrNoMatch, 409, "noMatch"}, {bodycomp.ErrNoMatch, 409, "noMatch"},
		{&spine.Refusal{Reason: spine.ReasonTooLarge, Message: "large"}, 413, "tooLarge"},
		{&aorta.Refusal{Reason: "noAorta", Message: "none"}, 422, "noAorta"},
		{&trunk.Refusal{Reason: "noTrunk", Message: "none"}, 422, "noTrunk"},
	} {
		got := &dicomError{}
		if !errors.As(dicomAnalysisError(c.err), &got) || got.status != c.status || got.detail["reason"] != c.reason || got.detail["message"] != got.message {
			t.Errorf("%v: %+v", c.err, got)
		}
	}
	if dicomAnalysisError(other) != other || dicomOfSeries("before", other) != other {
		t.Error("an error of the series is changed")
	}
	if dicomBodyCompareError(other, false) != other {
		t.Error("an error of a comparison is changed")
	}
	if got := (&dicomError{}); !errors.As(dicomBodyCompareError(bodycomp.ErrNoMatch, true), &got) || strings.Contains(got.message, "measure the spine") {
		t.Errorf("a spine that is there is asked for: %+v", got)
	}
}

// Work on masks ends with the request.
func TestDicomPartsOfAnEndedRequest(t *testing.T) {
	s := trunkServer(t)
	d, err := s.openDicomSeries(t.Context(), "docs", trunkBefore)
	if err != nil {
		t.Fatal(err)
	}
	mask, err := segment.NewMask(dicomDims(d.manifest))
	if err != nil {
		t.Fatal(err)
	}
	mask.Add(1, segment.Run{Row: 1, Start: 1, End: 5})
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	parts := []*dicomNewMask{newDicomPart(dicomMaskOfSpine, "L3", "spine-l3", mask, dicomAnalysedPart{})}
	if out, err := d.measureParts(ended, parts); !errors.Is(err, context.Canceled) || out != nil {
		t.Errorf("%v %v", out, err)
	}
}

func TestDicomAnalysisInput(t *testing.T) {
	in := &dicomAnalysisInput{meta: dicomMeta{}}
	for code, want := range map[string]string{"HFS": "supine", "FFP": "prone", "HFDL": "leftSideDown", "HFDR": "rightSideDown", "": "", "X": "", "HFQ": ""} {
		in.meta = dicomMeta{dicomMetaPosition: {code}}
		if got := in.position(); got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
	for stated, want := range map[string]any{"yes": true, "no": false, "": nil} {
		in.meta = dicomMeta{dicomMetaContrast: {stated}}
		got := in.contrastAgent()
		if (got == nil) != (want == nil) || got != nil && *got != want {
			t.Errorf("%q: %v", stated, got)
		}
	}
	// One slice away from an even stack without a note about it in the manifest.
	c := drawnTrunk{fat: 15}.series()
	m := &c.header
	m.Slices = c.slices
	d := &dicomSeries{manifest: m}
	m.Slices[3].ImagePosition[2] += 2
	if _, err := d.analysisVolume(); !errors.Is(err, errDicomNotEven) {
		t.Errorf("a slice out of place: %v", err)
	}
	m.Slices = m.Slices[:1]
	if _, err := d.analysisVolume(); !errors.Is(err, errDicomNotEven) {
		t.Errorf("one slice: %v", err)
	}
}

// What the store cannot give is an error, no wrong level.
func TestDicomAnalysisWithoutTheStore(t *testing.T) {
	s := trunkServer(t)
	for _, incomplete := range []string{"Left kidney", "Right kidney"} {
		s3StoreMask(t, s, "docs", trunkBefore, incomplete, func(slice, _, _ int) bool { return slice > 40 && slice < 60 })
	}
	doc, err := s.loadDocByRef("docs", trunkBefore+dicomMasksOf+"left-kidney", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaSeriesDigest] = []string{"old"}
	addTestDoc(t, s, "docs", doc.Key, dicomDocumentLang, "out of date", doc.Meta)
	err = s.readDicomSeries(t.Context(), "docs", trunkBefore, func(d *dicomSeries) error {
		in, err := s.newDicomAnalysisInput(d, "docs", dicomMeta{})
		if err != nil {
			return err
		}
		if err := in.findKidneyPoles(t.Context()); err != nil || len(in.kidneyPolesMm) != 1 {
			t.Errorf("a mask that is out of date must not count: %v %v", in.kidneyPolesMm, err)
		}
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if err := in.findKidneyPoles(gone); !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
		closeStorage(t, s, "docs")
		if err := in.findKidneyPoles(t.Context()); err == nil {
			t.Error("read from a closed database")
		}
		return nil
	})
	if err == nil {
		t.Error("the series is read again at the end, from a closed database")
	}
}
