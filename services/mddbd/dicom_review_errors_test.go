package main

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"mddb/internal/imgcompare"
	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// countingContext ends the work after some of its checks, so that every step
// is once the one that is stopped.
type countingContext struct {
	context.Context

	left atomic.Int64
}

func (c *countingContext) Err() error {
	if c.left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

// revMemory is released at the end of the test, as the functions that share it
// leave that to their caller.
func revMemory(t *testing.T) *dicomMemory {
	t.Helper()
	memory := &dicomMemory{}
	t.Cleanup(memory.release)
	return memory
}

// sweepStep is how many more checks the next run of a sweep gets.
func sweepStep(step, checks, part int64) int64 {
	if raceEnabled {
		return max(1, checks)
	}
	return step + checks/part
}

// revSweep runs the work with 0, 1, 2 … checks until it ends by itself. A few
// steps that check for every slice need not all be tried. The race detector makes
// the work ten times as slow and gains nothing from the same work stopped a step
// later, so under it the number of checks doubles.
func revSweep(t *testing.T, step int64, run func(context.Context) error) {
	t.Helper()
	base := asContext(&JWTClaims{Username: "alice"})
	for checks := int64(0); ; checks += sweepStep(step, checks, 12) {
		ctx := &countingContext{Context: base}
		ctx.left.Store(checks)
		err := run(ctx)
		if err == nil {
			return
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("after %d checks: %v", checks, err)
		}
	}
}

func revKidneys(t *testing.T) (s *Server, first, second string) {
	t.Helper()
	s = dicomTestServer(t)
	for key, date := range map[string]string{serKey: revFirst, regLater: revSecond} {
		c := phaCT(phantom.Plain(), phantom.Supine)
		c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = date, "S1", "dicom/"+date
		c.store(t, s, "docs", key)
		phaOrgan(t, s, key, locate.LeftKidney)
	}
	return s, dicomMaskKey(serKey, "left-kidney"), dicomMaskKey(regLater, "left-kidney")
}

func TestDicomReviewStopsAtEveryStep(t *testing.T) {
	s, first, second := revKidneys(t)
	phaOrgan(t, s, regLater, locate.RightKidney)
	other := phaCT(phantom.Plain(), phantom.Supine)
	other.meta[dicomMetaSubjectID] = "S2"
	other.store(t, s, "docs", "dicom/71/1")
	phaOrgan(t, s, "dicom/71/1", locate.LeftKidney)
	q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: second, Reference: first, Novelty: &dicomNoveltyRequest{ReferenceCollection: "docs"}}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	s.Mode = ModeRead // so that every run makes the vectors
	revSweep(t, 1, func(ctx context.Context) error {
		dicomFits = dicomFitCache{}
		_, err := s.reviewDicomMask(ctx, q)
		return err
	})
}

// The extraction of a focus and the comparison of two of them end with their
// context too, and give the memory back.
func TestDicomFocusStopsAtEveryStep(t *testing.T) {
	s := dicomTestServer(t)
	first := revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 2))
	second := revStore(t, s, regLater, revSecond, phantom.Plain(), -90, regMove, revBall(60, -20, -68, 3))
	revExtract(t, s, serKey, first, &revAsk(t, s, serKey, first, "").DenseFoci[0], "")
	f := revAsk(t, s, regLater, second, "").DenseFoci[0]
	// A focus lies on its own organ as it is.
	focus := dicomMaskKey(serKey, "left-kidney-focus-1")
	defer func() { // and nowhere without it
		if err := s.deleteDocumentInternal("docs", first, dicomDocumentLang); err != nil {
			t.Fatal(err)
		}
		if _, err := s.alignStoredMask(t.Context(), "docs", focus, second); !errors.Is(err, errDicomFocusAlone) {
			t.Errorf("%v", err)
		}
	}()
	if a, err := s.alignStoredMask(t.Context(), "docs", focus, first); err != nil || a.report.Status != register.StatusIdentity {
		t.Errorf("%+v %v", a, err)
	}
	revSweep(t, 5, func(ctx context.Context) error {
		dicomFits = dicomFitCache{}
		req := &dicomSegmentRequest{Collection: "docs", Key: regLater, Focus: &dicomFocusRequest{Mask: second, Centre: &f.Centre}}
		if err := req.validate(); err != nil {
			t.Fatal(err)
		}
		memory := revMemory(t)
		defer memory.release()
		_, err := s.extractFocus(ctx, req, memory)
		return err
	})
	revExtract(t, s, regLater, second, &f, "")
	revSweep(t, 5, func(ctx context.Context) error {
		dicomFits = dicomFitCache{}
		req := &dicomCompareRequest{Collection: "docs", Series: []string{serKey, regLater}, Label: "Left kidney focus 1"}
		if err := req.validate(); err != nil {
			t.Fatal(err)
		}
		_, err := s.dicomCompare(ctx, req)
		return err
	})
	if !dicomMaskMemory.TryAcquire(dicomMaskMemoryBytes) {
		t.Fatal("memory was kept")
	}
	dicomMaskMemory.Release(dicomMaskMemoryBytes)
}

