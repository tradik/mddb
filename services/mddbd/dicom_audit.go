package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"

	"mddb/internal/audit"
	json "mddb/internal/jsonx"
	"mddb/internal/storage"
)

// Who looked at whose images: one audit event per request of the module, on
// REST and MCP alike, whether it was answered or refused.
//
// An event names the subject by the subjectId stored with the images, and
// nothing else about them: a UID, a patient ID or a name would make the audit
// log itself a record about patients. A series key holds UIDs, so the event's
// key stays empty, and a subject that was only asked for is not recorded:
// what a caller typed may be a name.

// dicomSubjectNote carries the subject from where a document of it is loaded
// to the event, also when the request is refused after that.
type dicomSubjectNote struct {
	id atomic.Pointer[string]
	// sent is set before images go to the describing model.
	sent atomic.Pointer[dicomSentImages]
}

// dicomSentImages says what left the server: how many images, for which model.
type dicomSentImages struct {
	Images int    `json:"images,omitempty"`
	Model  string `json:"model,omitempty"`
}

type dicomSubjectNoteKey struct{}

// withDicomSubjectNote returns a context whose request notes its subject.
func withDicomSubjectNote(ctx context.Context) (context.Context, *dicomSubjectNote) {
	note := &dicomSubjectNote{}
	return context.WithValue(ctx, dicomSubjectNoteKey{}, note), note
}

// noteDicomSubject records the subject of a loaded document. The first one
// counts; a request has one subject.
func noteDicomSubject(ctx context.Context, doc *storage.Doc) {
	if note, ok := ctx.Value(dicomSubjectNoteKey{}).(*dicomSubjectNote); ok {
		note.id.CompareAndSwap(nil, new(first(doc.Meta[dicomMetaSubjectID])))
	}
}

// noteDicomSent records that images are about to leave the server. The event has
// it whatever becomes of the request.
func noteDicomSent(ctx context.Context, images int, model string) {
	if note, ok := ctx.Value(dicomSubjectNoteKey{}).(*dicomSubjectNote); ok {
		note.sent.Store(&dicomSentImages{Images: images, Model: model})
	}
}

// subject is the noted subject ID, empty when no document was loaded.
func (n *dicomSubjectNote) subject() string {
	if id := n.id.Load(); id != nil {
		return *id
	}
	return ""
}

// dicomAuditDetail is the detail of an event, as JSON.
type dicomAuditDetail struct {
	// Status is the HTTP status, or for a tool the one REST would answer.
	Status    int    `json:"status"`
	SubjectID string `json:"subjectId,omitempty"`
	// APIKeyID is the start of the hash of the API key that was used.
	APIKeyID string `json:"apiKeyId,omitempty"`
	// SeriesRef and Host say which series left for a segmentation model, and for
	// which host (dicom_segmenter_run.go).
	SeriesRef string `json:"seriesRef,omitempty"`
	Host      string `json:"host,omitempty"`
	dicomSentImages
}

// auditDicomRequest records a REST request. action is the part after
// "dicom.", subjectID the stored one or empty.
func (s *Server) auditDicomRequest(r *http.Request, action, collection, subjectID string, status int) {
	s.auditDicom(r.Context(), audit.AuditEvent{
		Action: "dicom." + action, Resource: r.URL.Path, Collection: collection, IP: ClientIP(r), UserAgent: r.UserAgent(),
	}, dicomAuditDetail{Status: status, SubjectID: subjectID})
}

// auditDicomTool records a call of an MCP tool that ended with err.
func (s *Server) auditDicomTool(ctx context.Context, action, collection, subjectID string, err error) {
	s.auditDicom(ctx, audit.AuditEvent{
		Action: "dicom." + action, Resource: dicomToolPrefix + strings.ReplaceAll(action, ".", "_"), Collection: collection, IP: mcpCallerFrom(ctx).clientIP,
	}, dicomAuditDetail{Status: dicomErrorStatus(err), SubjectID: subjectID})
}

// auditDicom adds the caller and the outcome to ev and records it.
func (s *Server) auditDicom(ctx context.Context, ev audit.AuditEvent, detail dicomAuditDetail) {
	if s.AuditManager == nil || !s.AuditManager.Enabled() {
		return
	}
	ev.Actor = s.dicomActor(ctx)
	ev.Result = "ok"
	if detail.Status >= http.StatusBadRequest {
		ev.Result = "fail"
	}
	detail.APIKeyID, _ = ctx.Value(apiKeyIDKey{}).(string)
	if note, ok := ctx.Value(dicomSubjectNoteKey{}).(*dicomSubjectNote); ok {
		if sent := note.sent.Load(); sent != nil {
			detail.dicomSentImages = *sent
		}
	}
	text, _ := json.Marshal(detail) // numbers and strings: always encodes
	ev.Detail = string(text)
	s.AuditManager.Record(ev)
}

// dicomActor is the user a request runs as, or mcpKey:<name> for an MCP key.
// The key's name arrives in a header, which only the key check sets reliably:
// with that check off a client could write any name into it.
func (s *Server) dicomActor(ctx context.Context) string {
	if claims, ok := GetClaimsFromContext(ctx); ok && claims != nil {
		return claims.Username
	}
	if name := mcpCallerFrom(ctx).keyName; name != "" && s.mcpAuth != nil && s.mcpAuth.enabled {
		return "mcpKey:" + name
	}
	return ""
}

// dicomErrorStatus is the status writeDicomError answers err with; 200 for
// none.
func dicomErrorStatus(err error) int {
	var refused *dicomError
	switch {
	case err == nil:
		return http.StatusOK
	case searchBusyDetail(err) != nil:
		return http.StatusServiceUnavailable
	case asTenantLimitError(err) != nil:
		return http.StatusTooManyRequests
	case errors.As(err, &refused):
		return refused.status
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusRequestTimeout
	}
	return http.StatusInternalServerError
}
