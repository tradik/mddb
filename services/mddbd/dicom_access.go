package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
)

// The dicom module's front door. Every REST handler and every MCP tool of the
// module reaches its data through runDicom, so the authentication guard, the
// checks of the request and the concurrency limit cannot be left out of one.

// dicomError is a refusal with the HTTP status it is answered with. Its
// message goes to the client and to logs: it names parameters, entry numbers
// and codes, never a UID, a file name or a stored value.
type dicomError struct {
	status  int
	message string
	// detail is further data for the body, under the same rule; usually nil.
	detail map[string]any
	// retryAfter is sent as Retry-After when it is not 0: seconds.
	retryAfter int
}

func (e *dicomError) Error() string { return e.message }

// body is the refusal as a client gets it.
func (e *dicomError) body() map[string]any {
	body := map[string]any{}
	maps.Copy(body, e.detail)
	body["error"] = e.message
	return body
}

// dicomErrorf builds a refusal. See dicomError for what the text may hold.
func dicomErrorf(status int, format string, args ...any) error {
	return &dicomError{status: status, message: fmt.Sprintf(format, args...)}
}

// dicomInvalid refuses a request for one of its parameters.
func dicomInvalid(format string, args ...any) error {
	return dicomErrorf(http.StatusBadRequest, format, args...)
}

var errDicomNeedsAuth = dicomErrorf(http.StatusForbidden,
	"the dicom module needs authentication: set MDDB_AUTH_ENABLED=true, or MDDB_DICOM_ALLOW_NO_AUTH=true to serve it without")

// dicomGuard refuses the module on a server without authentication, unless
// the operator allowed it. A new entry point that does not go through
// runDicom (the import) calls it first.
func (s *Server) dicomGuard() error {
	if s.authOn() || s.Dicom.AllowNoAuth {
		return nil
	}
	return errDicomNeedsAuth
}

// dicomRequest is a decoded request that checks itself and fills in its
// defaults.
type dicomRequest interface {
	validate() error
	// collectionName is the collection the request reads.
	collectionName() string
	// action names the request in the audit log, after "dicom.". It works on
	// a nil request: one can be refused before it is decoded.
	action() string
}

func (q *dicomTimelineRequest) collectionName() string { return q.Collection }
func (q *dicomImageRequest) collectionName() string    { return q.Collection }
func (q *dicomMeasureRequest) collectionName() string  { return q.Collection }
func (q *dicomCompareRequest) collectionName() string  { return q.Collection }
func (q *dicomSurfaceRequest) collectionName() string  { return q.Collection }

func (*dicomTimelineRequest) action() string { return "timeline" }
func (*dicomImageRequest) action() string    { return "image" }
func (*dicomMeasureRequest) action() string  { return "measure" }
func (*dicomCompareRequest) action() string  { return "compare" }
func (*dicomSurfaceRequest) action() string  { return "surface" }

// runDicom is the one way from a decoded request to its answer, on REST and
// MCP alike: guard, checks, a slot (dicomSlot), run.
func runDicom[Req dicomRequest, Resp any](ctx context.Context, s *Server, req Req, run func(context.Context, Req) (Resp, error)) (Resp, error) {
	var none Resp
	if err := s.dicomGuard(); err != nil {
		return none, err
	}
	if err := req.validate(); err != nil {
		return none, err
	}
	ctx, release, err := s.dicomSlot(ctx, req)
	if err != nil {
		return none, err
	}
	defer release()
	return run(ctx, req)
}

// dicomEndpoint is one REST route of the module.
type dicomEndpoint[Req dicomRequest, Resp any] struct {
	method string
	decode func(*http.Request) (Req, error)
	run    func(context.Context, Req) (Resp, error)
	write  func(http.ResponseWriter, Resp) error
	// size is about how many bytes write sends; nil for answers that are small.
	size func(Resp) int64
	// writes: the request stores something and needs write permission.
	writes bool
	// anyCollection: the request names no collection, and run leaves out what
	// the caller may not read.
	anyCollection bool
}

// serveDicom answers a request to an endpoint and records it in the audit log.
func serveDicom[Req dicomRequest, Resp any](s *Server, w http.ResponseWriter, r *http.Request, e dicomEndpoint[Req, Resp]) {
	ctx, note := withDicomSubjectNote(r.Context())
	r = r.WithContext(ctx)
	answer := &auditResponseWriter{ResponseWriter: w, status: http.StatusOK}
	collection := answerDicom(s, answer, r, e)
	var req Req
	s.auditDicomRequest(r, req.action(), collection, note.subject(), answer.status)
}

// answerDicom answers a request and returns the collection it named, empty
// when it was refused before that was known. The guard comes first, so a
// server without authentication says 403 whatever the request looks like.
func answerDicom[Req dicomRequest, Resp any](s *Server, w http.ResponseWriter, r *http.Request, e dicomEndpoint[Req, Resp]) (collection string) {
	if err := s.dicomGuard(); err != nil {
		writeDicomError(w, err)
		return ""
	}
	if !allowMethod(w, r, e.method) {
		return ""
	}
	req, err := e.decode(r)
	if err != nil {
		writeDicomError(w, err)
		return ""
	}
	collection = req.collectionName()
	// The gate checked the collections it read from the request; this checks
	// the one the request decoded to, so neither depends on the other.
	rule := ruleRead
	switch {
	case e.writes:
		rule = ruleWrite
	case e.anyCollection:
		rule = ruleAuthenticated
	}
	if !s.allowed(w, r, rule, collection) {
		return collection
	}
	// The answer holds data about a person: no cache keeps a copy.
	w.Header().Set("Cache-Control", "no-store")
	// The slot is free before the answer is written: how fast a client reads
	// does not keep others from searching (R-06).
	resp, err := runDicom(r.Context(), s, req, e.run)
	if err == nil {
		err = writeDicomAnswer(w, r, e, resp)
	}
	if err != nil {
		writeDicomError(w, err)
	}
	return collection
}

// writeDicomJSON is the write step of the endpoints that answer JSON.
func writeDicomJSON[Resp any](w http.ResponseWriter, resp Resp) error {
	writeJSONStatus(w, http.StatusOK, resp)
	return nil
}

// writeDicomCreated is the write step of the endpoints that store something.
func writeDicomCreated[Resp any](w http.ResponseWriter, resp Resp) error {
	writeJSONStatus(w, http.StatusCreated, resp)
	return nil
}

// writeDicomError answers a failed request.
func writeDicomError(w http.ResponseWriter, err error) {
	if writeSearchBusy(w, err) || writeTenantLimit(w, err) {
		return
	}
	var refused *dicomError
	switch {
	case errors.As(err, &refused):
		if refused.retryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(refused.retryAfter))
		}
		writeJSONStatus(w, refused.status, refused.body())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeAPIError(w, http.StatusRequestTimeout, "request cancelled")
	default:
		// The client gets no detail; the log does, under the same rule as
		// dicomError: whoever wraps an error keeps stored values out of it.
		slog.Error("DICOM request failed", "err", err)
		writeAPIError(w, http.StatusInternalServerError, "internal error")
	}
}

// dicomErrorDetail is a refusal as data for an MCP client, nil for any other
// error.
func dicomErrorDetail(err error) map[string]any {
	var refused *dicomError
	if !errors.As(err, &refused) {
		return nil
	}
	detail := refused.body()
	detail["status"] = refused.status
	return detail
}
