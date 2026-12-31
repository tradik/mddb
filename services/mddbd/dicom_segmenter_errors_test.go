package main

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"mddb/internal/novelty"
	"mddb/internal/segmenter"
	"mddb/internal/volume"
)

// smtLeaving calls do with a caller who leaves at every point in turn, until it
// stays long enough. An error on the way must be that it left.
func smtLeaving(t *testing.T, do func(ctx context.Context) error) {
	t.Helper()
	for asked := range int64(400) {
		ctx := &countingContext{Context: smtAlice(t)}
		ctx.left.Store(asked)
		err := do(ctx)
		if err == nil && ctx.left.Load() >= 0 {
			return
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("after %d: %v", asked, err)
		}
	}
	t.Fatal("it never ended")
}

func TestSegmenterCallerLeaves(t *testing.T) {
	s, m := smtServer(t)
	m.Dimension, m.Table[0].Vector = 1, []float32{1}
	smtLeaving(t, func(ctx context.Context) error {
		_, err := s.seriesToSegment(ctx, &dicomSegmenterRunRequest{Collection: "docs", Study: smtStudy})
		return err
	})
	r, result, digest := smtResult(t, s)
	smtLeaving(t, func(ctx context.Context) error { return r.store(ctx, 0, result, digest) })
	mask := r.job.Series[0].Masks[0].Key
	smtLeaving(t, func(ctx context.Context) error {
		_, err := s.describeStoredMask(ctx, "docs", mask, revMemory(t))
		return err
	})
	smtLeaving(t, func(ctx context.Context) error {
		_, err := s.modelVectors(ctx, "docs", mask)
		return err
	})
	smtLeaving(t, func(ctx context.Context) error {
		_, err := s.chooseDicomMask(ctx, &dicomMaskCurrentRequest{Collection: "docs", Mask: mask})
		return err
	})
	smtLeaving(t, func(ctx context.Context) error {
		_, _, err := s.storedModelOrgan(ctx, &dicomSegmentRequest{Collection: "docs", Key: serKey, Organ: "leftKidney"}, revMemory(t))
		return err
	})
}

// A structure at the end of the scan is marked in every answer about it.
func TestSegmenterMaskThatIsCutOff(t *testing.T) {
	s, m := smtServer(t)
	m.Label = func(slice, _, _ int, _ int16) uint8 {
		if slice == 0 {
			return 7
		}
		return 0
	}
	if job := smtRun(t, s, smtSeries); !job.Series[0].Masks[0].Incomplete {
		t.Errorf("%+v", job)
	}
	got := smtRefused(t, s, "/v1/dicom/segment", `{"collection":"docs",`+smtSeries+`,"organ":"leftKidney","prefer":"segmenter"}`, http.StatusCreated)
	if got["incomplete"] != true {
		t.Errorf("%v", got)
	}
}

// Between two series of a job, one may lose what allowed it to be sent.
func TestSegmenterSeriesThatChangedBefore(t *testing.T) {
	s, m := smtServer(t)
	r, _, _ := smtResult(t, s)
	sent := len(m.Received())
	smtMeta(t, s, serKey, map[string]string{dicomMetaBodyPart: "HEAD"})
	if err := r.series(smtAlice(t), 0); err == nil || len(m.Received()) != sent {
		t.Errorf("%v", err)
	}
	r.job.Series[0].Key = "dicom/none"
	if err := r.series(smtAlice(t), 0); !errors.Is(err, errDicomNoSeries) {
		t.Errorf("%v", err)
	}
	set := &novelty.Set{Space: &novelty.Space{Name: segmenter.Model{ID: "m"}.Space(1), StepMm: 1, CubeMm: 1}}
	if v := (&dicomVectors{set: set}); v.space() != dicomSourceSegmenter {
		t.Error(v.space())
	}
	// A series without a place, and no place for the work until the job is cancelled.
	if _, err := (&dicomSeries{manifest: &volume.Manifest{}}).modelMasks(smtAlice(t), nil, nil, dicomMadeByModel{}); err == nil {
		t.Error("the series has no geometry")
	}
	defer segFill(t, dicomSegmentPlaces, dicomMaxSegments)()
	gone, cancel := context.WithCancel(smtAlice(t))
	cancel()
	if _, err := (&dicomSeries{}).modelMasks(gone, nil, nil, dicomMadeByModel{}); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	var none *dicomFallback
	if own := errors.New("the disk"); none.explain(own) != own || (&dicomFallback{}).explain(own) != own {
		t.Error("an error of the server was changed")
	}
}
