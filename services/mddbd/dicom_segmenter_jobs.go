package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"sync"
	"time"
)

// The jobs of the segmentation model. They live in memory: a restart ends them,
// and what they stored until then stays.

const (
	// dicomKeptJobs is how many finished jobs can still be asked about.
	dicomKeptJobs = 100
	// dicomSegmenterRetrySeconds is when a request may be tried again that found
	// all places taken.
	dicomSegmenterRetrySeconds = 60
)

var errDicomNoJob = dicomErrorf(http.StatusNotFound, "no such job: it is unknown, or older than the last start of the server")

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
		job.settle()
		j.forgetOldest()
	})
	j.working.Done()
}

// settle ends the series that are still open as cancelled and sets the state of the
// job from those of its series.
func (job *dicomSegmenterJob) settle() {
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
}

// forgetOldest keeps the running jobs and the last dicomKeptJobs finished ones. The
// caller holds the lock.
func (j *dicomSegmenterJobs) forgetOldest() {
	finished := 0
	for i := len(j.list) - 1; i >= 0; i-- {
		if j.list[i].State == dicomJobRunning {
			continue
		}
		if finished++; finished > dicomKeptJobs {
			j.list = slices.Delete(j.list, i, i+1)
		}
	}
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
