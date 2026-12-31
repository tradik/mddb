package main

import (
	"math"
	"net/http"
)

// The request an import arrives with: how its body is read before anything is
// known about it, and how many imports run at once.

const (
	// dicomMaxImports is how many imports the server runs at the same time. Each
	// holds one file with its pixels in memory, and one frame of it unpacked.
	dicomMaxImports = 2
	// dicomImportRetrySeconds is when a refused import may be tried again.
	dicomImportRetrySeconds = 10
)

// dicomImportSlots has a place for every running import of the process.
var dicomImportSlots = make(chan struct{}, dicomMaxImports)

var errDicomImportBusy = &dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomImportRetrySeconds,
	message: "the server is importing other DICOM files: try again later"}

// takeDicomImportSlot returns errDicomImportBusy when all are taken. It does
// not wait: the files of a waiting request would take up disk space.
func takeDicomImportSlot() (release func(), err error) {
	select {
	case dicomImportSlots <- struct{}{}:
		return func() { <-dicomImportSlots }, nil
	default:
		return nil, errDicomImportBusy
	}
}

// uploadsTakeDicom reports whether an upload may hold DICOM files: the module is
// on and not refused for want of authentication.
func (s *Server) uploadsTakeDicom() bool {
	return s.featureEnabled(FeatureDicom) && s.dicomGuard() == nil
}

// openUploadBody prepares the body of an upload that may hold DICOM and returns
// how large it may be. A study takes longer to arrive and to store than the
// timeouts of the server allow, and one file may be larger than an ordinary
// upload; so the read timeout is replaced by a least speed (pacedBody), and it
// may be that large only when it says to which collection it goes before its
// first file. Nothing changes while uploads take no DICOM. An error means the
// caller, who was let in by admitUpload, may not write to that collection.
func (s *Server) openUploadBody(w http.ResponseWriter, r *http.Request) (limit int64, err error) {
	if !s.uploadsTakeDicom() {
		return uploadBodyLimit, nil
	}
	liftWriteDeadline(w, r)
	r.Body = newPacedBody(r.Body, http.NewResponseController(w))
	if r.URL.Query().Get("collection") == "" {
		body, known, err := s.checkFormCollection(r)
		r.Body = body
		if err != nil {
			return 0, err
		}
		if !known {
			return uploadUnnamedLimit, nil
		}
	}
	return uploadBodyLimit + min(s.Dicom.MaxUploadBytes, math.MaxInt64-uploadBodyLimit), nil
}

// uploadDicom imports the DICOM parts of an upload request into resp. When it
// reports false it has answered the request with an error.
func (s *Server) uploadDicom(w http.ResponseWriter, r *http.Request, collection string, meta map[string][]string, ttl int64, parts []dicomPart, resp *UploadBatchResponse) bool {
	// The answer holds data about a person: no cache keeps a copy.
	w.Header().Set("Cache-Control", "no-store")
	req, err := newDicomImportRequest(r, collection, meta, ttl)
	if err != nil {
		writeDicomUploadError(w, err)
		return false
	}
	// The limits on writes: the access gate cannot apply them, because it does
	// not read a form.
	ctx, release, err := s.admitRequest(r.Context(), PermWrite)
	if err == nil {
		defer release()
		resp.dicomImportResult, err = s.importDicom(ctx, req, parts)
	}
	if err != nil {
		writeDicomUploadError(w, err)
		return false
	}
	resp.Added, resp.Updated, resp.Failed = resp.added, resp.updated, resp.failed
	return true
}

// writeDicomUploadError answers an upload whose DICOM files were not imported.
func writeDicomUploadError(w http.ResponseWriter, err error) {
	if !writeQuotaError(w, err) && !writeReadOnlyError(w, err) {
		writeDicomError(w, err)
	}
}
