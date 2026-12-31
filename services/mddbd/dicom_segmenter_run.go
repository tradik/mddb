package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"mddb/internal/audit"
	"mddb/internal/segmenter"
	"mddb/internal/storage"
)

// Sending series to the segmentation model: which ones may go, and what goes.

// dicomSegmenterRunRequest names a series, or a study to send every suitable
// series of.
type dicomSegmenterRunRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	Study      string `json:"study"`
	// AllowRecognizable lets a series go that shows a head or face.
	AllowRecognizable bool `json:"allowRecognizable"`
}

func (q *dicomSegmenterRunRequest) collectionName() string { return q.Collection }
func (*dicomSegmenterRunRequest) action() string           { return "segmenter.run" }
func (*dicomSegmenterRunRequest) takesPlaceItself()        {} // a job has a place of its own

func (q *dicomSegmenterRunRequest) validate() error {
	if (q.Key == "") == (q.Study == "") {
		return dicomInvalid("give either key or study")
	}
	return checkDicomSeries(q.Collection, q.Key+q.Study)
}

func (s *Server) handleDicomSegmenterRun(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomSegmenterRunRequest, *dicomSegmenterJobState]{
		method: http.MethodPost, run: s.runSegmenter, writes: true,
		decode: func(r *http.Request) (*dicomSegmenterRunRequest, error) {
			req := &dicomSegmenterRunRequest{}
			return req, decodeDicomBody(r, req)
		},
		write: func(w http.ResponseWriter, job *dicomSegmenterJobState) error {
			writeJSONStatus(w, http.StatusAccepted, job)
			return nil
		},
	})
}

// runSegmenter starts a job for a validated request and answers at once.
func (s *Server) runSegmenter(ctx context.Context, req *dicomSegmenterRunRequest) (*dicomSegmenterJobState, error) {
	client, err := s.segmenter()
	if err == nil {
		err = s.mayStoreDicom(ctx, req.Collection)
	}
	if err != nil {
		return nil, err
	}
	job := &dicomSegmenterJob{dicomSegmenterJobState: dicomSegmenterJobState{Collection: req.Collection, Study: req.Study}}
	if job.Series, err = s.seriesToSegment(ctx, req); err != nil {
		return nil, err
	}
	// The job goes on when the request has been answered, as the same user.
	working, cancel := context.WithCancel(context.WithoutCancel(ctx))
	job.cancel = cancel
	if err := s.segmenterJobs.add(job, s.Dicom.Segmenter.MaxJobs); err != nil {
		cancel()
		return nil, err
	}
	run := &dicomSegmenterRun{s: s, client: client, job: job, allowRecognizable: req.AllowRecognizable}
	state, _, _ := s.segmenterJobs.find(req.Collection, job.ID) // it was just added
	go run.work(working)
	return &state, nil
}

// seriesToSegment lists the series of a job. A named one that must not be sent is
// a refusal; in a study it is skipped, as long as there is another.
func (s *Server) seriesToSegment(ctx context.Context, req *dicomSegmenterRunRequest) ([]dicomSegmenterSeries, error) {
	if req.Key != "" {
		if err := s.checkToSegment(ctx, req.Collection, req.Key, req.AllowRecognizable); err != nil {
			return nil, err
		}
		return []dicomSegmenterSeries{newSegmenterSeries(req.Key)}, nil
	}
	study, err := s.loadDicomStudyDoc(ctx, req.Collection, req.Study)
	if err != nil {
		return nil, err
	}
	docs, err := s.dicomChildDocs(ctx, req.Collection, dicomKindSeries, []storage.Doc{*study})
	if err != nil {
		return nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	list, suitable, reasons := make([]dicomSegmenterSeries, len(docs)), false, []string{}
	for i := range docs {
		list[i] = newSegmenterSeries(docs[i].Key)
		err := s.checkToSegment(ctx, req.Collection, docs[i].Key, req.AllowRecognizable)
		if refused, final := refusedForGood(err); final {
			list[i].State = dicomSeriesSkipped
			list[i].Reason, list[i].Message = refused.reason(), refused.message
			reasons = appendNew(reasons, refused.message)
		} else if err != nil {
			return nil, err
		} else {
			suitable = true
		}
	}
	if !suitable {
		return nil, &dicomError{status: http.StatusConflict, message: "no series of this study can be sent to the segmentation model",
			detail: map[string]any{"reason": "noSeries", "messages": reasons}}
	}
	return list, nil
}

func newSegmenterSeries(key string) dicomSegmenterSeries {
	return dicomSegmenterSeries{Key: key, State: dicomSeriesWaiting, Masks: []dicomSegmenterMask{}, NotStored: []dicomSegmenterProblem{}}
}

// reason is the code of a refusal, empty for one without.
func (e *dicomError) reason() string {
	reason, _ := e.detail["reason"].(string)
	return reason
}

func (s *Server) checkToSegment(ctx context.Context, collection, key string, allowRecognizable bool) error {
	doc, err := s.loadDicomSeriesDoc(ctx, collection, key)
	if err != nil {
		return err
	}
	return s.readDicomSeries(ctx, collection, key, func(d *dicomSeries) error {
		_, err := s.outgoingVolume(d, dicomCode(first(doc.Meta[dicomMetaBodyPart])), allowRecognizable)
		return err
	})
}

// outgoingVolume is what is sent of a series: its values and where they lie. It
// refuses a series without HU, one that is no regular stack, and one whose
// pictures may show who the person is.
func (s *Server) outgoingVolume(d *dicomSeries, bodyPart string, allowRecognizable bool) (*segmenter.Volume, error) {
	if err := d.checkHU(); err != nil {
		return nil, dicomReasonError(http.StatusConflict, dicomReasonNotCT, "%s", err)
	}
	frame, err := d.dicomFrame()
	if err != nil {
		return nil, dicomReasonError(http.StatusConflict, "geometry", "%s", err)
	}
	if _, err := s.mayDescribe(d.manifest, bodyPart, allowRecognizable); err != nil {
		return nil, err
	}
	reader, padding := d.maskReader()
	return &segmenter.Volume{Reader: reader, Padding: padding, Grid: segmenter.Grid{
		Slices: frame.Dims.Slices, Rows: frame.Dims.Rows, Columns: frame.Dims.Columns,
		OriginMm: frame.Origin, ColumnStepMm: frame.Steps[0], RowStepMm: frame.Steps[1], SliceStepMm: frame.Steps[2],
	}}, nil
}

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

// auditDicomSending records that a series is about to leave the server, for which
// host, whatever becomes of it.
func (s *Server) auditDicomSending(ctx context.Context, collection, key, subject, host string) {
	s.auditDicom(ctx, audit.AuditEvent{
		Action: "dicom.segmenter.send", Resource: "/v1/dicom/segmenter/run", Collection: collection, IP: mcpCallerFrom(ctx).clientIP,
	}, dicomAuditDetail{Status: http.StatusAccepted, SubjectID: subject, SeriesRef: dicomSeriesRef(collection, key), Host: host})
}

// dicomSeriesRef names a series in the audit log, whose key holds UIDs: the start
// of the SHA-256 of the collection and the key, with a line break between them.
func dicomSeriesRef(collection, key string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{collection, key}, "\n")))
	return hex.EncodeToString(sum[:8])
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
