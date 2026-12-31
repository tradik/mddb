package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mddb/internal/encryption"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

const attPDF = "%PDF-1.7\nXYLOPHONE"

// attForm is the form with a file. A name is of the field, not of the part.
func attForm(collection, event, name, data string) string {
	return mskParts("collection", collection, "event", event, "name", name, dicomAttachmentFilePart, data)
}

func attAdd(t *testing.T, s *Server, event, name, data string, status int) dicomAttachment {
	t.Helper()
	return mskDecode[dicomAttachment](t, mskCall(t, s, "/v1/dicom/attachments/add", mskFormType, attForm("docs", event, name, data)), status)
}

func attGet(s *Server, key string) *httptest.ResponseRecorder {
	return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/attachments?collection=docs&key="+key, nil, nil)
}

// attChunks counts the stored parts of files.
func attChunks(t *testing.T, s *Server) (n int) {
	t.Helper()
	if err := s.DBViewC("docs", func(tx *bolt.Tx) error {
		if b := tx.Bucket(bucketVolumes); b != nil {
			n = b.Stats().KeyN
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDicomAttachmentsComeBackAsTheyWere(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"result","examination":"blood","conclusion":"x"`).Key
	large := attPDF + strings.Repeat("0123456789abcdef", dicomAttachmentChunk/16*2)
	made := attAdd(t, s, event, `C:\scans\Dr  Who, "ż".pdf`, large, http.StatusCreated)
	if made.Name != `Dr Who, "ż".pdf` || made.Type != dicomTypePDF || made.SizeBytes != len(large) || made.CreatedBy != "alice" || made.CreatedAt == 0 ||
		!strings.HasPrefix(made.Key, event+dicomAttachmentsPart) {
		t.Errorf("%+v", made)
	}
	if got := attChunks(t, s); got != 3 {
		t.Errorf("%d chunks", got)
	}
	rec := attGet(s, made.Key)
	if rec.Code != http.StatusOK || rec.Body.String() != large {
		t.Fatalf("%d, %d bytes", rec.Code, rec.Body.Len())
	}
	for name, want := range map[string]string{
		"Content-Type": dicomTypePDF, "X-Content-Type-Options": "nosniff", "Cache-Control": "no-store", "Content-Security-Policy": "default-src 'none'; sandbox",
		"Content-Disposition": "attachment; filename*=utf-8''Dr%20Who%2C%20%22%C5%BC%22.pdf",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	text := attAdd(t, s, event, "a.html", "plain words", http.StatusCreated)
	if text.Type != dicomTypeText {
		t.Errorf("%+v", text)
	}
	list := hisGet[dicomEventList](t, s, "events", "subjectId=S1", http.StatusOK)
	if got := list.Events[0].Attachments; len(got) != 2 || got[0].CreatedAt > got[1].CreatedAt {
		t.Errorf("%+v", got)
	}
	changed := hisPost[dicomEvent](t, s, "events/update", `"key":"`+event+`","date":"2023","kind":"other"`, http.StatusOK)
	if len(changed.Attachments) != 2 {
		t.Errorf("%+v", changed)
	}
	hisPost[dicomEntryDeleted](t, s, "attachments/delete", `"key":"`+text.Key+`"`, http.StatusOK)
	hisPost[map[string]any](t, s, "attachments/delete", `"key":"`+text.Key+`"`, http.StatusNotFound)
	if got := attChunks(t, s); got != 3 {
		t.Errorf("%d chunks after one was deleted", got)
	}
	hisPost[dicomEntryDeleted](t, s, "events/delete", `"key":"`+event+`"`, http.StatusOK)
	if rec := attGet(s, made.Key); rec.Code != http.StatusNotFound || attChunks(t, s) != 0 {
		t.Errorf("after the event: %d, %d chunks", rec.Code, attChunks(t, s))
	}
}

func TestDicomAttachmentTypes(t *testing.T) {
	for data, want := range map[string]string{
		"%PDF-1.4": dicomTypePDF, "\x89PNG\r\n\x1a\nrest": "image/png", "\xff\xd8\xff\xe0rest": "image/jpeg", "Wynik: żółć\r\n": dicomTypeText,
		"": "", "<html><script>": "", "<?xml version=\"1.0\"?><svg/>": "", "GIF89a": "", "PK\x03\x04": "", "a\x00b": "", "\xff\xfea\x00": "",
		"caf\xe9": "", strings.Repeat("a", 600) + "\x1b[2J": "", strings.Repeat("a", 600) + "\xe9": "",
	} {
		if got := dicomAttachmentType([]byte(data)); got != want {
			t.Errorf("%.20q: %q, want %q", data, got, want)
		}
	}
}

func TestDicomAttachmentFormsAreChecked(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	s.Dicom.MaxAttachmentBytes = 100
	send := func(contentType, body string) *httptest.ResponseRecorder {
		return mskCall(t, s, "/v1/dicom/attachments/add", contentType, body)
	}
	whole := attForm("docs", event, "a.pdf", attPDF)
	for name, c := range map[string]struct {
		contentType, body string
		status            int
		says              string
	}{
		"no form":           {"application/json", "{}", http.StatusBadRequest, "multipart"},
		"no file":           {mskFormType, mskParts("collection", "docs"), http.StatusBadRequest, "no part file"},
		"twice":             {mskFormType, mskParts("event", "a", "event", "b"), http.StatusBadRequest, "each once"},
		"another field":     {mskFormType, mskParts("subject", "a"), http.StatusBadRequest, "each once"},
		"no name":           {mskFormType, attForm("docs", event, "", attPDF), http.StatusBadRequest, "needs a name"},
		"a long name":       {mskFormType, attForm("docs", event, strings.Repeat("x", 201), attPDF), http.StatusBadRequest, "longer than 200"},
		"no event":          {mskFormType, attForm("docs", "", "a.pdf", attPDF), http.StatusBadRequest, ""},
		"another event":     {mskFormType, attForm("docs", "dicom/events/none", "a.pdf", attPDF), http.StatusNotFound, ""},
		"another type":      {mskFormType, attForm("docs", event, "a.pdf", "<html>"), http.StatusUnsupportedMediaType, "PDF"},
		"one byte too much": {mskFormType, attForm("docs", event, "a.pdf", attPDF+strings.Repeat("x", 101-len(attPDF))), http.StatusRequestEntityTooLarge, "MDDB_DICOM_MAX_ATTACHMENT_BYTES"},
		"a large field":     {mskFormType, attForm(strings.Repeat("x", 80<<10), event, "a.pdf", attPDF), http.StatusRequestEntityTooLarge, "limit"},
		"cut in the file":   {mskFormType, whole[:len(whole)-12], http.StatusBadRequest, "damaged"},
		"cut in a field":    {mskFormType, whole[:60], http.StatusBadRequest, "damaged"},
		"cut in between":    {mskFormType, whole[:70], http.StatusBadRequest, "damaged"},
	} {
		if rec := send(c.contentType, c.body); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if got := attChunks(t, s); got != 0 {
		t.Errorf("a refused file left %d chunks", got)
	}
	if rec := send(mskFormType, attForm("docs", event, "a.pdf", attPDF+strings.Repeat("x", 100-len(attPDF)))); rec.Code != http.StatusCreated {
		t.Errorf("as large as allowed: %d %s", rec.Code, rec.Body)
	}
	for i := 1; i < dicomAttachmentsMax; i++ {
		attAdd(t, s, event, "a.pdf", attPDF, http.StatusCreated)
	}
	attAdd(t, s, event, "a.pdf", attPDF, http.StatusConflict)
	hisGet[map[string]any](t, s, "attachments", "key=", http.StatusBadRequest)
	hisPost[map[string]any](t, s, "attachments/delete", `"key":""`, http.StatusBadRequest)
	hisGet[map[string]any](t, s, "attachments", "key="+event, http.StatusNotFound)
}

func TestDicomAttachmentsNeedPermission(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	file := attAdd(t, s, event, "a.pdf", attPDF, http.StatusCreated)
	if _, err := s.AuthManager.CreateTenantUser("reader", "password-123", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthManager.SetPermission(&Permission{Username: "reader", Collection: "docs", Read: true}); err != nil {
		t.Fatal(err)
	}
	statuses := func(user *JWTClaims, collection string) [3]int {
		call := func(method, path, body, contentType string) int {
			return owuiCall(s, user, method, "/v1/dicom/attachments"+path, strings.NewReader(body), map[string]string{"Content-Type": contentType}).Code
		}
		return [3]int{call(http.MethodPost, "/add", attForm(collection, event, "a.pdf", attPDF), mskFormType), call(http.MethodGet, "?collection="+collection+"&key="+file.Key, "", ""),
			call(http.MethodPost, "/delete", `{"collection":"`+collection+`","key":"`+file.Key+`0"}`, "application/json")}
	}
	alice := &JWTClaims{Username: "alice"}
	for name, c := range map[string]struct {
		user       *JWTClaims
		collection string
		want       [3]int
	}{
		"alice": {alice, "docs", [3]int{201, 200, 404}}, "a reader": {&JWTClaims{Username: "reader"}, "docs", [3]int{403, 200, 403}},
		"another collection": {alice, "secret", [3]int{403, 403, 403}}, "no credentials": {nil, "docs", [3]int{401, 401, 401}},
	} {
		if got := statuses(c.user, c.collection); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	s.Mode = ModeRead
	if got := statuses(alice, "docs"); got != [3]int{403, 200, 403} {
		t.Errorf("a read-only server: %v", got)
	}
}

// The file and its name stay with the clinicians: no tool, no search and no
// de-identified answer has them.
func TestDicomAttachmentsStayInside(t *testing.T) {
	s, _ := hisServer(t)
	event := hisEvent(t, s, `"date":"2025-08-01","kind":"result","examination":"blood","conclusion":"x","study":"`+expStudy+`"`).Key
	file := attAdd(t, s, event, "DrWho.pdf", attPDF, http.StatusCreated)
	h := hisGet[dicomPatientHistory](t, s, "history", "subjectId=S1", http.StatusOK)
	allOf(t, "history", hisJSON(h), "DrWho.pdf", `"attachmentCount":1`)
	for _, path := range []string{"history", "card"} {
		text := hisJSON(hisGet[map[string]any](t, s, path, "subjectId=S1&deidentify=true", http.StatusOK))
		allOf(t, path, text, `"attachmentCount":1`)
		noneOf(t, path, text, "DrWho", `"attachments"`, file.Sha256)
	}
	if r := repOf(t, s, ""); len(r.Entered) != 1 || r.Entered[0].AttachmentCount != 1 {
		t.Errorf("%+v", r.Entered)
	} else {
		allOf(t, "report", r.text(), "attached files: 1")
	}
	s.Dicom.McpIdentifiers = true
	for tool, args := range map[string]map[string]any{
		"dicom_history": {"subjectId": "S1", "deidentify": false}, "dicom_report": {"study": expStudy, "deidentify": false},
		"search_documents": {"limit": 100}, "list_revisions": {"key": file.Key, "lang": dicomDocumentLang}, "get_document_meta": {"key": file.Key, "lang": dicomDocumentLang},
		"full_text_search": {"query": "xylophone DrWho attached"},
	} {
		args["collection"] = "docs"
		noneOf(t, tool, hisJSON(mcpCallAs(s, &JWTClaims{Username: "alice"}, tool, args)), "XYLOPHONE", "DrWho", file.Sha256)
	}
	if s.mayEmbed(&storage.Doc{Meta: map[string][]string{metaKind: {dicomKindAttachment}}}) {
		t.Error("an attachment may be embedded")
	}
}

func TestDicomAttachmentsAreAudited(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	events := auditedDuring(t, s, func() {
		file := attAdd(t, s, event, "DrWho.pdf", attPDF, http.StatusCreated)
		attGet(s, file.Key)
		hisPost[dicomEntryDeleted](t, s, "attachments/delete", `"key":"`+file.Key+`"`, http.StatusOK)
	})
	text := hisJSON(events)
	allOf(t, "the audit log", text, "dicom.attachments.add", `"dicom.attachments"`, "dicom.attachments.delete", "S1", "alice")
	noneOf(t, "the audit log", text, "DrWho", "XYLOPHONE")
}

func TestDicomAttachmentsOfABrokenStore(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	file := attAdd(t, s, event, "a.pdf", attPDF, http.StatusCreated)
	doc, err := s.loadDocByRef("docs", file.Key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	ref := maskRef{"docs", doc.ID, first(doc.Meta[dicomMetaMaskBits])}
	put := func(value []byte) {
		if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error { return tx.Bucket(bucketVolumes).Put(ref.key(0), value) }); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range map[string][]byte{"other bytes": []byte("%PDF-9"), "a seal nobody can open": append(slices.Clone(encryption.MagicV2), "broken"...)} {
		put(value)
		if rec := attGet(s, file.Key); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	add := &dicomAttachmentAddRequest{Collection: "docs", Event: event, Name: "a.pdf", kind: dicomTypePDF, data: []byte(attPDF)}
	evtBreak(t, s, file.Key)
	if rec := attGet(s, file.Key); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d", rec.Code)
	}
	if _, err := s.dicomAttachmentAdd(t.Context(), add); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	hisGet[map[string]any](t, s, "events", "subjectId=S1", http.StatusInternalServerError)
	cmpBreakDoc(t, s, file.Key, dicomDocumentLang)
	if _, err := s.attachmentsOf("docs", nil); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	s.deleteAttachmentsOf("docs", &storage.Doc{Key: event, Meta: map[string][]string{metaKind: {dicomKindEvent}}}) // logs
	if _, err := s.dicomAttachmentAdd(t.Context(), &dicomAttachmentAddRequest{Collection: "docs", Event: event, data: bytes.Repeat([]byte("x"), 10)}); err == nil {
		t.Error("an attachment beside one that cannot be read")
	}
}

func TestDicomAttachmentThatIsNotStored(t *testing.T) {
	s := evtServer(t)
	event := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	file := attAdd(t, s, event, "a.pdf", attPDF, http.StatusCreated)
	kept, err := s.loadDocByRef("docs", file.Key, dicomDocumentLang)
	if err != nil || kept.ExpiresAt == 0 {
		t.Errorf("kept until %d, the event for a while only: %v", kept.ExpiresAt, err)
	}
	long := strings.Repeat("x", dicomRecordMaxBytes)
	if _, err := s.dicomAttachmentAdd(t.Context(), &dicomAttachmentAddRequest{Collection: "docs", Event: event, Name: long, data: []byte("x")}); !errors.Is(err, errDicomRecordTooLong) || attChunks(t, s) != 1 {
		t.Errorf("%v, %d chunks", err, attChunks(t, s))
	}
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error { return tx.DeleteBucket(bucketVolumes) }); err != nil {
		t.Fatal(err)
	}
	if rec := attGet(s, file.Key); rec.Code != http.StatusInternalServerError {
		t.Errorf("a file whose bytes are gone: %d", rec.Code)
	}
	for range maxUploads {
		release, err := uploads.take(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	attAdd(t, s, event, "a.pdf", attPDF, http.StatusServiceUnavailable)
	closeStorage(t, s, "docs")
	if err := s.writeAttachment(maskRef{"docs", "x", newMaskBits()}, []byte("x")); err == nil {
		t.Error("written into a closed store")
	}
}

// The event was deleted while the file arrived.
func TestDicomAttachmentOfAnEventThatIsGone(t *testing.T) {
	s := evtServer(t)
	q := &dicomAttachmentAddRequest{Collection: "docs", Event: "dicom/events/none", Name: "a.txt", kind: dicomTypePDF, data: []byte(attPDF)}
	if _, err := s.dicomAttachmentAdd(t.Context(), q); !errors.Is(err, errDicomNoEvent) {
		t.Errorf("%v", err)
	}
}
