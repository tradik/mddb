package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// evtServer has a subject with two studies, one of which is kept for a while.
func evtServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	for date, ttl := range map[string]int64{revFirst: 100, revSecond: 1000} {
		req := &dicomImportRequest{collection: "docs", ttl: ttl}
		m := dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {date}, dicomMetaModality: {"CT"}}
		if _, _, err := (&dicomImport{s: s, req: req}).putDocument("dicom/"+date, m, "A study.", false, writeCondition{}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func evtBreak(t *testing.T, s *Server, key string) {
	t.Helper()
	doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaClinicalRecord] = []string{"{"}
	addTestDoc(t, s, "docs", key, dicomDocumentLang, doc.ContentMD, doc.Meta)
}

func TestDicomEventsAreKeptWithTheirVersions(t *testing.T) {
	s := evtServer(t)
	made := hisEvent(t, s, `"date":"2023-04","kind":"shockWave","side":"left","organ":"kidney","clearedConfirmedByImaging":"unknown","note":"NOTE\u0007 by\nDr Who"`)
	if made.CreatedBy != "alice" || made.CreatedAt == 0 || made.DatePrecision != dicomPrecisionMonth || made.Note != "NOTE by\nDr Who" || made.Revision == "" || made.ChangedAt != 0 {
		t.Errorf("%+v", made)
	}
	doc, err := s.loadDocByRef("docs", made.Key, dicomDocumentLang)
	if err != nil || strings.Contains(doc.ContentMD, "NOTE") {
		t.Fatalf("%+v %v", doc, err)
	}
	if left := doc.ExpiresAt - time.Now().Unix(); left < 900 || left > 1000 {
		t.Errorf("the event goes in %d seconds, the last study in 1000", left)
	}
	value := hisEvent(t, s, `"date":"2022","kind":"laboratory","test":"creatinine","value":88.4,"unit":"µmol/L"`)
	change := `"key":"` + made.Key + `","revision":"` + made.Revision + `","date":"2023-04-12","kind":"shockWave","side":"left"`
	changed := hisPost[dicomEvent](t, s, "events/update", change, http.StatusOK)
	if changed.CreatedAt != made.CreatedAt || changed.ChangedBy != "alice" || changed.ChangedAt == 0 || changed.Note != "" || changed.Date != "2023-04-12" {
		t.Errorf("%+v", changed)
	}
	if refused := hisPost[map[string]any](t, s, "events/update", change, http.StatusConflict); refused["reason"] != "changed" {
		t.Errorf("%v", refused)
	}
	list := hisGet[dicomEventList](t, s, "events", "subjectId=S1&history=true", http.StatusOK)
	if len(list.Events) != 2 || list.Events[0].Key != value.Key || *list.Events[0].Value != 88.4 || len(list.Events[0].Versions) != 0 ||
		len(list.Events[1].Versions) != 1 || list.Events[1].Versions[0].Note != made.Note {
		t.Errorf("%+v", list)
	}
	if plain := hisGet[dicomEventList](t, s, "events", "subjectId=S1&history=false", http.StatusOK); plain.Events[1].Versions != nil {
		t.Errorf("%+v", plain)
	}
	hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+made.Key+`"`, http.StatusOK)
	hisPost[map[string]any](t, s, "events/delete", `"key":"`+made.Key+`"`, http.StatusNotFound)
	hisPost[map[string]any](t, s, "events/update", change, http.StatusNotFound)
	hisPost[map[string]any](t, s, "events/update", `"key":"dicom/`+revFirst+`","date":"2023","kind":"other"`, http.StatusNotFound)
	if left := hisGet[dicomEventList](t, s, "events", "subjectId=S1", http.StatusOK); len(left.Events) != 1 {
		t.Errorf("%+v", left)
	}
}

