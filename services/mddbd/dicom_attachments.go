package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// Files added to a clinical event: the paper of a laboratory result, the picture of
// an ultrasound. An attachment is a document of its own, {event}/attachments/{id},
// with the name, the type and the size of the file in meta.clinicalRecord. The bytes
// lie next to the masks, sealed, named by meta.maskBits like the bits of a mask
// (dicom_mask_store.go). They go with the document, which goes with the event and
// with the subject.
//
// The bytes are given out by the download route only: they are not converted to
// text, not indexed, not embedded and not shown to an MCP client.

const (
	dicomAttachmentsPart = "/attachments/"
	dicomAttachmentText  = "# Attached file\n\nAdded to a clinical event. The file is stored beside this document and given out by the imaging module."

	dicomAttachmentsMax = 20 // of one event
	// dicomAttachmentChunk is how much of a file is sealed at once.
	dicomAttachmentChunk = 1 << 20

	dicomTypePDF  = "application/pdf"
	dicomTypeText = "text/plain; charset=utf-8"
)

var (
	errDicomNoAttachment    = dicomErrorf(http.StatusNotFound, "there is no such attachment")
	errDicomAttachmentType  = dicomErrorf(http.StatusUnsupportedMediaType, "the file is not a PDF, a PNG, a JPEG or plain text in UTF-8")
	errDicomAttachmentsFull = dicomErrorf(http.StatusConflict, "an event has at most %d attachments", dicomAttachmentsMax)
)

