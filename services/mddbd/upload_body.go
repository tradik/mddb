package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"time"
)

// Reading the body of a large upload: who may send one, how slowly, and how
// many are read at the same time. What a request sends is on the disk before
// most of it is looked at, so the limits come first (R-07).

// uploadMinRate is the least speed of an upload in bytes per second: 128
// kbit/s, a tenth of a poor uplink. It is measured over uploadRateWindow, so
// that a connection may stall for most of a minute.
const uploadMinRate = 16 << 10

// uploadRateWindow is a variable only so a test can lower it.
var uploadRateWindow = time.Minute

const (
	// maxUploads is how many large uploads the server receives at the same time,
	// and maxCallerUploads how many of them from one user.
	maxUploads       = 16
	maxCallerUploads = 4
	// uploadInMemory is the size up to which an upload does not count: the form
	// parser keeps this much in memory and writes the rest to the disk.
	uploadInMemory = 32 << 20
	// uploadRetrySeconds is when a refused upload may be tried again.
	uploadRetrySeconds = 10
	// uploadLeadingFields is how far into a form its collection is looked for.
	uploadLeadingFields = 1 << 20
)

// uploadUnnamedLimit caps an upload whose collection is not known before its
// first file: one ordinary file of the largest size and the fields around it. A
// variable only so a test can lower it.
var uploadUnnamedLimit int64 = maxUploadSizeLimit + 1<<20

// uploads has a place for every large upload whose files are on the disk.
var uploads = callerLimit{
	total: maxUploads, perCaller: maxCallerUploads,
	full: &dicomError{status: http.StatusServiceUnavailable, retryAfter: uploadRetrySeconds,
		message: "the server is receiving as many large uploads as it can: try again later"},
	callerFull: &dicomError{status: http.StatusTooManyRequests, retryAfter: uploadRetrySeconds,
		message: "you are sending as many large uploads as one user may: try again when one is done"},
}

// admitUpload lets an upload in while the dicom module is on, before its body is
// read: the caller may write, and there is a place if the upload may need the
// disk. The place is to be released when its files are gone.
func (s *Server) admitUpload(r *http.Request) (release func(), err error) {
	if s.AuthManager != nil {
		// A collection in the query wins over one in the form.
		if err := s.AuthManager.checkUpload(r.Context(), s.Aliases.Resolve(r.URL.Query().Get("collection"))); err != nil {
			return nil, err
		}
	}
	if r.ContentLength >= 0 && r.ContentLength <= uploadInMemory {
		return noRelease, nil
	}
	return uploads.take(r.Context())
}

// writeUploadRefusal answers an upload that was refused before its files were
// read.
func writeUploadRefusal(w http.ResponseWriter, err error) {
	if refused := (*dicomError)(nil); errors.As(err, &refused) {
		writeDicomError(w, err)
		return
	}
	http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
}

// checkFormCollection looks for the collection of a form in the fields before
// its first file. It returns the body to go on with, whole, and whether the
// collection is known; an error means the caller may not write to it.
func (s *Server) checkFormCollection(r *http.Request) (body io.ReadCloser, known bool, err error) {
	kind, params, err := mime.ParseMediaType(r.Header.Get(headerContentType))
	if err != nil || kind != "multipart/form-data" {
		return r.Body, true, nil // no form: the parser refuses it, nothing goes to the disk
	}
	var read bytes.Buffer
	collection := leadingCollection(multipart.NewReader(io.TeeReader(io.LimitReader(r.Body, uploadLeadingFields), &read), params["boundary"]))
	body = bodyWithReader(r.Body, io.MultiReader(&read, r.Body))
	if collection != "" && s.AuthManager != nil {
		if err = s.AuthManager.CheckPermission(r.Context(), s.Aliases.Resolve(collection), PermWrite); err != nil {
			r.Form = url.Values{"collection": {collection}} // for the audit log
		}
	}
	return body, collection != "", err
}

// leadingCollection is the first field "collection" of a form, "" when a file
// comes first or the form cannot be read. Whoever reads it again finds out why.
func leadingCollection(form *multipart.Reader) string {
	for {
		part, err := form.NextPart()
		if err != nil || part.FileName() != "" {
			return ""
		}
		if part.FormName() != "collection" {
			continue
		}
		value, err := io.ReadAll(part)
		if err != nil {
			return ""
		}
		return string(value)
	}
}

var errUploadTooSlow = errors.New("the upload is too slow: it needs at least 16 KiB per second")

// pacedBody reads a request body for as long as data arrives at uploadMinRate:
// the read deadline is moved on by one window each time a window's worth of
// data is in. The deadline ends a read that waits; the clock is asked as well,
// because not every connection has deadlines.
type pacedBody struct {
	io.ReadCloser

	control  *http.ResponseController
	window   time.Duration
	deadline time.Time
	// missing is how many bytes the current window still needs.
	missing int64
	err     error
}

func newPacedBody(body io.ReadCloser, control *http.ResponseController) *pacedBody {
	p := &pacedBody{ReadCloser: body, control: control, window: uploadRateWindow}
	p.nextWindow()
	return p
}

func (p *pacedBody) nextWindow() {
	p.missing = int64(uploadMinRate * p.window.Seconds())
	p.deadline = time.Now().Add(p.window)
	_ = p.control.SetReadDeadline(p.deadline)
}

// Read implements io.Reader. An error stays.
func (p *pacedBody) Read(b []byte) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	n, err := p.ReadCloser.Read(b)
	p.missing -= int64(n)
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		p.err = errUploadTooSlow
	case err != nil:
		// The end: the request may now take as long as it takes to answer it,
		// and a deadline that passes would cancel it.
		p.err = err
		_ = p.control.SetReadDeadline(time.Time{})
	case p.missing <= 0:
		p.nextWindow()
	case time.Now().After(p.deadline):
		p.err = errUploadTooSlow
	}
	return n, p.err
}

// checkUpload refuses, before the body of an upload is read, a caller who
// cannot write to the collection or, while that is not known (""), to any. The
// permission on the collection is checked again when the form is read.
func (am *AuthManager) checkUpload(ctx context.Context, collection string) error {
	if collection != "" {
		return am.CheckPermission(ctx, collection, PermWrite)
	}
	if !am.enabled {
		return nil
	}
	claims, ok := GetClaimsFromContext(ctx)
	if ok && (claims.Admin || am.writesSomewhere(claims.Username)) {
		return nil
	}
	return ErrForbidden
}

// writesSomewhere reports whether a user or one of its groups has a grant to
// write.
func (am *AuthManager) writesSomewhere(username string) bool {
	am.mu.RLock()
	defer am.mu.RUnlock()
	if slices.ContainsFunc(am.permissions[username], func(p *Permission) bool { return p.HasPermission(PermWrite) }) {
		return true
	}
	for name, g := range am.groups {
		if slices.Contains(g.Members, username) && slices.ContainsFunc(am.groupPermissions[name],
			func(p *GroupPermission) bool { return p.HasPermission(PermWrite) }) {
			return true
		}
	}
	return false
}