func TestDicomEventFieldsAreChecked(t *testing.T) {
	s := evtServer(t)
	tomorrow := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	for fields, want := range map[string]string{
		`"date":"2023-13","kind":"other"`:                                                        "date must be",
		`"date":"12.04.2023","kind":"other"`:                                                     "date must be",
		`"date":"1799","kind":"other"`:                                                           "date must be",
		`"date":"` + tomorrow + `","kind":"other"`:                                               "date must be",
		`"date":"2023"`:                                                                          "kind must be",
		`"date":"2023","kind":"surgery"`:                                                         "kind must be",
		`"date":"2023","kind":"other","side":"top"`:                                              "side must be",
		`"date":"2023","kind":"other","organ":"KOWALSKA"`:                                        "organ must be",
		`"date":"2023","kind":"laboratory","value":1,"unit":"1"`:                                 "test must be",
		`"date":"2023","kind":"laboratory","test":"crp","value":1`:                               "unit must be",
		`"date":"2023","kind":"symptom","test":"crp"`:                                            "belong to the kind laboratory",
		`"date":"2023","kind":"symptom","clearedConfirmedByImaging":"yes"`:                       "clearedConfirmedByImaging belongs",
		`"date":"2023","kind":"shockWave","clearedConfirmedByImaging":"maybe"`:                   "clearedConfirmedByImaging must be",
		`"date":"2023","kind":"shockWave","organ":"leftKidney","side":"right"`:                   "contradict",
		`"date":"2023","kind":"other","note":"` + strings.Repeat("ż", dicomEventMaxNote+1) + `"`: "note is longer",
		`"date":"2023","kind":"other","finding":"` + strings.Repeat("x", 9000) + `"`:             "finding is longer",
	} {
		refused := hisPost[map[string]any](t, s, "events/add", `"subjectId":"S1",`+fields, http.StatusBadRequest)
		if text, _ := refused["error"].(string); !strings.Contains(text, want) || strings.Contains(text, "KOWALSKA") {
			t.Errorf("%.80s: %v", fields, refused)
		}
	}
	hisPost[map[string]any](t, s, "events/add", `"date":"2023","kind":"other"`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "events/add", `"subjectId":5`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "events/update", `"date":"2023","kind":"other"`, http.StatusBadRequest)
	hisPost[map[string]any](t, s, "events/add", `"subjectId":"S1","note":"`+strings.Repeat("x", dicomEventMaxBody)+`"`, http.StatusBadRequest)
	hisGet[map[string]any](t, s, "events", "subjectId=S1&history=maybe", http.StatusBadRequest)
	if got := hisGet[map[string]any](t, s, "events", "subjectId=S9", http.StatusNotFound); got["reason"] != "noSubject" {
		t.Errorf("%v", got)
	}
	hisPost[map[string]any](t, s, "events/add", `"subjectId":"S9","date":"2023","kind":"other"`, http.StatusNotFound)
	if err := (&dicomEventsRequest{SubjectID: "S1"}).validate(); err == nil {
		t.Error("a request without a collection")
	}
	hisEvent(t, s, `"date":"2023","kind":"shockWave","organ":"leftKidney","side":"left"`)
}

// Notes and what else a clinician enters are in one owned key. No MCP tool shows
// it, no search quotes it, and no ordinary write changes it.
func TestDicomClinicalRecordsStayInside(t *testing.T) {
	s := evtServer(t)
	made := hisEvent(t, s, `"date":"2023-04-12","kind":"diagnosisByClinician","note":"XYLOPHONE"`)
	for tool, args := range map[string]map[string]any{
		"search_documents": {}, "get_meta_keys": {}, "list_revisions": {"key": made.Key, "lang": dicomDocumentLang},
		"get_document_meta": {"key": made.Key, "lang": dicomDocumentLang}, "full_text_search": {"query": "xylophone clinical event"},
	} {
		args["collection"] = "docs"
		noneOf(t, tool, hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, tool, args)), "XYLOPHONE", dicomMetaClinicalRecord)
	}
	for body, status := range map[string]int{
		`{"collection":"docs","key":"` + made.Key + `","lang":"en_US","contentMd":"x","meta":{"clinicalRecord":["{}"]}}`: http.StatusConflict,
		`{"collection":"docs","key":"x","lang":"en_US","contentMd":"x","meta":{"kind":["dicomEvent"]}}`:                  http.StatusConflict,
		`{"collection":"docs","key":"x","lang":"en_US","contentMd":"x","meta":{"kind":["dicomHypothesis"]}}`:             http.StatusConflict,
	} {
		if rec := mskCall(t, s, "/v1/add", "application/json", body); rec.Code != status {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if s.mayEmbed(&storage.Doc{Meta: map[string][]string{metaKind: {dicomKindEvent}}}) || s.mayEmbed(&storage.Doc{Meta: map[string][]string{metaKind: {dicomKindHypothesis}}}) {
		t.Error("an entry may be embedded")
	}
}

func TestDicomEventsAreAudited(t *testing.T) {
	s := evtServer(t)
	var key string
	events := auditedDuring(t, s, func() {
		key = hisEvent(t, s, `"date":"2023-04-12","kind":"other","note":"NOTE"`).Key
		hisPost[dicomEvent](t, s, "events/update", `"key":"`+key+`","date":"2023","kind":"other"`, http.StatusOK)
		hisGet[dicomEventList](t, s, "events", "subjectId=S1", http.StatusOK)
		hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+key+`"`, http.StatusOK)
	})
	text := hisJSON(events)
	allOf(t, "the audit log", text, "dicom.events.add", "dicom.events.update", `"dicom.events"`, "dicom.events.delete", "S1", "alice")
	noneOf(t, "the audit log", text, "NOTE", key)
}

