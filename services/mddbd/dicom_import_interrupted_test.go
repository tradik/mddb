package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mddb/internal/dicom"
	"mddb/internal/volume"
	"net/http/httptest"
	"strings"
	"testing"
)

// A file that is another one at the second look is not stored.
func TestDicomImportFileChanged(t *testing.T) {
	s := impServer(t)
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	file := impSource(1, impFile(1), nil)
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{file})
	if err != nil {
		t.Fatal(err)
	}
	inv.studies[0].series[0].images[0].file = impSource(1, impFile(1,
		dicomElement{0x0028, 0x0011, "US", uint16Value(1)}, dicomElement{0x7FE0, 0x0010, "OW", "abcd"}), nil)
	if err := im.importStudy(t.Context(), inv.studies[0]); err == nil || !strings.Contains(err.Error(), "storing a DICOM series failed") {
		t.Errorf("%v", err)
	}
	if _, err := s.dicomSubject(&dicomImportRequest{}, &dicom.Identity{PatientID: "SECRET"}); err != nil {
		t.Error(err)
	}
	s.Dicom.PseudonymKey = nil
	if _, err := s.dicomSubject(&dicomImportRequest{}, &dicom.Identity{PatientID: "SECRET"}); !errors.Is(err, errDicomNeedsSubject) {
		t.Errorf("a pseudonym without a key: %v", err)
	}
}

// impSource is a file held in memory; before runs each time it is opened for
// the second pass.
func impSource(entry int, data []byte, before func()) dicomFile {
	opened := 0
	return dicomFile{entry: entry, open: func() (io.ReadCloser, error) {
		if opened++; opened > 1 && before != nil {
			before()
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}}
}

// What happens to the series while its pixels are read decides how the import
// ends.
func TestDicomImportInterrupted(t *testing.T) {
	docID := genID("docs", impSeriesKey, "en_US")
	for name, tc := range map[string]struct {
		during func(t *testing.T, s *Server, cancel func())
		want   string
		state  string // of the document afterwards; "-" for none
	}{
		"deleted": {func(t *testing.T, s *Server, _ func()) {
			if err := s.deleteDocumentInternal("docs", impSeriesKey, "en_US"); err != nil {
				t.Error(err)
			}
		}, "the series was deleted during the import", "-"},
		"changed": {func(t *testing.T, s *Server, _ func()) {
			if _, _, err := s.addDocument("docs", impSeriesKey, "en_US", map[string][]string{"reviewStatus": {"mine"}}, "x", 0, false); err != nil {
				t.Error(err)
			}
		}, "changed during the import", "partial"},
		"other pixels": {func(t *testing.T, s *Server, _ func()) {
			storeVolume(t, s, "docs", docID, 4, 4, 0)
		}, "another subject", "partial"},
		"cancelled":    {func(_ *testing.T, _ *Server, cancel func()) { cancel() }, "context canceled", "partial"},
		"storage gone": {func(t *testing.T, s *Server, _ func()) { closeStorage(t, s, "docs") }, "storing a DICOM series failed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := impServer(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
			inv, err := im.readDicomHeaders(ctx, []dicomFile{impSource(1, impFile(1), func() { tc.during(t, s, cancel) })})
			if err != nil {
				t.Fatal(err)
			}
			if err = im.importStudy(ctx, inv.studies[0]); err == nil {
				err = im.nothingStored()
			}
			allOf(t, "the error", err.Error(), tc.want)
			noneOf(t, "the error", err.Error(), dicomPrivate...)
			if tc.state == "" {
				return
			}
			doc, err := s.loadDocByRef("docs", impSeriesKey, "en_US")
			switch {
			case tc.state == "-":
				if !errors.Is(err, errDocNotFound) || volumeKeys(t, s, "docs", docID) != 0 {
					t.Errorf("left behind: %v, %d keys", err, volumeKeys(t, s, "docs", docID))
				}
			case err != nil:
				t.Fatal(err)
			default:
				impMeta(t, doc, "importState", tc.state)
			}
		})
	}
	// Between two images the end of the request stops the import.
	s := impServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	inv, err := im.readDicomHeaders(ctx, []dicomFile{impSource(1, impFile(1), cancel), impSource(2, impFile(2), nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := im.importStudy(ctx, inv.studies[0]); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

// A schema that does not fit, a full collection and damaged stored pixels.
func TestDicomImportRefusedByTheServer(t *testing.T) {
	s := impServer(t)
	if err := s.SchemaManager.Set("docs", `{"required":["owner"]}`); err != nil {
		t.Fatal(err)
	}
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, impFile(1)), 400).Error, "schema")
	if err := s.SchemaManager.Set("docs", `{"properties":{"kind":{"enum":["dicomStudy"]}}}`); err != nil {
		t.Fatal(err)
	}
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, impFile(1)), 400).Error, "schema")
	if _, err := s.loadDocByRef("docs", impSeriesKey, "en_US"); !errors.Is(err, errDocNotFound) {
		t.Errorf("a refused series: %v", err)
	}
	if err := s.SchemaManager.Delete("docs"); err != nil {
		t.Fatal(err)
	}
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	changeVolumeValue(t, s, volumeRef{"docs", genID("docs", impSeriesKey, "en_US")}, volume.ManifestKey, []byte("{"))
	impWant(t, impUpload(t, s, nil, impFile(1)), 500)

	rec := httptest.NewRecorder()
	writeDicomUploadError(rec, &ReadOnlyError{Collection: "docs"})
	if rec.Code != 403 {
		t.Errorf("read-only: %d", rec.Code)
	}
	if err := dicomStoreFailure(errors.New("/tmp/PHANTOM")); strings.Contains(err.Error(), "PHANTOM") {
		t.Errorf("%v", err)
	}
	if err := (&volumeWriteError{errors.New("x")}); err.Error() != "x" {
		t.Error("the cause is lost")
	}
	if p := dicomFileProblem(dicom.ErrPixelData); p != dicom.ErrPixelData.Error() {
		t.Error(p)
	}
}