// dicomAttachmentRecord is what is stored about a file.
type dicomAttachmentRecord struct {
	Name string `json:"name"`
	// Type is what the bytes are, whatever the name says.
	Type      string `json:"type"`
	SizeBytes int    `json:"sizeBytes"`
	Sha256    string `json:"sha256"`
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// dicomAttachment is one in an answer.
type dicomAttachment struct {
	Key string `json:"key"`
	dicomAttachmentRecord
}

func newDicomAttachment(doc *storage.Doc) (dicomAttachment, error) {
	a := dicomAttachment{Key: doc.Key}
	return a, readClinicalRecord(doc, &a.dicomAttachmentRecord)
}

// dicomAttachmentType tells the type from the bytes; empty for one that is not
// taken. HTML, SVG and scripts are none of them.
func dicomAttachmentType(data []byte) string {
	switch found := http.DetectContentType(data); {
	case found == dicomTypePDF, found == "image/png", found == "image/jpeg":
		return found
	case found == dicomTypeText && len(data) > 0 && utf8.Valid(data) && !bytes.ContainsFunc(data, func(r rune) bool { return r < ' ' && !strings.ContainsRune("\t\n\f\r", r) }):
		return dicomTypeText
	}
	return ""
}

// attachmentName is a file name without a path and without what a header or a
// terminal would act on.
func attachmentName(name string) (string, error) {
	name = strings.Join(strings.Fields(cleanModelText(name[strings.LastIndexAny(name, `/\`)+1:])), " ")
	if name == "" {
		return "", dicomInvalid("the file needs a name")
	}
	return name, checkDicomLength("the name of the file", name, dicomResultMaxText)
}

func (s *Server) dicomAttachmentAdd(ctx context.Context, q *dicomAttachmentAddRequest) (*dicomAttachment, error) {
	event, err := s.loadDicomKindDoc(ctx, q.Collection, q.Event, dicomKindEvent, errDicomNoEvent)
	if err != nil {
		return nil, err
	}
	have, err := s.attachmentsOf(q.Collection, map[string][]string{metaParent: {event.Key}})
	if err != nil {
		return nil, err
	}
	if len(have[event.Key]) >= dicomAttachmentsMax {
		return nil, errDicomAttachmentsFull
	}
	sum := sha256.Sum256(q.data)
	record := &dicomAttachmentRecord{q.Name, q.kind, len(q.data), hex.EncodeToString(sum[:]), s.dicomActor(ctx), time.Now().Unix()}
	key := event.Key + dicomAttachmentsPart + newDescriptionID()
	ref := maskRef{q.Collection, genID(q.Collection, key, dicomDocumentLang), newMaskBits()}
	defer s.deleteMask(q.Collection, ref.docID) // which keeps the bytes a stored document names
	if err := s.writeAttachment(ref, q.data); err != nil {
		return nil, dicomMaskStoreError(err)
	}
	m := dicomMeta{metaKind: {dicomKindAttachment}, metaParent: {event.Key}, dicomMetaMaskBits: {ref.bits}}
	// It is kept as long as the event, and not stored when that was deleted meanwhile.
	doc, err := s.putClinicalRecord(q.Collection, event, key, m, record, dicomAttachmentText, writeCondition{IfAbsent: true})
	if err != nil {
		return nil, err
	}
	out, err := newDicomAttachment(doc)
	return &out, err
}

// attachmentsOf returns the attachments that fit by the key of their event, each
// list from the oldest to the latest.
func (s *Server) attachmentsOf(collection string, filter map[string][]string) (map[string][]dicomAttachment, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindAttachment, filter)
	if err != nil {
		return nil, errDicomDocumentRead
	}
	of := map[string][]dicomAttachment{}
	for i := range docs {
		a, err := newDicomAttachment(&docs[i])
		if err != nil {
			return nil, err
		}
		event := first(docs[i].Meta[metaParent])
		of[event] = append(of[event], a)
	}
	for _, list := range of {
		sortAttachments(list)
	}
	return of, nil
}

// dicomAttachmentFile is a file on its way out.
type dicomAttachmentFile struct {
	dicomAttachment

	data []byte
}

func (s *Server) dicomAttachmentGet(ctx context.Context, q *dicomAttachmentRequest) (*dicomAttachmentFile, error) {
	doc, err := s.loadDicomKindDoc(ctx, q.Collection, q.Key, dicomKindAttachment, errDicomNoAttachment)
	if err != nil {
		return nil, err
	}
	a, err := newDicomAttachment(doc)
	if err != nil {
		return nil, err
	}
	data, err := s.readAttachment(maskRef{q.Collection, doc.ID, dicomMeta(doc.Meta).text(dicomMetaMaskBits)}, a.SizeBytes)
	if sum := sha256.Sum256(data); err != nil || hex.EncodeToString(sum[:]) != a.Sha256 {
		slog.Error("a stored attachment is damaged", "collection", q.Collection, "err", err)
		return nil, errDicomDocumentRead
	}
	return &dicomAttachmentFile{a, data}, nil
}

func (s *Server) dicomAttachmentDelete(ctx context.Context, q *dicomAttachmentDeleteRequest) (*dicomEntryDeleted, error) {
	return s.deleteClinicalRecord(ctx, q.Collection, q.Key, dicomKindAttachment, errDicomNoAttachment)
}

func (s *Server) writeAttachment(ref maskRef, data []byte) error {
	w := &volumeWriter{s: s, ref: volumeRef{collection: ref.collection}}
	var err error
	for n := 0; err == nil && n*dicomAttachmentChunk < len(data); n++ {
		var sealed []byte
		if sealed, err = sealForCollection(data[n*dicomAttachmentChunk:min((n+1)*dicomAttachmentChunk, len(data))], ref.collection); err == nil {
			err = w.queue(volumeChunk{ref.key(n), sealed}, len(sealed))
		}
	}
	return cmp.Or(err, w.flush())
}

func (s *Server) readAttachment(ref maskRef, size int) ([]byte, error) {
	var data []byte
	err := s.DBViewC(ref.collection, func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketVolumes)
		if b == nil {
			return nil // the digest tells that nothing is there
		}
		for n := 0; n*dicomAttachmentChunk < size; n++ {
			chunk, err := maybeDecrypt(b.Get(ref.key(n)))
			if err != nil {
				return err
			}
			data = append(data, chunk...)
		}
		return nil
	})
	return data, err
}

// deleteAttachmentsOf removes the attachments of a deleted event.
func (s *Server) deleteAttachmentsOf(collection string, deleted *storage.Doc) {
	if first(deleted.Meta[metaKind]) != dicomKindEvent {
		return
	}
	docs, err := s.dicomDocsByMeta(collection, dicomKindAttachment, map[string][]string{metaParent: {deleted.Key}})
	for i := range docs {
		if gone := s.deleteDocumentInternal(collection, docs[i].Key, dicomDocumentLang); !errors.Is(gone, errDocNotFound) {
			err = errors.Join(err, gone)
		}
	}
	if err != nil {
		slog.Warn("removing the attachments of a deleted event failed", "event", path.Base(deleted.Key), "err", err)
	}
}