func TestDicomEventsNeedWritePermission(t *testing.T) {
	s := evtServer(t)
	key := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	s.Mode = ModeRead
	for path, fields := range map[string]string{
		"events/add": `"subjectId":"S1","date":"2023","kind":"other"`, "events/update": `"key":"` + key + `","date":"2023","kind":"other"`, "events/delete": `"key":"` + key + `"`,
	} {
		if rec := mskCall(t, s, "/v1/dicom/"+path, "application/json", `{"collection":"docs",`+fields+`}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestDicomEventsOfABrokenStore(t *testing.T) {
	s := evtServer(t)
	key := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	hisPost[dicomEvent](t, s, "events/update", `"key":"`+key+`","date":"2023","kind":"other"`, http.StatusOK)
	event, _ := s.eventsOf("docs", "S1")
	studies, _ := s.subjectStudies(t.Context(), "docs", "S1")
	// Somebody else was faster, the study is gone, the disk is full.
	_, err := s.putEvent("docs", studies, key, &event[0].dicomEventRecord, writeCondition{ExpectedRevision: "0123456789abcdef"})
	if !errors.Is(err, errDicomRecordChanged) {
		t.Errorf("%v", err)
	}
	gone := []storage.Doc{{Key: "dicom/gone", Meta: studies[0].Meta}}
	if _, err := s.putEvent("docs", gone, dicomEventsPart+"1", &event[0].dicomEventRecord, writeCondition{}); !errors.Is(err, errDicomNoStudy) {
		t.Errorf("%v", err)
	}
	// An earlier version that cannot be read.
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("rev")).ForEach(func(k, v []byte) error {
			if strings.Contains(string(v), key) {
				return tx.Bucket([]byte("rev")).Put(k, []byte(strings.ReplaceAll(string(v), dicomMetaClinicalRecord, "clinicalRecorx")))
			}
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
	hisGet[map[string]any](t, s, "events", "subjectId=S1&history=true", http.StatusInternalServerError)
	evtBreak(t, s, key)
	hisGet[map[string]any](t, s, "events", "subjectId=S1", http.StatusInternalServerError)
	hisPost[map[string]any](t, s, "events/update", `"key":"`+key+`","date":"2023","kind":"other"`, http.StatusInternalServerError)
	hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+key+`"`, http.StatusOK)
	left := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`)
	for i := range studies {
		if err := s.deleteDocumentInternal("docs", studies[i].Key, dicomDocumentLang); err != nil {
			t.Fatal(err)
		}
	}
	hisPost[map[string]any](t, s, "events/update", `"key":"`+left.Key+`","date":"2023","kind":"other"`, http.StatusNotFound)

	add := &dicomEventAddRequest{Collection: "docs", SubjectID: "S1", dicomEventFields: event[0].dicomEventFields}
	closeStorage(t, s, "docs")
	for name, call := range map[string]func() error{
		"list":     func() error { _, err := s.eventsOf("docs", "S1"); return err },
		"versions": func() error { _, err := clinicalVersions[dicomEventRecord](s, "docs", event[0].Key); return err },
		"add":      func() error { _, err := s.dicomEventAdd(t.Context(), add); return err },
		"put": func() error {
			_, err := s.putEvent("docs", studies, key, &event[0].dicomEventRecord, writeCondition{})
			return err
		},
		"update": func() error {
			_, err := s.dicomEventUpdate(t.Context(), &dicomEventUpdateRequest{Collection: "docs", Key: key})
			return err
		},
		"delete": func() error {
			_, err := s.dicomEventDelete(t.Context(), &dicomEventDeleteRequest{Collection: "docs", Key: key})
			return err
		},
	} {
		if call() == nil {
			t.Errorf("%s worked on a closed store", name)
		}
	}
}
