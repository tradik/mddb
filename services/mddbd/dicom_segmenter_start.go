package main

import (
	"cmp"
	"context"
	"net/http"

	"mddb/internal/storage"
)

// Starting a job of the segmentation model: the request, and which series it has.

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
