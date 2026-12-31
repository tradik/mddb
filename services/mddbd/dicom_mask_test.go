package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/audit"
	"mddb/internal/encryption"
	"mddb/internal/segment"
)

// mskStored stores the box of serCT in the series key of a collection and
// returns the key of the mask.
func mskStored(t *testing.T, s *Server, collection, key, label string) string {
	t.Helper()
	low, high := 400, 600
	req := &dicomSegmentRequest{Collection: collection, Key: key, Label: label, Seeds: []dicomSeed{{2, 5, 6}}, HuMin: &low, HuMax: &high}
	if err := req.validate(); err != nil {
		t.Fatal(err)
	}
	answer, err := s.dicomSegment(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return answer.Key
}

func TestLoadDicomMask(t *testing.T) {
	s := serServer(t)
	key := mskStored(t, s, "docs", serKey, "Box")
	m, err := s.loadDicomMask(t.Context(), "docs", key)
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != key || m.SeriesKey != serKey || m.VoxelCount != mskBoxVoxels || m.Mask.Count() != mskBoxVoxels || !m.Mask.At(1, 3, 4) || m.Mask.At(0, 3, 4) {
		t.Errorf("%+v", m.dicomMaskInfo)
	}
	if err := s.readDicomSeries(t.Context(), "docs", m.SeriesKey, func(d *dicomSeries) error { return m.checkSeries(d.manifest) }); err != nil {
		t.Error(err)
	}

	refused := func(name, key string, status int, text string) {
		t.Helper()
		_, err := s.loadDicomMask(t.Context(), "docs", key)
		serWant(t, name, err, status, text)
	}
	refused("unknown", key+"x", http.StatusNotFound, "no such mask")
	refused("a series", serKey, http.StatusNotFound, "no such mask")
	change := func(more map[string][]string) {
		t.Helper()
		doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range more {
			doc.Meta[k] = v
		}
		addTestDoc(t, s, "docs", key, dicomDocumentLang, doc.ContentMD, doc.Meta)
	}
	change(map[string][]string{dicomMetaVoxelCount: {"191"}})
	refused("another size", key, http.StatusInternalServerError, "damaged")
	change(map[string][]string{dicomMetaVoxelCount: {"192"}, dicomMetaImportState: {dicomImportPartial}})
	refused("unfinished", key, http.StatusConflict, "not stored completely")
	change(map[string][]string{dicomMetaImportState: {dicomImportComplete}, metaParent: {serKey + "1"}})
	refused("no series", key, http.StatusNotFound, "no such series")

	// Bits that cannot be read at all are an error of the server.
	key = mskStored(t, s, "docs", serKey, "Box")
	mskSetSlice(t, s, "docs", mskDocID(key), 1, append(slices.Clone(encryption.MagicV2), "not a sealed value"...))
	if _, err := s.loadDicomMask(t.Context(), "docs", key); err == nil {
		t.Error("damaged bits were read")
	}
	cmpBreakDoc(t, s, key, dicomDocumentLang)
	if _, err := s.loadDicomMask(t.Context(), "docs", key); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("a document that cannot be read: %v", err)
	}
}

// A mask of a series that was imported again, with other slices or with other
// values in the same slices, is refused.
func TestDicomMaskGoesStale(t *testing.T) {
	for name, change := range map[string]func(*serSeries){
		"another slice": func(c *serSeries) { c.place(0, 2, 4, 6, 8, 10, 12) },
		"other values":  func(c *serSeries) { c.value = func(int, int, int) uint16 { return 1500 } },
	} {
		s := serServer(t)
		key := mskStored(t, s, "docs", serKey, "Box")
		c := serCT()
		change(c)
		c.storePixels(t, s, "docs", mskDocID(serKey))
		_, err := s.loadDicomMask(t.Context(), "docs", key)
		serWant(t, name, err, http.StatusConflict, "the series changed after this mask was made")
		if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 1 {
			t.Errorf("%s: a stale mask is listed: %v %v", name, masks, err)
		}
	}
}

func TestDicomMasksOf(t *testing.T) {
	s := serServer(t)
	other := serKey + "9"
	serCT().store(t, s, "docs", other)
	mskStored(t, s, "docs", other, "Box")
	if masks, err := s.dicomMasksOf("docs", serKey); masks == nil || len(masks) != 0 || err != nil {
		t.Errorf("none: %v %v", masks, err)
	}
	b, a := mskStored(t, s, "docs", serKey, "B"), mskStored(t, s, "docs", serKey, "A")
	addTestDoc(t, s, "docs", serKey+"/masks/c", dicomDocumentLang, "x", map[string][]string{metaKind: {dicomKindMask}, metaParent: {serKey}})
	masks, err := s.dicomMasksOf("docs", serKey)
	if err != nil || len(masks) != 2 || masks[0].Key != a || masks[1].Key != b {
		t.Errorf("%+v %v", masks, err)
	}
	closeStorage(t, s, "docs")
	if _, err := s.dicomMasksOf("docs", serKey); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("closed storage: %v", err)
	}
}

