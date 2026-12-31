package main

import (
	"context"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/review"
)

// The density at the place of a stone was raised before there was one that the
// threshold finds, and the review says so.
func TestDicomRaisedDensityBeforeAStone(t *testing.T) {
	stone := revBall(60, -20, -72, 3)
	for name, c := range map[string]struct {
		before []phantom.Ellipsoid
		more   string
		class  string
	}{
		"a faint precursor":         {[]phantom.Ellipsoid{stone}, "", review.StateRaised},
		"no precursor":              {nil, "", review.StateNotRaised},
		"one below what was wanted": {[]phantom.Ellipsoid{stone}, `,"raisedMinDifferenceHu":150`, review.StateNotRaised},
	} {
		s := dicomTestServer(t)
		revStoreOf(t, s, serKey, revFirst, phantom.Plain(), 5, 100, [3]float64{}, c.before...)
		second := revStore(t, s, regLater, revSecond, phantom.Plain(), 5, regMove, stone)
		a := revAsk(t, s, regLater, second, c.more)
		if len(a.FocusHistory) != 1 {
			t.Fatalf("%s: %+v", name, a.FocusHistory)
		}
		h := a.FocusHistory[0].Dates
		if h[0].Classification != c.class || h[0].State != review.StateAbsent || h[0].Focus != nil || h[1].Classification != dicomClassDetected {
			t.Errorf("%s: %+v %+v", name, h[0], h[0].Place)
		}
		p := h[0].Place
		if p == nil || p.FromDate != revSecond || register.Distance(p.CentreMm, register.Vec{60, -20, -72}) > p.Uncertainty["centreMm"].PlusMinus+1 ||
			p.RadiusMm <= 5 || len(p.Spheres) != 2 || p.ExpectedFalseMarkRate == nil || p.ExpectedFalseMarkRate.Trials < 20 || p.Tissue.Voxels == 0 {
			t.Errorf("%s: %+v", name, p)
		}
		if c.class == review.StateRaised && (p.Brightest == nil || p.Brightest.OffsetMm > 3+p.Brightest.Uncertainty["offsetMm"].PlusMinus) {
			t.Errorf("%s: %+v", name, p.Brightest)
		}
	}
}

// What cannot be measured says why.
func TestDicomPlacesThatCannotBeMeasured(t *testing.T) {
	s := dicomTestServer(t)
	first := revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 3))
	mask, err := s.loadDicomMask(t.Context(), "docs", first)
	if err != nil {
		t.Fatal(err)
	}
	q := revRequest(t, serKey, first)
	own, err := s.reviewOneDate(t.Context(), q, mask, "", true, revMemory(t))
	if err != nil {
		t.Fatal(err)
	}
	far := *own
	align := *own.align
	align.report = register.Report{Status: register.StatusRegistered, P95Mm: 7}
	far.align = &align
	turned := *own
	bad := *own.align
	bad.report.Status = register.StatusUnreliable
	turned.align = &bad
	filled := *own
	filled.foci.Contrast = review.ContrastEnhanced
	info := &mask.dicomMaskInfo
	dates := []*dicomReviewDate{
		{mask: info, seen: own, current: true}, {mask: info, seen: &far}, {mask: info, seen: &turned}, {mask: info, seen: &filled}, {mask: info, limit: "it is damaged"},
	}
	out, err := s.focusHistories(t.Context(), q, dates, revMemory(t))
	if err != nil || len(out) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	for i, want := range []string{"", "", review.ReasonResidual, review.ContrastEnhanced, "it is damaged"} {
		if at := out[0].Dates[i]; at.Reason != want || i > 1 && at.Classification != review.StateNotAssessable {
			t.Errorf("%d: %+v", i, at)
		}
	}
	// A residual of 7 mm leaves the place open, also from a date that has the
	// focus elsewhere.
	far.foci.List = nil
	out, err = s.focusHistories(t.Context(), q, dates[:2], revMemory(t))
	if err != nil || out[0].Dates[1].Classification != review.StateNotAssessable || out[0].Dates[1].Reason != review.ReasonResidual || out[0].Dates[1].Place != nil {
		t.Errorf("%+v %v", out, err)
	}
	revSweep(t, 1, func(ctx context.Context) error {
		memory := revMemory(t)
		defer memory.release()
		_, err := s.focusHistories(ctx, q, dates[:1], memory)
		return err
	})
	closeStorage(t, s, "docs")
	if _, err := s.focusHistories(t.Context(), q, dates[:1], revMemory(t)); err == nil {
		t.Error("no error without the data")
	}
}
