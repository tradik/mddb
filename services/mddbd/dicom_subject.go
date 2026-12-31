package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"mddb/internal/dicom"
)

// Whose images these are. A subject ID is a pseudonym: the caller chooses it,
// or it is derived from the patient ID with a secret key. The patient ID
// itself is stored only with MDDB_DICOM_KEEP_IDENTIFIERS.

// errDicomNeedsSubject refuses an import that has no way to a subject ID.
var errDicomNeedsSubject = dicomInvalid("a subject ID is needed: send subjectId with the upload, or set %s on the server", dicomPseudonymKeyEnv)

// dicomImportRequest is what the caller of an import states about the images.
type dicomImportRequest struct {
	collection string
	// subjectID and bodyPart win over what the files say; empty when not given.
	subjectID, bodyPart string
	// meta is the caller's further metadata, added to every document.
	meta map[string][]string
	ttl  int64
}

// newDicomImportRequest reads the caller's statements from the form fields
// subjectId and bodyPart and from the metadata; a form field wins over the
// metadata key of the same name.
func newDicomImportRequest(r *http.Request, collection string, meta map[string][]string, ttl int64) (*dicomImportRequest, error) {
	req := &dicomImportRequest{collection: collection, meta: map[string][]string{}, ttl: ttl}
	own := map[string]*string{dicomMetaSubjectID: &req.subjectID, dicomMetaBodyPart: &req.bodyPart}
	for key, values := range meta {
		target := own[key]
		switch {
		case target == nil && (key == dicomMetaDescription || slices.Contains(dicomOwnedMeta, key)):
			return nil, dicomInvalid("meta.%s is set by the import", key)
		case target == nil:
			req.meta[key] = values
		case len(values) != 1:
			return nil, dicomInvalid("meta.%s must have one value", key)
		default:
			*target = strings.TrimSpace(values[0])
		}
	}
	for key, target := range own {
		if v := strings.TrimSpace(r.FormValue(key)); v != "" {
			*target = v
		}
	}
	if err := ValidateDocumentText(req.subjectID+req.bodyPart, req.meta); err != nil {
		return nil, dicomInvalid("the metadata is not valid UTF-8")
	}
	if err := checkDicomText(dicomMetaSubjectID, req.subjectID, dicomMaxSubjectLength, false); err != nil {
		return nil, err
	}
	if req.bodyPart != "" && dicomCode(req.bodyPart) == "" {
		return nil, dicomInvalid("%s must be a DICOM code: at most %d capital letters, digits, spaces and underscores", dicomMetaBodyPart, dicomMaxCode)
	}
	return req, nil
}

// dicomSubject is the subject ID of an image: the caller's, else the
// pseudonym of the patient ID. The issuer is part of it, since two hospitals
// may give out the same number.
func (s *Server) dicomSubject(req *dicomImportRequest, id *dicom.Identity) (string, error) {
	if req.subjectID != "" {
		return req.subjectID, nil
	}
	if len(s.Dicom.PseudonymKey) == 0 {
		return "", errDicomNeedsSubject
	}
	if id.PatientID == "" {
		return "", dicomInvalid("the image has no patient ID: send subjectId with the upload")
	}
	return dicom.Pseudonym(s.Dicom.PseudonymKey, id.IssuerOfPatientID+"\x00"+id.PatientID), nil
}

// errDicomOtherSubject refuses to mix two subjects in one study. To move a
// study it is deleted and imported again.
var errDicomOtherSubject = dicomErrorf(http.StatusConflict,
	"the study is already stored for another subject: delete it before importing it for this one")

// dicomStudyMu makes reading the documents of a study and writing one of them
// a single step: two imports do not lose each other's modalities, and do not
// write one study for two subjects.
var dicomStudyMu sync.Mutex

// putOwned runs write, which stores the document with a key, unless that
// document or its study is stored for another subject.
func (im *dicomImport) putOwned(study *dicomImportStudy, key string, write func() error) error {
	dicomStudyMu.Lock()
	defer dicomStudyMu.Unlock()
	for _, stored := range []string{dicomStudyKey(study.uid), key} {
		doc, err := im.s.loadDocByRef(im.req.collection, stored, dicomDocumentLang)
		if errors.Is(err, errDocNotFound) {
			continue
		}
		if err != nil {
			return errDicomDocumentRead
		}
		if err := study.checkSubject(doc.Meta); err != nil {
			return err
		}
	}
	return write()
}

// checkSeriesSubjects does the same for all stored series of the study, which
// may be there without a study document.
func (im *dicomImport) checkSeriesSubjects(study *dicomImportStudy) error {
	docs, err := im.s.dicomDocsByMeta(im.req.collection, dicomKindSeries, map[string][]string{dicomMetaStudyUID: {study.uid}})
	if err != nil {
		return errDicomDocumentRead
	}
	for i := range docs {
		if err := study.checkSubject(docs[i].Meta); err != nil {
			return err
		}
	}
	return nil
}

// checkSubject refuses metadata that names another subject than the study's.
func (study *dicomImportStudy) checkSubject(stored dicomMeta) error {
	if subject := stored.text(dicomMetaSubjectID); subject != "" && subject != study.subject {
		return errDicomOtherSubject
	}
	return nil
}
