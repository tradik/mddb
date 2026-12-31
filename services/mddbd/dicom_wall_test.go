package main

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bowel"
	"mddb/internal/spine"
	"mddb/internal/storage"
	"mddb/internal/wall"
)

func TestDicomWallAndBowelOfTheDrawnBelly(t *testing.T) {
	s := bellyServer(t)
	key := `"key":"` + bellyAfter + `"`
	w := anaAsk[dicomWallAnswer](t, s, "wall", key+`,"storeMasks":true`)
	if !w.SpineUsed || len(w.Wall.PlacesToReview) != 1 || w.StudyDate != "2025-01-09" || w.Disclaimer != dicomAnalysisDisclaimer {
		t.Fatalf("%+v", w)
	}
	if p := &w.Wall.PlacesToReview[0]; p.Kind != wall.KindWallOpening || p.Level != "L4" || !near(p.Centre.Mm[2], 95, 6) {
		t.Errorf("%+v", p)
	}
	place := bellyAfter + "/masks/analysis-wall-place-1"
	if want := []dicomWallMask{{0, place}}; !reflect.DeepEqual(w.Masks, want) {
		t.Errorf("%+v", w.Masks)
	}
	m, err := s.loadDicomMask(t.Context(), "docs", place)
	if err != nil || m.Method != dicomMaskOfWall || !strings.HasPrefix(m.Label, "Midline") && !strings.HasPrefix(m.Label, "Possible opening") || m.VoxelCount == 0 {
		t.Errorf("%+v %v", m, err)
	}

	b := anaAsk[dicomBowelAnswer](t, s, "bowel", key+`,"storeMasks":true`)
	if !b.SpineUsed || !b.WallUsed || len(b.OrgansUsed) != 0 || len(b.Bowel.PlacesToReview) != 1 || b.Bowel.PlacesToReview[0].Kind != bowel.KindOutsideGas || len(b.Bowel.Segments) != 1 {
		t.Fatalf("%+v", b)
	}
	if b.Masks == nil || b.Masks.Gas != bellyAfter+"/masks/analysis-bowel-gas" || b.Masks.GasOutsideBowel != bellyAfter+"/masks/analysis-gas-outside-bowel" || b.Masks.Outpouchings != "" ||
		!reflect.DeepEqual(b.Masks.Segments, []dicomBowelSegmentMask{{1, b.Bowel.Segments[0].Class, bellyAfter + "/masks/analysis-bowel-segment-1"}}) {
		t.Errorf("%+v", b.Masks)
	}

	pair := func() []any {
		return []any{anaAsk[dicomWallComparison](t, s, "wall/compare", bellyPair).Comparison, anaAsk[dicomBowelComparison](t, s, "bowel/compare", bellyPair).Comparison}
	}
	first := pair()
	if c := first[0].(*wall.Comparison); c.AlignedBy != wall.AlignedByVertebrae || len(c.Places) != 1 || c.Places[0].Status != wall.StatusBoth {
		t.Errorf("%+v", c)
	}
	onlyStored(t, func() {
		if !reflect.DeepEqual(pair(), first) {
			t.Error("a comparison of stored results differs from the first one")
		}
	})
}

// Options that find nothing leave none of the masks of before, except one a
// clinician decided about.
func TestDicomWallMasksAreReplaced(t *testing.T) {
	s := bellyServer(t)
	ask := func(options string) *dicomWallAnswer {
		return anaAsk[dicomWallAnswer](t, s, "wall", `"key":"`+bellyBefore+`","storeMasks":true`+options)
	}
	ask("")
	const none = `,"options":{"minOpeningMm":60}`
	left := func() int {
		masks, err := s.dicomMasksOf("docs", bellyBefore)
		if err != nil {
			t.Fatal(err)
		}
		return len(masks)
	}
	if w := ask(none); len(w.Masks) != 0 || left() != 0 {
		t.Errorf("%+v, %d masks left", w.Masks, left())
	}
	key := ask("").Masks[0].Key
	doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaReviewStatus] = []string{"confirmed"}
	addTestDoc(t, s, "docs", key, dicomDocumentLang, string(doc.ContentMD), doc.Meta)
	if ask(none); left() != 1 {
		t.Errorf("%d masks left, want the confirmed one", left())
	}
	doc.Meta[dicomMetaReviewStatus] = []string{dicomReviewCandidate}
	addTestDoc(t, s, "docs", key, dicomDocumentLang, string(doc.ContentMD), doc.Meta)
	nestBucket(t, s, "docs", "rev", append(storage.RevPrefix("docs", doc.ID), 'z'))
	if err := s.dropOldParts("docs", bellyBefore, dicomMaskOfWall, nil); err == nil || left() != 1 {
		t.Errorf("a mask that could not be deleted: %v, %d left", err, left())
	}
	closeStorage(t, s, "docs")
	if err := s.dropOldParts("docs", bellyBefore, dicomMaskOfWall, nil); err == nil {
		t.Error("masks dropped from a closed database")
	}
}