// Series that changed, or that a review cannot measure, refuse with a reason.
func TestDicomReviewOfUnusableSeries(t *testing.T) {
	s, first, later := revKidneys(t)
	memory := revMemory(t)
	defer memory.release()
	cube := func(slice, row, col int) bool { return slice < 20 && row > 20 && row < 40 && col > 20 && col < 40 }
	uneven, plain := phaCT(phantom.Plain(), phantom.Supine), phaCT(phantom.Plain(), phantom.Supine)
	uneven.slices[7].ImagePosition[2] += 4
	uneven.meta[dicomMetaSubjectID], plain.meta[dicomMetaSubjectID], plain.header.Modality = "S1", "S1", "MR"
	uneven.store(t, s, "docs", "dicom/81/1")
	plain.store(t, s, "docs", "dicom/82/1")
	for _, key := range []string{"dicom/81/1", "dicom/82/1"} {
		var refused *dicomError
		mask := s3StoreMask(t, s, "docs", key, "Left kidney", cube)
		_, errVectors := s.maskVectors(t.Context(), "docs", mask, true, memory)
		_, errReview := s.dicomReview(t.Context(), revRequest(t, key, mask))
		_, errRegion := s.dicomRegion(t.Context(), &dicomRegionRequest{Collection: "docs", Key: key, Mask: mask, Spacing: new(4.0), Size: 16, Content: dicomRegionHU})
		loaded, err := s.loadDicomMask(t.Context(), "docs", mask)
		if err != nil {
			t.Fatal(err)
		}
		_, _, errTissue := s.tissueOf(t.Context(), "docs", loaded, memory)
		for i, err := range []error{errVectors, errReview, errRegion, errTissue} {
			if !errors.As(err, &refused) {
				t.Errorf("%s, %d: %v", key, i, err)
			}
		}
	}
	// The series of the reference, then of the mask, gets other slices.
	moved := phaCT(phantom.Plain(), phantom.Supine)
	moved.slices = moved.slices[1:]
	region := func(want error) {
		t.Helper()
		req := &dicomRegionRequest{Collection: "docs", Key: regLater, Mask: later, Reference: first, Spacing: new(4.0)}
		if err := req.validate(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.dicomRegion(t.Context(), req); err == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
	moved.storePixels(t, s, "docs", mskDocID(serKey))
	region(nil)
	s.deleteVolume("docs", mskDocID(serKey))
	region(nil)
	moved.storePixels(t, s, "docs", mskDocID(regLater))
	region(nil)
	if _, err := s.dicomReview(t.Context(), revRequest(t, regLater, later)); err == nil {
		t.Error("a mask of other slices was reviewed")
	}
}

// The sets of a comparison by vectors end with their context, and leave out
// what cannot be used.
func TestDicomNoveltySetsStop(t *testing.T) {
	s, first, later := revKidneys(t)
	phaOrgan(t, s, regLater, locate.RightKidney)
	q := revRequest(t, regLater, later)
	q.Novelty = &dicomNoveltyRequest{}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	s.Mode = ModeRead
	mine, err := s.maskVectors(t.Context(), "docs", later, true, revMemory(t))
	if err != nil {
		t.Fatal(err)
	}
	dates := []*dicomReviewDate{{mask: &dicomMaskInfo{Key: first}}, {mask: mine.mask, current: true}}
	for _, fill := range []func(context.Context, *noveltyGroup, *dicomMemory) error{
		func(ctx context.Context, g *noveltyGroup, m *dicomMemory) error {
			return s.priorVectors(ctx, q, g, mine, dates, m)
		},
		func(ctx context.Context, g *noveltyGroup, m *dicomMemory) error {
			return s.contralateralVectors(ctx, q, g, mine, m)
		},
	} {
		revSweep(t, 1, func(ctx context.Context) error {
			memory, g := revMemory(t), &noveltyGroup{}
			defer memory.release()
			err := fill(ctx, g, memory)
			if err == nil && len(g.vectors) != 1 {
				t.Errorf("%+v", g)
			}
			return err
		})
	}
	revSweep(t, 1, func(ctx context.Context) error {
		memory := revMemory(t)
		defer memory.release()
		_, err := s.noveltyReview(ctx, q, &dicomReviewed{mask: mine.mask, kind: review.Kidney, align: &dicomAlignment{own: mine.frame}}, dates, memory)
		return err
	})
	g := &noveltyGroup{}
	dates[0].mask.Key = first + "-gone"
	if err := s.priorVectors(t.Context(), q, g, mine, dates, revMemory(t)); err != nil || g.reason != noveltyNotLaid {
		t.Errorf("%+v %v", g, err)
	}
	if _, err := s.noveltyReview(t.Context(), q, &dicomReviewed{mask: dates[0].mask}, dates, revMemory(t)); !errors.Is(err, errDicomNoMask) {
		t.Errorf("%v", err)
	}
}

func revRequest(t *testing.T, key, mask string) *dicomReviewRequest {
	t.Helper()
	q := &dicomReviewRequest{Collection: "docs", Key: key, Mask: mask}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	return q
}

func TestDicomCompareOutlinesAreBounded(t *testing.T) {
	s, first, later := revKidneys(t)
	d := &dicomSelection{}
	for key, mask := range map[string]string{serKey: first, regLater: later} {
		info, err := s.loadDicomMask(t.Context(), "docs", mask)
		if err != nil {
			t.Fatal(err)
		}
		d.series = append(d.series, &dicomCompared{point: imgcompare.Series{Key: key}, masks: []dicomMaskInfo{info.dicomMaskInfo}})
	}
	if caveats, err := s.compareOutlines(t.Context(), "docs", d, nil); err != nil || caveats != nil {
		t.Errorf("without a baseline: %v %v", caveats, err)
	}
	points := make([]imgcompare.Point, dicomMaxOutlines+2)
	for i := range points {
		points[i].SeriesKey, points[i].Baseline = regLater, i == 0
	}
	points[0].SeriesKey = serKey
	caveats, err := s.compareOutlines(t.Context(), "docs", d, points)
	if err != nil || len(caveats) != 2 || points[1].Outline != nil || points[2].Outline == nil {
		t.Errorf("%v %v", caveats, err)
	}
	// Two different organs do not lie on each other, and no places are named.
	spleen := phaOrgan(t, s, regLater, locate.Spleen).Key
	if a, err := s.alignStoredMask(t.Context(), "docs", spleen, first); err != nil || a.report.Status != register.StatusUnreliable || len(a.outline.Grown.Places) != 0 {
		t.Errorf("%+v %v", a, err)
	}
	s.deleteVolume("docs", mskDocID(regLater))
	if _, err = s.alignStoredMask(t.Context(), "docs", later, first); err == nil {
		t.Error("a mask was laid without its series")
	}
}

func TestDicomReviewWithoutItsData(t *testing.T) {
	s, first, second := revKidneys(t)
	q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: second}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	// A date whose pixels are gone is kept, with the reason.
	doc, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	s.deleteVolume("docs", doc.ID)
	a, err := s.dicomReview(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Dates) != 2 || len(a.Caveats) < 5 || len(a.FocusHistory) != 0 {
		t.Errorf("%+v", a)
	}
	mask, err := s.loadDicomMask(t.Context(), "docs", second)
	if err != nil {
		t.Fatal(err)
	}
	// A mask without a subject has no other dates.
	alone := mask.dicomMaskInfo
	alone.subject = ""
	if dates, err := s.masksOfDates("docs", &alone); err != nil || len(dates) != 1 {
		t.Errorf("%v %v", dates, err)
	}
	if foci, err := s.fociOf("docs", &alone); err != nil || len(foci) != 0 {
		t.Errorf("%v %v", foci, err)
	}
	focus := &dicomMaskFocus{ParentMask: "none"}
	if _, ok, err := s.focusPlace(t.Context(), "docs", focus, &alone); ok || err != nil {
		t.Errorf("%v %v", ok, err)
	}
	if focus.ParentMask = first; first != "" {
		if _, ok, err := s.focusPlace(t.Context(), "docs", focus, &mask.dicomMaskInfo); ok || err != nil {
			t.Errorf("%v %v", ok, err)
		}
	}
	closeStorage(t, s, "docs")
	own := &dicomReviewed{mask: &mask.dicomMaskInfo}
	_, errDates := s.reviewDates(t.Context(), q, own, revMemory(t))
	_, errAlone := s.reviewDates(t.Context(), q, &dicomReviewed{mask: &alone}, revMemory(t))
	_, errLabel := s.focusLabel(t.Context(), "docs", &mask.dicomMaskInfo, focus.CentreMm)
	_, _, errPlace := s.focusPlace(t.Context(), "docs", focus, &mask.dicomMaskInfo)
	mine := &dicomVectors{mask: &mask.dicomMaskInfo}
	q.Novelty = &dicomNoveltyRequest{ReferenceCollection: "docs"}
	for i, err := range []error{
		errDates, errAlone, errLabel, errPlace, s.nameStoredFoci("docs", own.mask, make([]dicomDenseFocus, 1)),
		s.contralateralVectors(t.Context(), q, &noveltyGroup{}, mine, revMemory(t)),
		s.referenceVectors(t.Context(), q, &noveltyGroup{}, mine, revMemory(t)),
	} {
		if !errors.Is(err, errDicomDocumentRead) {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func TestDicomReviewAnswerIsBounded(t *testing.T) {
	q := &dicomReviewRequest{}
	if err := checkDenseLimits(&q.DenseMinHu, &q.DenseMinVoxels); err != nil {
		t.Fatal(err)
	}
	q.MinZ, q.MinVolumeMl, q.MinVolumeChangePercent, q.MinMeanChangeHu = new(3.0), new(0.2), new(10.0), new(10.0)
	q.RaisedMinZ, q.RaisedMinDifferenceHu = new(3.0), new(20.0)
	own := &dicomReviewed{mask: &dicomMaskInfo{}, candidates: make([]review.Candidate, dicomReviewMaxListed+1)}
	a := q.answer(own, nil, nil)
	if len(a.Candidates) != dicomReviewMaxListed || a.CandidatesTotal != dicomReviewMaxListed+1 || len(a.Caveats) != 3 {
		t.Errorf("%d of %d, %v", len(a.Candidates), a.CandidatesTotal, a.Caveats)
	}
}

func revErrors(volumeMm3, meanHu float64) dicomMaskErrors {
	return dicomMaskErrors{volumeMm3: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: volumeMm3}),
		meanHu: stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: meanHu})}
}

