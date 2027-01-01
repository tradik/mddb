package main

import (
	"context"
	"net/http"
)

// Asking about a job of the segmentation model, and ending one.

// dicomSegmenterJobRequest names a job.
type dicomSegmenterJobRequest struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
}

func (q *dicomSegmenterJobRequest) collectionName() string { return q.Collection }
func (*dicomSegmenterJobRequest) action() string           { return "segmenter.job" }

// takesPlaceItself: asking about a job reads no series.
func (*dicomSegmenterJobRequest) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

func (q *dicomSegmenterJobRequest) validate() error {
	if q.Collection == "" || q.ID == "" {
		return dicomInvalid("missing collection or id")
	}
	return nil
}

// dicomSegmenterCancelRequest ends a job.
type dicomSegmenterCancelRequest struct{ dicomSegmenterJobRequest }

func (*dicomSegmenterCancelRequest) action() string { return "segmenter.cancel" }

func (s *Server) handleDicomSegmenterJob(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomSegmenterJobRequest, *dicomSegmenterJobState]{
		method: http.MethodGet, run: s.segmenterJob, write: writeDicomJSON[*dicomSegmenterJobState],
		decode: func(r *http.Request) (*dicomSegmenterJobRequest, error) {
			query := r.URL.Query()
			return &dicomSegmenterJobRequest{query.Get("collection"), query.Get("id")}, nil
		},
	})
}

func (s *Server) handleDicomSegmenterCancel(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomSegmenterCancelRequest, *dicomSegmenterJobState]{
		method: http.MethodPost, run: s.cancelSegmenterJob, write: writeDicomJSON[*dicomSegmenterJobState], writes: true,
		decode: func(r *http.Request) (*dicomSegmenterCancelRequest, error) {
			req := &dicomSegmenterCancelRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

func (s *Server) segmenterJob(_ context.Context, req *dicomSegmenterJobRequest) (*dicomSegmenterJobState, error) {
	state, _, err := s.segmenterJobs.find(req.Collection, req.ID)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// cancelSegmenterJob ends a job; one that ended before stays as it is. The answer
// may still say running: the job ends as soon as its current step can.
func (s *Server) cancelSegmenterJob(ctx context.Context, req *dicomSegmenterCancelRequest) (*dicomSegmenterJobState, error) {
	if err := s.mayStoreDicom(ctx, req.Collection); err != nil {
		return nil, err
	}
	_, cancel, err := s.segmenterJobs.find(req.Collection, req.ID)
	if err != nil {
		return nil, err
	}
	cancel()
	return s.segmenterJob(ctx, &req.dicomSegmenterJobRequest)
}
