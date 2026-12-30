package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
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
}

func (e *dicomError) Error() string { return e.message }

// dicomErrorf builds a refusal. See dicomError for what the text may hold.
func dicomErrorf(status int, format string, args ...any) error {
	return &dicomError{status: status, message: fmt.Sprintf(format, args...)}
}

// dicomInvalid refuses a request for one of its parameters.
func dicomInvalid(format string, args ...any) error {
	return dicomErrorf(http.StatusBadRequest, format, args...)
}

var (
	errDicomNeedsAuth = dicomErrorf(http.StatusForbidden,
		"the dicom module needs authentication: set MDDB_AUTH_ENABLED=true, or MDDB_DICOM_ALLOW_NO_AUTH=true to serve it without")
	errDicomNotImplemented = dicomErrorf(http.StatusNotImplemented, "not implemented")
)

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
type dicomRequest interface{ validate() error }

// runDicom is the one way from a decoded request to its answer, on REST and
// MCP alike: guard, checks, a slot of the search concurrency limit, run.
func runDicom[Req dicomRequest, Resp any](ctx context.Context, s *Server, req Req, run func(context.Context, Req) (Resp, error)) (Resp, error) {
	var none Resp
	if err := s.dicomGuard(); err != nil {
		return none, err
	}
	if err := req.validate(); err != nil {
		return none, err
	}
	ctx, release, err := s.searchSlot(ctx)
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
}

// serveDicom answers a request to an endpoint. The guard comes first, so a
// server without authentication says 403 whatever the request looks like.
func serveDicom[Req dicomRequest, Resp any](s *Server, w http.ResponseWriter, r *http.Request, e dicomEndpoint[Req, Resp]) {
	if err := s.dicomGuard(); err != nil {
		writeDicomError(w, err)
		return
	}
	if !allowMethod(w, r, e.method) {
		return
	}
	req, err := e.decode(r)
	if err != nil {
		writeDicomError(w, err)
		return
	}
	// The answer holds data about a person: no cache keeps a copy.
	w.Header().Set("Cache-Control", "no-store")
	resp, err := runDicom(r.Context(), s, req, e.run)
	if err == nil {
		err = e.write(w, resp)
	}
	if err != nil {
		writeDicomError(w, err)
	}
}

// writeDicomJSON is the write step of the endpoints that answer JSON.
func writeDicomJSON[Resp any](w http.ResponseWriter, resp Resp) error {
	writeJSONStatus(w, http.StatusOK, resp)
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
		writeAPIError(w, refused.status, refused.message)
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
	return map[string]any{"error": refused.message, "status": refused.status}
}
