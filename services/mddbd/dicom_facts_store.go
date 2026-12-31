package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"reflect"
	"time"

	"mddb/internal/storage"
)

// The documents of facts, dicom/facts/{subject}/{fact}, with the day at the end
// for a dated one. The key follows from the fact, so there is one of each, and
// entering it again changes it.

const (
	dicomFactsPart = "dicom/facts/"
	dicomFactText  = "# Fact about a patient\n\nEntered by a clinician. The entry is in the metadata of this document."
)

var errDicomNoFact = dicomErrorf(http.StatusNotFound, "there is no such fact")

// dicomFactKey hides the subject behind a hash: keys are shown in more places
// than metadata.
func dicomFactKey(subjectID string, v *dicomFactValue) string {
	sum := sha256.Sum256([]byte(subjectID))
	key := dicomFactsPart + hex.EncodeToString(sum[:12]) + "/" + v.Fact
	if v.Date != "" {
		key += "/" + v.Date
	}
	return key
}

// factsOf returns the facts of a subject: those entered, by key, and then what
// the files of each study state.
func (s *Server) factsOf(collection, subjectID string, studies []storage.Doc) ([]dicomFactEntry, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindFact, map[string][]string{dicomMetaSubjectID: {subjectID}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	facts := make([]dicomFactEntry, len(docs))
	for i := range docs {
		facts[i] = dicomFactEntry{Source: dicomSourceClinician, Key: docs[i].Key}
		if err := readClinicalRecord(&docs[i], &facts[i].dicomFactRecord); err != nil {
			return nil, err
		}
	}
	for i := range studies {
		facts = append(facts, factsInFiles(&studies[i])...)
	}
	return facts, nil
}

// factsInFiles are the facts an import stored with a study.
func factsInFiles(study *storage.Doc) (facts []dicomFactEntry) {
	m := dicomMeta(study.Meta)
	for _, key := range dicomDemographicKeys {
		v := dicomFactValue{Fact: key, Date: m.text(dicomMetaStudyDate)}
		if key == dicomMetaPatientWeight || key == dicomMetaPatientHeight {
			v.Value = m.number(key)
		} else {
			v.Answer = m.text(key)
		}
		if v.Value != nil || v.Answer != "" {
			facts = append(facts, dicomFactEntry{Source: dicomSourceDicom, StudyKey: study.Key, dicomFactRecord: dicomFactRecord{dicomFactValue: v}})
		}
	}
	return facts
}

func (s *Server) dicomFacts(ctx context.Context, q *dicomFactsRequest) (*dicomFactList, error) {
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	facts, err := s.factsOf(q.Collection, q.SubjectID, studies)
	if err != nil {
		return nil, err
	}
	for i := range facts {
		if q.History && facts[i].Key != "" {
			if facts[i].Versions, err = clinicalVersions[dicomFactRecord](s, q.Collection, facts[i].Key); err != nil {
				return nil, err
			}
		}
	}
	return &dicomFactList{q.Collection, q.SubjectID, facts, dicomFactKinds}, nil
}

// dicomFactsSet enters facts one after the other. When one cannot be stored, those
// before it stay, and sending all of them again changes only the rest.
func (s *Server) dicomFactsSet(ctx context.Context, q *dicomFactsSetRequest) (*dicomFactList, error) {
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	for i := range q.Facts {
		if err := s.setFact(ctx, q.Collection, studies, dicomFactKey(q.SubjectID, &q.Facts[i]), q.Facts[i]); err != nil {
			return nil, err
		}
	}
	return s.dicomFacts(ctx, &dicomFactsRequest{Collection: q.Collection, SubjectID: q.SubjectID})
}

func (s *Server) setFact(ctx context.Context, collection string, studies []storage.Doc, key string, v dicomFactValue) error {
	record := dicomFactRecord{v, dicomAuthor{CreatedBy: s.dicomActor(ctx), CreatedAt: time.Now().Unix()}}
	cond := writeCondition{IfAbsent: true}
	doc, err := s.loadDicomKindDoc(ctx, collection, key, dicomKindFact, errDicomNoFact)
	switch {
	case errors.Is(err, errDicomNoFact):
	case err != nil:
		return err
	default:
		var stored dicomFactRecord
		if err := readClinicalRecord(doc, &stored); err != nil {
			return err
		}
		if reflect.DeepEqual(stored.dicomFactValue, v) {
			return nil
		}
		record.dicomAuthor = dicomAuthor{stored.CreatedBy, stored.CreatedAt, record.CreatedBy, record.CreatedAt}
		cond = writeCondition{ExpectedRevision: docRevision(doc)}
	}
	_, err = s.putClinicalRecord(collection, lastingStudy(studies), key, dicomMeta{metaKind: {dicomKindFact}}, &record, dicomFactText, cond)
	return err
}

func (s *Server) dicomFactDelete(ctx context.Context, q *dicomFactDeleteRequest) (*dicomEntryDeleted, error) {
	return s.deleteClinicalRecord(ctx, q.Collection, q.Key, dicomKindFact, errDicomNoFact)
}
