package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"mddb/internal/segmenter"
)

// The way of a job of the segmentation model through its series. How one starts is in
// dicom_segmenter_start.go, what is sent of a series in dicom_segmenter_outgoing.go.

// dicomSegmenterRun works on one job, one series after the other.
type dicomSegmenterRun struct {
	s                 *Server
	client            *segmenter.Client
	job               *dicomSegmenterJob
	allowRecognizable bool
}

func (r *dicomSegmenterRun) work(ctx context.Context) {
	for i := range r.job.Series {
		if r.job.Series[i].State != dicomSeriesWaiting { // nobody else changes it
			continue
		}
		err := r.series(ctx, i)
		if ctx.Err() != nil {
			break
		}
		r.change(i, func(series *dicomSegmenterSeries) {
			series.State, series.Progress = dicomJobDone, nil
			if err != nil {
				series.State = dicomJobFailed
				series.Reason, series.Message = segmenterFailure(err)
			}
		})
	}
	r.s.segmenterJobs.finish(r.job)
}

// segmenterFailure is the text of an error for the job. The log has the detail of
// one that is no refusal, as for a request.
func segmenterFailure(err error) (reason, message string) {
	refused, ok := errors.AsType[*dicomError](err)
	if !ok {
		return "internal", "internal error"
	}
	return refused.reason(), refused.message
}

func (r *dicomSegmenterRun) change(i int, fn func(*dicomSegmenterSeries)) {
	r.s.segmenterJobs.change(func() { fn(&r.job.Series[i]) })
}

// series sends one series and stores the result.
func (r *dicomSegmenterRun) series(ctx context.Context, i int) error {
	ctx, note := withDicomSubjectNote(ctx)
	key := r.job.Series[i].Key
	doc, err := r.s.loadDicomSeriesDoc(ctx, r.job.Collection, key)
	if err != nil {
		return err
	}
	var result *segmenter.Result
	digest := ""
	err = r.s.readDicomSeries(ctx, r.job.Collection, key, func(d *dicomSeries) error {
		// Asked again: the series or the document may have changed since.
		volume, err := r.s.outgoingVolume(d, dicomCode(first(doc.Meta[dicomMetaBodyPart])), r.allowRecognizable)
		if err != nil {
			return err
		}
		digest = dicomSeriesDigest(d.manifest)
		r.change(i, func(series *dicomSegmenterSeries) { series.State = dicomSeriesSending })
		r.s.auditDicomSending(ctx, r.job.Collection, key, note.subject(), r.client.Host())
		result, err = r.client.Segment(ctx, volume, func(p segmenter.Progress) {
			r.change(i, func(series *dicomSegmenterSeries) { series.State, series.Progress = p.State, p.Fraction })
		})
		return dicomSegmenterError(err)
	})
	if err != nil {
		return err
	}
	r.change(i, func(series *dicomSegmenterSeries) {
		series.State, series.Progress, series.Model, series.VectorDimension = dicomSeriesStoring, nil, &result.Model, result.Dimension
	})
	return r.store(ctx, i, result, digest)
}

// dicomSegmenterPatience is the pause of a job that finds no memory or no place.
// A variable only so that a test need not wait.
var dicomSegmenterPatience = 5 * time.Second

// patiently repeats what found no memory or no place: a job may wait where a
// request must not.
func patiently(ctx context.Context, try func() error) error {
	for {
		err := try()
		if !errors.Is(err, errDicomSegmentBusy) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(dicomSegmenterPatience):
		}
	}
}

// labelsOf are the numbers of some structures in a result.
func labelsOf(list []dicomSegmented) []uint8 {
	labels := make([]uint8, len(list))
	for i := range list {
		labels[i] = list[i].Label
	}
	slices.Sort(labels)
	return labels
}
