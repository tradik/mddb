package main

import (
	"cmp"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The routes of attachments (dicom_attachments.go): POST /v1/dicom/attachments/add
// takes a form, GET /v1/dicom/attachments gives a file back, and
// POST /v1/dicom/attachments/delete removes one.
//
// As with a mask import, the collection of the form is in the body, so the access
// gate leaves the check to the handler (ruleHandler): it asks before the file is
// read.

const (
	dicomAttachmentFilePart = "file"
	// dicomAttachmentFormBytes bounds everything in the form but the file.
	dicomAttachmentFormBytes = 64 << 10
)

type dicomAttachmentAddRequest struct {
	Collection, Event, Name string

	kind string // the content type
	data []byte
}

type dicomAttachmentRequest struct{ Collection, Key string }

type dicomAttachmentDeleteRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

func (q *dicomAttachmentAddRequest) collectionName() string    { return q.Collection }
func (q *dicomAttachmentRequest) collectionName() string       { return q.Collection }
func (q *dicomAttachmentDeleteRequest) collectionName() string { return q.Collection }

func (*dicomAttachmentAddRequest) action() string    { return "attachments.add" }
func (*dicomAttachmentRequest) action() string       { return "attachments" }
func (*dicomAttachmentDeleteRequest) action() string { return "attachments.delete" }

func (q *dicomAttachmentAddRequest) validate() error {
	return checkDicomSeries(q.Collection, q.Event)
}

func (q *dicomAttachmentRequest) validate() error { return checkDicomSeries(q.Collection, q.Key) }

func (q *dicomAttachmentDeleteRequest) validate() error { return checkDicomSeries(q.Collection, q.Key) }

func (s *Server) handleDicomAttachmentAdd(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomAttachmentAddRequest, *dicomAttachment]{
		method: http.MethodPost, run: s.dicomAttachmentAdd, write: writeDicomCreated[*dicomAttachment], writes: true,
		decode: func(r *http.Request) (*dicomAttachmentAddRequest, error) { return s.receiveAttachment(w, r) },
	})
}

func (s *Server) handleDicomAttachment(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomAttachmentRequest, *dicomAttachmentFile]{
		method: http.MethodGet, run: s.dicomAttachmentGet, write: writeDicomAttachment,
		size: func(f *dicomAttachmentFile) int64 { return int64(len(f.data)) },
		decode: func(r *http.Request) (*dicomAttachmentRequest, error) {
			return &dicomAttachmentRequest{r.URL.Query().Get("collection"), r.URL.Query().Get("key")}, nil
		},
	})
}

func (s *Server) handleDicomAttachmentDelete(w http.ResponseWriter, r *http.Request) {
	serveDicomEntry(s, w, r, s.dicomAttachmentDelete, writeDicomJSON[*dicomEntryDeleted])
}

// writeDicomAttachment sends a file for saving. The type was found in the bytes, and
// the headers keep a browser from showing or running it in the origin of the server.
func writeDicomAttachment(w http.ResponseWriter, f *dicomAttachmentFile) error {
	h := w.Header()
	h.Set("Content-Type", f.Type)
	h.Set("Content-Length", strconv.Itoa(len(f.data)))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(f.data) // a client that left gets nothing more
	return nil
}

// receiveAttachment reads the form: collection and event, and name if it is not that
// of the file, and then the file.
func (s *Server) receiveAttachment(w http.ResponseWriter, r *http.Request) (*dicomAttachmentAddRequest, error) {
	if err := s.mayUploadMask(r.Context()); err != nil {
		return nil, err
	}
	release, err := uploads.take(r.Context())
	if err != nil {
		return nil, err
	}
	defer release()
	most := s.Dicom.MaxAttachmentBytes
	tooLarge := dicomErrorf(http.StatusRequestEntityTooLarge, "the file is larger than %d bytes, the limit of %s", most, dicomMaxAttachmentBytesEnv)
	r.Body = http.MaxBytesReader(w, newPacedBody(r.Body, http.NewResponseController(w)), most+dicomAttachmentFormBytes)
	failed := func(err error) error {
		if limit := (*http.MaxBytesError)(nil); errors.As(err, &limit) {
			return tooLarge
		}
		return maskFormError(err)
	}
	form, err := r.MultipartReader()
	if err != nil {
		return nil, dicomInvalid("the request must be a multipart/form-data form")
	}
	fields := map[string]string{}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, dicomInvalid("the form has no part %s", dicomAttachmentFilePart)
		}
		if err != nil {
			return nil, failed(err)
		}
		name := part.FormName()
		if name != dicomAttachmentFilePart {
			if _, twice := fields[name]; twice || !slices.Contains([]string{"collection", "event", "name"}, name) {
				return nil, dicomInvalid("the form holds collection, event and name, each once, and then %s", dicomAttachmentFilePart)
			}
			value, err := io.ReadAll(io.LimitReader(part, dicomAttachmentFormBytes))
			if err != nil {
				return nil, failed(err)
			}
			fields[name] = string(value)
			continue
		}
		req := &dicomAttachmentAddRequest{Collection: s.Aliases.Resolve(fields["collection"]), Event: fields["event"]}
		if req.Name, err = attachmentName(cmp.Or(fields["name"], part.FileName())); err != nil {
			return nil, err
		}
		if err := req.validate(); err != nil {
			return nil, err
		}
		if err := s.authorize(r.Context(), ruleWrite, []string{req.Collection}); err != nil {
			return nil, dicomDenied(err)
		}
		// Asked again when the file is stored: here it saves receiving one for nothing.
		if _, err := s.loadDicomKindDoc(r.Context(), req.Collection, req.Event, dicomKindEvent, errDicomNoEvent); err != nil {
			return nil, err
		}
		if req.data, err = io.ReadAll(io.LimitReader(part, most+1)); err != nil {
			return nil, failed(err)
		}
		if int64(len(req.data)) > most {
			return nil, tooLarge
		}
		if req.kind = dicomAttachmentType(req.data); req.kind == "" {
			return nil, errDicomAttachmentType
		}
		return req, nil
	}
}

func sortAttachments(list []dicomAttachment) {
	slices.SortFunc(list, func(a, b dicomAttachment) int {
		return cmp.Or(cmp.Compare(a.CreatedAt, b.CreatedAt), strings.Compare(a.Key, b.Key))
	})
}
