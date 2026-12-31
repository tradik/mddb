package main

import (
	"net/http"
	"time"
)

// Writing an answer of the dicom module. An answer can be tens of megabytes
// and stays in memory until the client has it, so a client that reads slowly or
// not at all must not keep it for long. It holds no search slot meanwhile: that
// is for the work, which is done (R-06). Large answers have a limit of their
// own, and a time to be read in.

// dicomWriteStall is how long the client may take to accept dicomWriteChunk
// bytes before it is cut off. A variable only so a test need not wait.
var dicomWriteStall = 30 * time.Second

// dicomAnswerRate is the least speed, in bytes per second, a large answer has to
// be read at over its whole length, dicomWriteStall not counted: 1 Mbit/s, so
// that 24 MB, a usual surface of a million triangles, may take about 200
// seconds. A variable only so a test need not wait.
var dicomAnswerRate int64 = 128 << 10

const (
	// dicomWriteChunk is how much of an answer one deadline covers: 256 KiB, so
	// a client that takes less than about 9 KB a second does not get one.
	dicomWriteChunk = 256 << 10
	// dicomLargeAnswer is the size from which an answer counts as large. Only
	// surfaces have a size to compare: an image is at most 2048 pixels wide and
	// JSON answers hold a bounded number of entries.
	dicomLargeAnswer = 1 << 20
	// dicomMaxAnswers is how many large answers the server writes at the same
	// time, and dicomMaxCallerAnswers how many of them for one user.
	dicomMaxAnswers       = 8
	dicomMaxCallerAnswers = 4
	// dicomAnswerRetrySeconds is when a refused request may be tried again.
	dicomAnswerRetrySeconds = 10
)

// dicomAnswers has a place for every large answer being written.
var dicomAnswers = callerLimit{
	total: dicomMaxAnswers, perCaller: dicomMaxCallerAnswers,
	full: &dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomAnswerRetrySeconds,
		message: "the server is sending as many large answers as it can: try again later"},
	callerFull: &dicomError{status: http.StatusTooManyRequests, retryAfter: dicomAnswerRetrySeconds,
		message: "you are receiving as many large answers as one user may: try again when one has arrived"},
}

// writeDicomAnswer runs the write step of an endpoint. An error means nothing
// was written.
func writeDicomAnswer[Req dicomRequest, Resp any](w http.ResponseWriter, r *http.Request, e dicomEndpoint[Req, Resp], resp Resp) error {
	size := int64(0)
	if e.size != nil {
		size = e.size(resp)
	}
	if size >= dicomLargeAnswer {
		release, err := dicomAnswers.take(r.Context())
		if err != nil {
			return err
		}
		defer release()
	}
	return e.write(newDicomWriter(w, r, size), resp)
}

// dicomWriter passes an answer to the client and gives every chunk of it a
// write deadline of its own. The time the answer took to make does not count.
type dicomWriter struct {
	http.ResponseWriter
	control *http.ResponseController
	left    int // bytes the current deadline still covers
	// end is the last deadline, zero for an answer that is not large.
	end time.Time
}

// newDicomWriter starts the first deadline, in place of the server's
// WriteTimeout, which began with the request. size is what the answer takes, 0
// when that is not known and not much.
func newDicomWriter(w http.ResponseWriter, r *http.Request, size int64) *dicomWriter {
	liftWriteDeadline(w, r)
	d := &dicomWriter{ResponseWriter: w, control: http.NewResponseController(w)}
	if size >= dicomLargeAnswer {
		d.end = time.Now().Add(dicomWriteStall + time.Duration(size/dicomAnswerRate)*time.Second)
	}
	d.renew()
	return d
}

// Unwrap lets http.ResponseController reach the connection.
func (w *dicomWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// renew starts the deadline of the next chunk. A response without deadlines
// (a recorder) is written without.
func (w *dicomWriter) renew() {
	deadline := time.Now().Add(dicomWriteStall)
	if !w.end.IsZero() && w.end.Before(deadline) {
		deadline = w.end
	}
	_ = w.control.SetWriteDeadline(deadline)
	w.left = dicomWriteChunk
}

func (w *dicomWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		if w.left == 0 {
			w.renew()
		}
		n, err := w.ResponseWriter.Write(p[:min(len(p), w.left)])
		total += n
		w.left -= n
		if err != nil {
			return total, err
		}
		p = p[n:]
	}
	return total, nil
}
