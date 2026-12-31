package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"mddb/internal/storage"
)

// The documents of clinical events, dicom/events/{id}. They carry the subject
// and no study, so that deleting by subjectId removes them.

const (
	dicomEventsPart = "dicom/events/"
	dicomEventText  = "# Clinical event\n\nEntered by a clinician. The entry is in the metadata of this document."
)

var errDicomNoEvent = dicomErrorf(http.StatusNotFound, "there is no such event")

func newDicomEvent(doc *storage.Doc) (dicomEvent, error) {
	e := dicomEvent{Key: doc.Key, SubjectID: dicomMeta(doc.Meta).text(dicomMetaSubjectID), Revision: docRevision(doc)}
	err := readClinicalRecord(doc, &e.dicomEventRecord)
	_, _, e.DatePrecision = dicomEventPeriod(e.Date)
	return e, err
}

// eventsOf returns the events of a subject in order of date.
func (s *Server) eventsOf(collection, subjectID string) ([]dicomEvent, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindEvent, map[string][]string{dicomMetaSubjectID: {subjectID}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	attached, err := s.attachmentsOf(collection, map[string][]string{dicomMetaSubjectID: {subjectID}})
	if err != nil {
		return nil, err
	}
	events := make([]dicomEvent, len(docs))
	for i := range docs {
		if events[i], err = newDicomEvent(&docs[i]); err != nil {
			return nil, err
		}
		events[i].Attachments = attached[events[i].Key]
	}
	slices.SortFunc(events, compareEvents)
	return events, nil
}

func (s *Server) dicomEvents(ctx context.Context, q *dicomEventsRequest) (*dicomEventList, error) {
	if _, err := s.subjectStudies(ctx, q.Collection, q.SubjectID); err != nil {
		return nil, err
	}
	events, err := s.eventsOf(q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	events = slices.DeleteFunc(events, func(e dicomEvent) bool { return q.Kind != "" && e.Kind != q.Kind })
	for i := range events {
		if q.History {
			if events[i].Versions, err = clinicalVersions[dicomEventRecord](s, q.Collection, events[i].Key); err != nil {
				return nil, err
			}
		}
	}
	return &dicomEventList{q.Collection, q.SubjectID, events}, nil
}

// checkEventLinks refuses an entry that belongs to a study or an event of
// somebody else. Notes are about something and have none themselves.
func (s *Server) checkEventLinks(ctx context.Context, collection string, studies []storage.Doc, f *dicomEventFields) error {
	if f.Study != "" && !slices.ContainsFunc(studies, func(d storage.Doc) bool { return d.Key == f.Study }) {
		return dicomInvalid("study is not a study of this subject")
	}
	if f.Event == "" {
		return nil
	}
	_, about, err := s.loadEvent(ctx, collection, f.Event)
	if err != nil && !errors.Is(err, errDicomNoEvent) {
		return err
	}
	if err != nil || about.SubjectID != dicomMeta(studies[0].Meta).text(dicomMetaSubjectID) || about.Kind == dicomEventNote {
		return dicomInvalid("event is not an event or a result of this subject")
	}
	return nil
}

func (s *Server) dicomEventAdd(ctx context.Context, q *dicomEventAddRequest) (*dicomEvent, error) {
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	if err := s.checkEventLinks(ctx, q.Collection, studies, &q.dicomEventFields); err != nil {
		return nil, err
	}
	record := dicomEventRecord{dicomEventFields: q.dicomEventFields, CreatedBy: s.dicomActor(ctx), CreatedAt: time.Now().Unix()}
	return s.putEvent(q.Collection, studies, dicomEventsPart+newDescriptionID(), &record, writeCondition{IfAbsent: true})
}

func (s *Server) dicomEventUpdate(ctx context.Context, q *dicomEventUpdateRequest) (*dicomEvent, error) {
	doc, stored, err := s.loadEvent(ctx, q.Collection, q.Key)
	if err != nil {
		return nil, err
	}
	if q.Revision != "" && q.Revision != stored.Revision {
		return nil, errDicomRecordChanged
	}
	if q.Event == doc.Key {
		return nil, dicomInvalid("an event cannot belong to itself")
	}
	studies, err := s.subjectStudies(ctx, q.Collection, stored.SubjectID)
	if err != nil {
		return nil, err
	}
	if err := s.checkEventLinks(ctx, q.Collection, studies, &q.dicomEventFields); err != nil {
		return nil, err
	}
	record := dicomEventRecord{q.dicomEventFields, stored.CreatedBy, stored.CreatedAt, s.dicomActor(ctx), time.Now().Unix()}
	return s.putEvent(q.Collection, studies, doc.Key, &record, writeCondition{ExpectedRevision: stored.Revision})
}

func (s *Server) putEvent(collection string, studies []storage.Doc, key string, record *dicomEventRecord, cond writeCondition) (*dicomEvent, error) {
	doc, err := s.putClinicalRecord(collection, lastingStudy(studies), key, dicomMeta{metaKind: {dicomKindEvent}}, record, dicomEventText, cond)
	if err != nil {
		return nil, err
	}
	e, err := newDicomEvent(doc)
	if err != nil {
		return nil, err
	}
	attached, err := s.attachmentsOf(collection, map[string][]string{metaParent: {key}})
	e.Attachments = attached[key]
	return &e, err
}

func (s *Server) loadEvent(ctx context.Context, collection, key string) (*storage.Doc, *dicomEvent, error) {
	if !strings.HasPrefix(key, dicomEventsPart) {
		return nil, nil, errDicomNoEvent
	}
	doc, err := s.loadDicomKindDoc(ctx, collection, key, dicomKindEvent, errDicomNoEvent)
	if err != nil {
		return nil, nil, err
	}
	e, err := newDicomEvent(doc)
	return doc, &e, err
}

// dicomEventDelete removes an event with its earlier versions.
func (s *Server) dicomEventDelete(ctx context.Context, q *dicomEventDeleteRequest) (*dicomEntryDeleted, error) {
	return s.deleteClinicalRecord(ctx, q.Collection, q.Key, dicomKindEvent, errDicomNoEvent)
}
