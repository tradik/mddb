package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"sync"
	"time"

	"mddb/internal/segmenter"
)

// The jobs of the segmentation model. They live in memory: a restart ends them,
// and what they stored until then stays.

// The states of a job, and those of a series in it.
const (
	dicomJobRunning   = "running"
	dicomJobDone      = "done"
	dicomJobFailed    = "failed"
	dicomJobCancelled = "cancelled"

	dicomSeriesWaiting = "waiting"
	dicomSeriesSending = "sending"
	dicomSeriesQueued  = segmenter.StateQueued  // at the service
	dicomSeriesRunning = segmenter.StateRunning // at the service
	dicomSeriesStoring = "storing"
	dicomSeriesSkipped = "skipped"
)

const (
	// dicomKeptJobs is how many finished jobs can still be asked about.
	dicomKeptJobs = 100
	// dicomSegmenterRetrySeconds is when a request may be tried again that found
	// all places taken.
	dicomSegmenterRetrySeconds = 60
)

var errDicomNoJob = dicomErrorf(http.StatusNotFound, "no such job: it is unknown, or older than the last start of the server")

// dicomSegmenterJobState is a job as clients see it.
type dicomSegmenterJobState struct {
	ID         string `json:"id"`
	Collection string `json:"collection"`
	// Study is set for a job on a whole study.
	Study      string                 `json:"study,omitempty"`
	State      string                 `json:"state"`
	StartedAt  string                 `json:"startedAt"`
	FinishedAt string                 `json:"finishedAt,omitempty"`
	Series     []dicomSegmenterSeries `json:"series"`
}

// dicomSegmenterSeries is a series of a job.
type dicomSegmenterSeries struct {
	Key   string `json:"key"`
	State string `json:"state"`
	// Progress is 0 to 1, absent while the service does not say.
	Progress *float64 `json:"progress,omitempty"`
	// Reason and Message say why a series was skipped or failed.
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Model made the result.
	Model *segmenter.Model `json:"model,omitempty"`
	// VectorDimension is the length of the vectors kept with the masks, 0 for none.
	VectorDimension int `json:"vectorDimension,omitempty"`
	// Masks are the stored ones, NotStored the other structures of the result.
	Masks     []dicomSegmenterMask    `json:"masks"`
	NotStored []dicomSegmenterProblem `json:"notStored"`
}

// dicomSegmenterMask is a mask a job stored.
type dicomSegmenterMask struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Structure is the organ, or model: and the name the model gave.
	Structure  string   `json:"structure"`
	Organ      string   `json:"organ,omitempty"`
	VoxelCount int64    `json:"voxelCount"`
	VolumeMm3  *float64 `json:"volumeMm3,omitempty"`
	Confidence *float64 `json:"confidence,omitempty"`
	Incomplete bool     `json:"incomplete,omitempty"`
}

// dicomSegmenterProblem is a structure of the result without a new mask.
type dicomSegmenterProblem struct {
	Name string `json:"name"`
	// Reason is empty, leftOut or decided.
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type dicomSegmenterJob struct {
	dicomSegmenterJobState

	cancel context.CancelFunc
}

// dicomSegmenterJobs holds the jobs, the oldest first. The zero value is ready.
type dicomSegmenterJobs struct {
	mu      sync.Mutex
	list    []*dicomSegmenterJob
	working sync.WaitGroup
	stopped bool
}

// add takes a job in, unless there is no place for it or one of its series is in
// another one. The caller runs it and calls finish at the end.
func (j *dicomSegmenterJobs) add(job *dicomSegmenterJob, most int) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	running := 0
	for _, other := range j.list {
		if other.State != dicomJobRunning {
			continue
		}
		running++
		for i := range job.Series {
			if other.Collection == job.Collection && job.Series[i].State == dicomSeriesWaiting &&
				slices.ContainsFunc(other.Series, func(s dicomSegmenterSeries) bool { return s.Key == job.Series[i].Key && s.State != dicomSeriesSkipped }) {
				return &dicomError{status: http.StatusConflict, message: "another job is working on a series of this one",
					detail: map[string]any{"reason": "running", "job": other.ID}}
			}
		}
	}
	if j.stopped || running >= most {
		return &dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomSegmenterRetrySeconds,
			message: "as many segmentation jobs are running as the server allows: try again later", detail: map[string]any{"reason": "busy"}}
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // it never fails: see crypto/rand
	job.ID, job.State, job.StartedAt = hex.EncodeToString(id), dicomJobRunning, time.Now().UTC().Format(time.RFC3339)
	j.list = append(j.list, job)
	j.working.Add(1)
	return nil
}

// change calls fn on a job while nobody reads it.
func (j *dicomSegmenterJobs) change(fn func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn()
}

// finish says how a job ended and forgets the oldest finished ones.
func (j *dicomSegmenterJobs) finish(job *dicomSegmenterJob) {
	job.cancel()
	j.change(func() {
		job.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		job.State = dicomJobFailed
		cancelled := false
		for i := range job.Series {
			switch series := &job.Series[i]; {
			case series.State == dicomJobDone:
				job.State = dicomJobDone
			case series.State != dicomJobFailed && series.State != dicomSeriesSkipped:
				series.State, cancelled = dicomJobCancelled, true
			}
		}
		if cancelled {
			job.State = dicomJobCancelled
		}
		finished := 0
		for i := len(j.list) - 1; i >= 0; i-- {
			if j.list[i].State == dicomJobRunning {
				continue
			}
			if finished++; finished > dicomKeptJobs {
				j.list = slices.Delete(j.list, i, i+1)
			}
		}
	})
	j.working.Done()
}

// state is a copy of a job that later changes do not reach.
func (j *dicomSegmenterJob) state() dicomSegmenterJobState {
	state := j.dicomSegmenterJobState
	state.Series = slices.Clone(state.Series)
	return state
}

// of lists the jobs of a collection, the latest first.
func (j *dicomSegmenterJobs) of(collection string) []dicomSegmenterJobState {
	out := []dicomSegmenterJobState{}
	j.change(func() {
		for _, job := range slices.Backward(j.list) {
			if job.Collection == collection {
				out = append(out, job.state())
			}
		}
	})
	return out
}

// find returns a job of a collection; that of another one does not exist for the
// caller.
func (j *dicomSegmenterJobs) find(collection, id string) (state dicomSegmenterJobState, cancel context.CancelFunc, err error) {
	err = errDicomNoJob
	j.change(func() {
		for _, job := range j.list {
			if job.ID == id && job.Collection == collection {
				state, cancel, err = job.state(), job.cancel, nil
			}
		}
	})
	return state, cancel, err
}

// any reports whether there is something to stop.
func (j *dicomSegmenterJobs) any() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.list) > 0
}

// stop cancels all jobs, takes no new ones, and waits until the last has ended.
func (j *dicomSegmenterJobs) stop() {
	j.change(func() {
		j.stopped = true
		for _, job := range j.list {
			job.cancel()
		}
	})
	j.working.Wait()
}

// dicomSegmenterJobRequest names a job.
type dicomSegmenterJobRequest struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
}

func (q *dicomSegmenterJobRequest) collectionName() string { return q.Collection }
func (*dicomSegmenterJobRequest) action() string           { return "segmenter.job" }
func (*dicomSegmenterJobRequest) takesPlaceItself()        {}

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