// Deleting a mask, its study by metadata, or letting its series expire takes
// the mask along.
func TestDicomMaskLifetime(t *testing.T) {
	s := dicomTestServer(t)
	c := serCT()
	c.meta[dicomMetaStudyUID] = "2.25.1"
	c.store(t, s, "docs", serKey)
	key := mskStored(t, s, "docs", serKey, "Box")
	if n := mskKeys(t, s, "docs", mskDocID(key)); n != 4 {
		t.Fatalf("%d slices stored, want 4", n)
	}
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/documents:deleteWhere",
		strings.NewReader(`{"collection":"docs","filterMeta":{"studyInstanceUid":["2.25.1"]}}`), nil)
	if rec.Code != http.StatusOK || mskKeys(t, s, "docs", mskDocID(key)) != 0 {
		t.Errorf("study deleted: %d %s, %d slices left", rec.Code, rec.Body.String(), mskKeys(t, s, "docs", mskDocID(key)))
	}

	c.store(t, s, "docs", serKey)
	series, err := s.loadDocByRef("docs", serKey, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.addDocument("docs", serKey, dicomDocumentLang, series.Meta, series.ContentMD, 3600, false); err != nil {
		t.Fatal(err)
	}
	key = mskStored(t, s, "docs", serKey, "Box")
	doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	if left := doc.ExpiresAt - time.Now().Unix(); left < 3500 || left > 3601 {
		t.Errorf("the mask lives for another %d s, its series for 3600", left)
	}
}

// A write that fails leaves neither a document nor bits, and says why without
// naming anything.
func TestStoreDicomMaskFailures(t *testing.T) {
	grown := func(s *Server) *dicomNewMask {
		n := &dicomNewMask{label: "Box", slug: "box", method: dicomMaskImported, mask: mskOf(t, segment.Dims{Slices: serSlices, Rows: serRows, Columns: serCols}, func(slice, _, _ int) bool { return slice == 2 })}
		if err := s.readDicomSeries(t.Context(), "docs", serKey, func(d *dicomSeries) error { return d.measureMask(t.Context(), n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	store := func(s *Server, n *dicomNewMask) error {
		_, _, err := s.storeDicomMask(t.Context(), "docs", serKey, n)
		return err
	}
	key := dicomMaskKey(serKey, "box")

	s := serServer(t)
	n := grown(s)
	mskConfigure(t, s, &CollectionConfig{Quota: &CollectionQuota{MaxDocuments: 1}})
	err := store(s, n)
	if detail := dicomErrorDetail(err); detail["status"] != http.StatusInsufficientStorage || detail["code"] != "QUOTA_EXCEEDED" {
		t.Errorf("quota: %v %v", err, detail)
	}
	mskConfigure(t, s, &CollectionConfig{ReadOnly: true})
	if detail := dicomErrorDetail(store(s, n)); detail["status"] != http.StatusForbidden || detail["code"] == nil {
		t.Errorf("read-only: %v", detail)
	}

	s = serServer(t)
	n = grown(s)
	broken := maskRef{"docs", mskDocID(key), mskTestBits}
	mskNextBits(t, broken.bits, func() { nestBucket(t, s, "docs", string(bucketVolumes), broken.key(2)) })
	if err := store(s, n); err == nil || dicomErrorDetail(err) != nil {
		t.Errorf("bits that cannot be written: %v", err)
	}
	if _, err := s.loadDocByRef("docs", key, dicomDocumentLang); !errors.Is(err, errDocNotFound) {
		t.Errorf("a document is left: %v", err)
	}
	if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	serWant(t, "series deleted meanwhile", store(s, n), http.StatusNotFound, "no such series")
	serWant(t, "changed", dicomMaskStoreError(&RevisionConflictError{}), http.StatusConflict, "changed while it was being stored")
	if err := dicomMaskStoreError(context.Canceled); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// Storing a mask is in the audit log with its subject and without a key.
func TestDicomMasksAreAudited(t *testing.T) {
	s := auditServer(t)
	for _, c := range []struct {
		action, contentType, body string
		status                    int
		collection, subject       string
	}{
		{"segment", "application/json", `{"collection":"docs","key":"` + serKey + `",` + mskBox + `}`, 201, "docs", "case-17"},
		{"mask", mskFormType, mskForm("docs", serKey, `{"1":"a"}`, mskHalves), 201, "docs", "case-17"},
		{"mask", mskFormType, mskForm("secret", serKey, `{"1":"a"}`, mskHalves), 403, "", ""},
	} {
		events := auditedDuring(t, s, func() {
			if rec := mskCall(t, s, "/v1/dicom/"+c.action, c.contentType, c.body); rec.Code != c.status {
				t.Errorf("%s: %d %s", c.action, rec.Code, rec.Body.String())
			}
		})
		// The write guard of every route records the request as well.
		all := len(events)
		events = slices.DeleteFunc(events, func(e audit.AuditEvent) bool { return e.Action == "write./v1/dicom/"+c.action })
		if len(events) != all-1 {
			t.Errorf("%s: %d events of the write guard", c.action, all-len(events))
		}
		want := audit.AuditEvent{Actor: "alice", Action: "dicom." + c.action, Resource: "/v1/dicom/" + c.action, Collection: c.collection,
			Result: map[bool]string{true: "ok", false: "fail"}[c.status == http.StatusCreated], IP: "192.0.2.1"}
		wantDicomEvent(t, c.action, events, want, dicomAuditDetail{Status: c.status, SubjectID: c.subject})
	}
}
