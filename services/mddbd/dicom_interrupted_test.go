package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"mddb/internal/review"
	"mddb/internal/stats"
)

// Reviews, reports and explanations end between any two steps: the client left,
// the time is up, or the data went away.

func TestReviewInterrupted(t *testing.T) {
	s, _, a := expServer(t)
	mask := regLater + dicomMasksOf + "left-kidney"
	revSweep(t, 1, func(ctx context.Context) error {
		q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: mask}
		if err := q.validate(); err != nil {
			t.Fatal(err)
		}
		_, err := s.reviewDicomMask(ctx, q)
		return err
	})
	revSweep(t, 1, func(ctx context.Context) error {
		centre := a.DenseFoci[0].Centre
		q := &dicomSegmentRequest{Collection: "docs", Key: regLater, Focus: &dicomFocusRequest{Mask: mask, Centre: &centre}}
		if err := q.validate(); err != nil {
			t.Fatal(err)
		}
		memory := &dicomMemory{}
		defer memory.release()
		_, err := s.extractFocus(ctx, q, memory)
		return err
	})
	revSweep(t, 7, func(ctx context.Context) error {
		study, err := s.loadDicomStudyDoc(t.Context(), "docs", expStudy)
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.measureStudy(ctx, "docs", study, "", nil, dicomReferenceChoice{})
		return err
	})
}

func TestReportTakesTooLong(t *testing.T) {
	s, _, _ := expServer(t)
	study, err := s.loadDicomStudyDoc(t.Context(), "docs", expStudy)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadlineCause(asContext(&JWTClaims{Username: "alice"}), time.Now().Add(-time.Second), errDicomReportTooLong)
	defer cancel()
	if _, err := s.studyReport(ctx, "docs", study, "", nil, dicomReferenceChoice{}); !errors.Is(err, errDicomReportTooLong) {
		t.Errorf("%v", err)
	}
}

// A report waits for a place among the reviews, and says so when none gets free.
func TestReportFindsNoPlaceForAReview(t *testing.T) {
	s, _, _ := expServer(t)
	release, err := takeDicomShare(t.Context(), dicomSegmentPlaces, dicomMaxSegments)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if rec := repCall(s, ""); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// The series of a review can be deleted before the report describes it.
func TestReportedSeriesIsGone(t *testing.T) {
	s, _, _ := expServer(t)
	if _, err := s.reportedSeries(t.Context(), "docs", &dicomReport{}, &dicomReviewAnswer{Key: "dicom/none"}); !errors.Is(err, errDicomNoSeries) {
		t.Errorf("no document: %v", err)
	}
	s.deleteVolume("docs", mskDocID(regLater))
	if _, err := s.reportedSeries(t.Context(), "docs", &dicomReport{}, &dicomReviewAnswer{Key: regLater}); err == nil {
		t.Error("a series without pixels was described")
	}
}

func TestApproveWhenTheStudyIsGone(t *testing.T) {
	s, _, _ := expServer(t)
	draft := expMade(t, s, "").Explanation.Key
	if err := s.deleteDocumentInternal("docs", expStudy, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	ctx := asContext(&JWTClaims{Username: "alice"})
	if _, err := s.dicomApprove(ctx, &dicomApproveRequest{"docs", draft, "Text."}); !errors.Is(err, errDicomNoStudy) {
		t.Errorf("%v", err)
	}
	if _, err := s.putExplanation(ctx, "docs", expStudy, "a", dicomExplanationDraft, dicomMeta{}, "Text."); !errors.Is(err, errDicomNoStudy) {
		t.Errorf("%v", err)
	}
	if _, err := s.putExplanation(ctx, "role:x", regLater, "a", dicomExplanationDraft, dicomMeta{}, "Text."); err == nil {
		t.Error("an explanation without a study was stored")
	}
}

// A write the database refuses is an error of the request.
func TestExplanationIsNotStored(t *testing.T) {
	s, _, _ := expServer(t)
	key := strings.Repeat("k", 1<<16) // longer than a key may be
	if _, err := s.putExplanation(t.Context(), "docs", expStudy, key, dicomExplanationDraft, dicomMeta{}, "Text."); err == nil || errors.Is(err, errDicomNoStudy) {
		t.Errorf("%v", err)
	}
}

func TestWidestError(t *testing.T) {
	even := stats.Combine(0, stats.Term{Source: stats.SourceNoise, PlusMinus: 5})
	if widest(even) != even {
		t.Error("an error that is the same on both sides was changed")
	}
	low := &stats.Uncertainty{PlusMinus: 5, Bias: "valueTooLow", Interval: &stats.Interval{Low: 95, High: 120}}
	if got := widest(low); got.PlusMinus != 20 {
		t.Errorf("%+v", got)
	}
}

func TestShapeWithoutASurface(t *testing.T) {
	s, _, _ := expServer(t)
	mask, err := s.loadDicomMask(t.Context(), "docs", regLater+dicomMasksOf+"left-kidney")
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.openDicomSeries(t.Context(), "docs", regLater)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := d.dicomFrame()
	if err != nil {
		t.Fatal(err)
	}
	if got := newDicomShape(&review.Structure{}, mask, frame); got.Uncertainty != nil || got.Sphericity != 0 || got.ExtentMm[0] == 0 {
		t.Errorf("%+v", got)
	}
}
