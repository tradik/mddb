package main

import (
	"cmp"
	"net/http"
)

// An upload in the audit log: one event for each study it brought, stored or
// refused, or one without a subject when it was refused before its studies
// were known. The subject is the one the upload resolved to. A study that is
// already stored for somebody else is refused, and the event does not say for
// whom it is stored.

// auditDicomUpload records an upload that was answered with status. result is
// what the import returned, nil when it did not start.
func (s *Server) auditDicomUpload(r *http.Request, result *dicomImportResult, status int) {
	if s.AuditManager == nil || !s.AuditManager.Enabled() {
		return
	}
	// The collection as the handler reads it. A form that was not read stays
	// unread: FormValue would start on it. One refused for its collection left
	// the name in r.Form (checkFormCollection).
	collection := r.URL.Query().Get("collection")
	if r.Form != nil {
		collection = r.Form.Get("collection")
	}
	collection = clipDicomText(s.Aliases.Resolve(collection), dicomMaxAuditedNames)
	switch {
	case result != nil && len(result.imported) > 0:
		for _, study := range result.imported {
			s.auditDicomRequest(r, dicomImportAction, collection, study.subject, cmp.Or(study.status, status))
		}
	case result == nil && r.MultipartForm != nil && !s.uploadHoldsDicom(r):
		// An ordinary upload.
	default:
		s.auditDicomRequest(r, dicomImportAction, collection, "", status)
	}
}

// uploadHoldsDicom reports whether a form that was read holds DICOM files.
func (s *Server) uploadHoldsDicom(r *http.Request) bool {
	_, parts := s.splitDicomUploads(uploadedFiles(r.MultipartForm))
	return len(parts) > 0
}