func TestDicomReviewChanges(t *testing.T) {
	q := &dicomReviewRequest{MinVolumeChangePercent: new(10.0), MinMeanChangeHu: new(10.0)}
	date := func(ml, hu float64, kernel, organ string) *dicomReviewDate {
		d := &dicomReviewDate{mask: &dicomMaskInfo{VolumeMm3: new(1000 * ml), MeanHu: hu, Organ: organ, Errors: revErrors(50, 3)}}
		d.series.Modality, d.series.Kernel, d.series.Calibrated, d.series.CoverageMm = "CT", kernel, true, 100*ml
		return d
	}
	for name, c := range map[string]struct {
		before, after *dicomReviewDate
		flagged       int
		limits        bool
	}{
		"both grow":           {date(1, 10, "A", "liver"), date(2, 40, "A", "liver"), 2, false},
		"little changes":      {date(1, 10, "A", "liver"), date(1.05, 15, "A", "liver"), 0, false},
		"another kernel":      {date(1, 10, "A", "liver"), date(2, 40, "B", "liver"), 0, true},
		"another scan length": {date(1, 10, "A", ""), date(2, 40, "A", ""), 0, true},
	} {
		if got := q.change(c.before, c.after); len(got.Flagged) != c.flagged || (len(got.Limits) > 0) != c.limits || *got.VolumePercent <= 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A change that reaches the limit and lies within the error is no change.
	rough := date(2, 40, "A", "liver")
	rough.mask.Errors = revErrors(1500, 40)
	got := q.change(date(1, 10, "A", "liver"), rough)
	if len(got.Flagged) != 0 || len(got.Within) != 3 || got.Beyond["volumePercent"] || got.Uncertainty["volumeDifferenceMl"].PlusMinus < 1.5 {
		t.Errorf("%+v", got)
	}
	old := date(2, 40, "A", "liver")
	old.mask.Errors = dicomMaskErrors{}
	if got := q.change(date(1, 10, "A", "liver"), old); len(got.Flagged) != 0 || !slices.Contains(got.Limits, dicomLimitNoError) || len(got.Beyond) != 0 {
		t.Errorf("%+v", got)
	}
	cut := date(2, 40, "A", "liver")
	cut.mask.Incomplete = true
	if got := q.change(date(1, 10, "A", "liver"), cut); len(got.Flagged) != 1 || got.Flagged[0] != "meanHu" || got.Limits[0] != dicomLimitCutOff {
		t.Errorf("%+v", got)
	}
}