func TestDicomBowelTakesTheOrgans(t *testing.T) {
	s := bellyServer(t)
	in := func(slice, row, col int) bool { return slice > 40 && slice < 60 && row < 40 && col < 40 }
	s3StoreMask(t, s, "docs", bellyBefore, "Liver", in)
	s3StoreMask(t, s, "docs", bellyBefore, "Gallbladder", in)
	broken := s3StoreMask(t, s, "docs", bellyBefore, "Spleen", in)
	doc, err := s.loadDocByRef("docs", broken, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaSeriesDigest] = []string{"old"}
	addTestDoc(t, s, "docs", broken, dicomDocumentLang, "", doc.Meta)
	defer fullResults(t, 0)()
	original, originalWall := analyseBowel, analyseWall
	var got bowel.Input
	var ofWall wall.Options
	analyseWall = func(ctx context.Context, in wall.Series, o wall.Options) (*wall.Wall, error) {
		ofWall = o
		return originalWall(ctx, in, o)
	}
	analyseBowel = func(ctx context.Context, in bowel.Input, o bowel.Options) (*bowel.Bowel, error) {
		got = in
		return original(ctx, in, o)
	}
	ask := func() []string { return anaAsk[dicomBowelAnswer](t, s, "bowel", `"key":"`+bellyBefore+`"`).OrgansUsed }
	if used := ask(); !reflect.DeepEqual(used, []string{"liver"}) || got.Liver == nil || got.Spleen != nil || got.PatientPosition != "HFS" || got.Wall == nil {
		t.Errorf("%v %+v", used, got)
	}
	if ofWall.PatientPosition != "HFS" {
		t.Errorf("the wall got the position %q", ofWall.PatientPosition)
	}
	if kept := notRejected([]dicomMaskInfo{{Key: "a", ReviewStatus: dicomReviewRejected}, {Key: "b", ReviewStatus: dicomReviewCandidate}}); len(kept) != 1 || kept[0].Key != "b" {
		t.Errorf("%+v", kept)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", bellyBefore)
	if err != nil {
		t.Fatal(err)
	}
	closeStorage(t, s, "docs")
	if _, _, err := (&dicomAnalysisInput{s: s, collection: "docs", series: d}).useOrgans(t.Context()); err == nil {
		t.Error("masks read from a closed database")
	}
}

func TestDicomWallRefusals(t *testing.T) {
	segHurry(t)
	s := bellyServer(t)
	defer fullResults(t, 0)()
	of := func(key string) string { return `"key":"` + key + `"` }
	uneven := drawnTrunk{fat: 15}.series()
	uneven.slices[50].ImagePosition[2] += 1.4
	uneven.store(t, s, "docs", "dicom/77/1")
	drawnTrunk{fat: 15}.store(t, s, "dicom/78/1", "2025-06-10", "S8")
	for _, p := range []*Permission{{Username: "nobby", Collection: "docs", Read: true}, {Username: "nobby", Collection: "*"}} {
		if err := s.AuthManager.SetPermission(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"wall", "bowel"} {
		compare := path + "/compare"
		anaRefused(t, anaCall(t, s, path, `"key":""`), http.StatusBadRequest, "")
		anaRefused(t, anaCall(t, s, path, of("dicom/none/1")), http.StatusNotFound, "")
		anaRefused(t, anaCall(t, s, path, of("dicom/77/1")), http.StatusUnprocessableEntity, spine.ReasonGeometry)
		for _, pair := range [][2]string{{"", bellyAfter}, {bellyAfter, bellyBefore}, {bellyBefore, "dicom/78/1"}} {
			anaRefused(t, anaCall(t, s, compare, `"beforeKey":"`+pair[0]+`","afterKey":"`+pair[1]+`"`), http.StatusBadRequest, "")
		}
		if body := anaRefused(t, anaCall(t, s, compare, `"beforeKey":"`+bellyBefore+`","afterKey":"dicom/77/1"`), 422, spine.ReasonGeometry); body["series"] != "after" {
			t.Errorf("%s: %v", compare, body)
		}
		dicomAnalyses.forget("")
		fresh := of(bellyBefore) + `,"options":{"maxSliceMm":` + map[string]string{"wall": "7", "bowel": "4"}[path] + `}`
		for _, limit := range []func() func(){
			func() func() { return segFill(t, dicomSegmentPlaces, dicomMaxSegments) },
			func() func() { return segFill(t, dicomMaskMemory, dicomMaskMemoryBytes) },
		} {
			free := limit()
			rec := anaCall(t, s, path, fresh)
			free()
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" {
				t.Errorf("%s with nothing free: %d %s", path, rec.Code, rec.Body)
			}
		}
		for more, want := range map[string]int{"": http.StatusOK, `,"storeMasks":true`: http.StatusForbidden} {
			rec := owuiCall(s, &JWTClaims{Username: "nobby"}, http.MethodPost, "/v1/dicom/"+path, strings.NewReader(`{"collection":"docs",`+of(bellyBefore)+more+`}`),
				map[string]string{"Content-Type": "application/json"})
			if rec.Code != want {
				t.Errorf("%s%s of a reader: %d %s", path, more, rec.Code, rec.Body)
			}
		}
	}
	// Results without a landmark in common.
	analyseWall = func(context.Context, wall.Series, wall.Options) (*wall.Wall, error) { return &wall.Wall{}, nil }
	analyseBowel = func(context.Context, bowel.Input, bowel.Options) (*bowel.Bowel, error) { return &bowel.Bowel{}, nil }
	for path, options := range map[string]string{"wall": `{"maxSliceMm":6}`, "bowel": `{"maxSliceMm":3}`} {
		anaRefused(t, anaCall(t, s, path+"/compare", bellyPair+`,"options":`+options), http.StatusConflict, "noMatch")
	}
	analyseWall, analyseBowel = wall.Analyse, bowel.Analyse
	for path, options := range map[string]string{"wall": `{"minOpeningMm":-1}`, "bowel": `{"minLevels":-1}`} {
		body := anaRefused(t, anaCall(t, s, path, of(bellyBefore)+`,"options":`+options), http.StatusBadRequest, "")
		if text := body["error"].(string); strings.Contains(text, path+": ") || strings.Contains(text, "invalid options") {
			t.Errorf("%s: %s", path, text)
		}
	}
}

// What an analysis needs first is made once, and left out when the series does not
// allow it.
func TestDicomAnalysisThatIsMadeFirst(t *testing.T) {
	s := bellyServer(t)
	runs, result := 0, error(&spine.Refusal{Reason: spine.ReasonTooLarge, Message: "large"})
	first := func(ctx context.Context, key string) error {
		return makeFirst(ctx, s, "docs", key, dicomAnalyser[spine.Spine]{
			kind: dicomAnalysisSpine, options: spine.Options{}, prepare: func(context.Context, *dicomAnalysisInput) error { return nil }, bytes: func(*dicomAnalysisInput) int64 { return 1 },
			run: func(context.Context, *dicomAnalysisInput) (*spine.Spine, []*dicomNewMask, error) {
				runs++
				return nil, nil, result
			},
		})
	}
	for range 2 {
		if err := first(t.Context(), bellyBefore); err != nil || runs != 1 {
			t.Errorf("%v after %d runs", err, runs)
		}
	}
	other := errors.New("other")
	if result = other; !errors.Is(first(t.Context(), bellyAfter), other) {
		t.Error("another error is passed over")
	}
	if err := first(t.Context(), "dicom/none/1"); err != nil {
		t.Errorf("the analysis itself says that there is no series: %v", err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if err := first(ended, bellyAfter); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

// Without a wall the bowel is still measured, and a request that ended measures
// nothing.
func TestDicomBowelWithoutAWall(t *testing.T) {
	s := bellyServer(t)
	original := analyseWall
	defer func() { analyseWall = original }()
	analyseWall = func(context.Context, wall.Series, wall.Options) (*wall.Wall, error) {
		return nil, &wall.Refusal{Reason: wall.ReasonNoLayer, Message: "no layer"}
	}
	if _, known, err := s.measureBowel(t.Context(), "docs", bellyBefore, bowel.Options{}, false); err != nil || known.WallUsed {
		t.Errorf("%+v %v", known, err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := s.measureBowel(ended, "docs", bellyAfter, bowel.Options{}, false); !errors.Is(err, context.Canceled) {
		t.Errorf("bowel: %v", err)
	}
	if _, err := s.measureWall(ended, "docs", bellyAfter, wall.Options{}, false); !errors.Is(err, context.Canceled) {
		t.Errorf("wall: %v", err)
	}
}

// Masks that take more memory than those of an import are refused.
func TestDicomBowelWithTooManyMasks(t *testing.T) {
	s := bellyServer(t)
	original := analyseBowel
	defer func() { analyseBowel = original }()
	analyseBowel = func(ctx context.Context, in bowel.Input, o bowel.Options) (*bowel.Bowel, error) {
		b, err := original(ctx, in, o)
		if err == nil {
			whole := bowel.Segment{Box: bowel.Box{Slices: bowel.Range{End: 1 << 15}}}
			b.Segments = append(b.Segments, slices.Repeat([]bowel.Segment{whole}, 40)...)
		}
		return b, err
	}
	anaRefused(t, anaCall(t, s, "bowel", `"key":"`+bellyBefore+`","storeMasks":true`), http.StatusRequestEntityTooLarge, "tooLarge")
}
