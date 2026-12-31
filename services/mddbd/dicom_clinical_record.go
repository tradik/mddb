package main

import (
	"context"
	"errors"
	"net/http"

	json "mddb/internal/jsonx"
	"mddb/internal/storage"
)

// What clinicians enter about a subject: clinical events (dicom_events.go), facts
// (dicom_facts.go) and the calculations they made (dicom_hypotheses_store.go).
//
// The entry is one metadata value, meta.clinicalRecord, as JSON. The module owns
// it (dicom_owned.go), and it is one of the keys that are withheld from MCP
// clients (mcp_identifiers.go): what was entered is about a patient, and a note
// may name one. The text of the document says none of it, because text is
// quoted in search results.

var (
	errDicomNoSubject = dicomReasonError(http.StatusNotFound, "noSubject", "the collection has no study of this subject")
	// errDicomRecordChanged: somebody else wrote the entry since it was read.
	errDicomRecordChanged = dicomReasonError(http.StatusConflict, "changed", "this entry was changed meanwhile: read it again")
)

// dicomRecordMaxBytes is what a metadata value can have: the index has the value in
// a key, which bbolt limits to 32768 bytes with the name of the collection.
const dicomRecordMaxBytes = 30000

var errDicomRecordTooLong = dicomInvalid("the entry is longer than %d bytes; shorten its texts or split it", dicomRecordMaxBytes)

// readClinicalRecord reads the entry of a document into record.
func readClinicalRecord(doc *storage.Doc, record any) error {
	if json.Unmarshal([]byte(dicomMeta(doc.Meta).text(dicomMetaClinicalRecord)), record) != nil {
		return errDicomDocumentRead
	}
	return nil
}

// putClinicalRecord stores an entry. It lives no longer than the study it is
// written for, which may have been deleted meanwhile.
func (s *Server) putClinicalRecord(collection string, study *storage.Doc, key string, m dicomMeta, record any, text string, cond writeCondition) (*storage.Doc, error) {
	data, _ := json.Marshal(record) // numbers and strings: always encodes
	if len(data) > dicomRecordMaxBytes {
		return nil, errDicomRecordTooLong
	}
	m.set(dicomMetaSubjectID, dicomMeta(study.Meta).text(dicomMetaSubjectID))
	m.set(dicomMetaClinicalRecord, string(data))
	doc, _, err := s.dicomChildWriter(collection, study).putDocument(key, m, text, true, cond)
	if err == nil {
		err = s.dropDicomOrphan(collection, study.Key, key)
	}
	switch conflict := (*RevisionConflictError)(nil); {
	case errors.Is(err, errDicomNoSeries):
		return nil, errDicomNoStudy
	case errors.As(err, &conflict):
		return nil, errDicomRecordChanged
	case err != nil:
		return nil, dicomMaskStoreError(err)
	}
	return &doc, nil
}

// subjectStudies returns the studies of a subject by date and notes the subject
// for the audit log. It refuses a subject without one.
func (s *Server) subjectStudies(ctx context.Context, collection, subjectID string) ([]storage.Doc, error) {
	studies, err := s.dicomDocsByMeta(collection, dicomKindStudy, dicomSubjectFilter(subjectID, "", ""))
	if err != nil {
		return nil, errDicomDocumentRead
	}
	if len(studies) == 0 {
		return nil, errDicomNoSubject
	}
	noteDicomSubject(ctx, &studies[0])
	sortByStudyDate(studies)
	return studies, nil
}

// lastingStudy is the study that is kept longest: an event is about the subject
// and stays while one of the studies does.
func lastingStudy(studies []storage.Doc) *storage.Doc {
	best := &studies[0]
	for i := range studies {
		if at := studies[i].ExpiresAt; best.ExpiresAt != 0 && (at == 0 || at > best.ExpiresAt) {
			best = &studies[i]
		}
	}
	return best
}

// clinicalVersions are the versions of an entry before the current one.
func clinicalVersions[T any](s *Server, collection, key string) ([]T, error) {
	revisions, err := s.listRevisions(collection, genID(collection, key, dicomDocumentLang))
	if err != nil {
		return nil, errDicomDocumentRead
	}
	var versions []T
	for i := range revisions {
		var v T
		if err := readClinicalRecord(&storage.Doc{Meta: revisions[i].Meta}, &v); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions[min(1, len(versions)):], nil // the first is the current one
}

type dicomEntryDeleted struct {
	Deleted string `json:"deleted"`
}

// deleteClinicalRecord removes an entry with its earlier versions.
func (s *Server) deleteClinicalRecord(ctx context.Context, collection, key, kind string, missing error) (*dicomEntryDeleted, error) {
	doc, err := s.loadDicomKindDoc(ctx, collection, key, kind, missing)
	if err != nil {
		return nil, err
	}
	if err := s.deleteDocumentInternal(collection, doc.Key, dicomDocumentLang); err != nil && !errors.Is(err, errDocNotFound) {
		return nil, dicomMaskStoreError(err)
	}
	return &dicomEntryDeleted{doc.Key}, nil
}
