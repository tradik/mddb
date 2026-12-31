package main

import (
	"bytes"
	"context"
	"errors"
	"math"
	"mime/multipart"
	"strconv"
	"strings"
	"testing"
)

// Every limit answers 413 and names the setting.
func TestDicomImportLimits(t *testing.T) {
	s := impServer(t)
	s.Dicom.MaxSeriesBytes = 24
	a := impWant(t, impUpload(t, s, nil, impFile(1), impFile(2), impFile(3)), 413)
	allOf(t, "the error", a.Error, dicomMaxSeriesBytesEnv)
	// The stored slices count too.
	impWant(t, impUpload(t, s, nil, impFile(1), impFile(2)), 200)
	impWant(t, impUpload(t, s, nil, impFile(3)), 413)

	s.Dicom.MaxUploadBytes = 4000
	z := impZip(t, impEntry{"a", append(impFile(1), make([]byte, 2000)...)}, impEntry{"zeros", make([]byte, 5000)})
	_, parts := s.splitDicomUploads(impHeaders(t, z))
	sources, err := openDicomParts(parts, 4000)
	if err != nil || len(sources.files) != 2 || sources.left != 32000 {
		t.Fatalf("%v %+v", err, sources)
	}
	defer sources.close()
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs"}, result: &dicomImportResult{}}
	sources.left = 100
	if _, err := im.readDicomHeaders(t.Context(), sources.files); !errors.Is(err, errDicomInflated) {
		t.Errorf("first pass: %v", err)
	}
	sources.left = 1 << 20
	inv, err := im.readDicomHeaders(t.Context(), sources.files)
	if err != nil {
		t.Fatal(err)
	}
	sources.left = 100
	if err := im.importStudy(t.Context(), inv.studies[0]); !errors.Is(err, errDicomInflated) {
		t.Errorf("second pass: %v", err)
	}

	a = impWant(t, impUpload(t, s, nil, append(impFile(1), make([]byte, 4000)...)), 413)
	allOf(t, "the error", a.Error, dicomMaxUploadBytesEnv)
	old := uploadBodyLimit
	uploadBodyLimit = 100
	defer func() { uploadBodyLimit = old }()
	a = impWant(t, impUpload(t, s, nil, make([]byte, 8000)), 413)
	allOf(t, "the error", a.Error, "too large")
}

// impHeaders are the parsed headers of uploaded files.
func impHeaders(t *testing.T, files ...[]byte) (out []*multipart.FileHeader) {
	t.Helper()
	for _, f := range files {
		out = append(out, covJFileHeader(t, "x", f, 1))
	}
	return out
}

// A ZIP is bounded before its directory is in memory, and damaged ones are
// refused without an import.
func TestDicomImportSources(t *testing.T) {
	s := impServer(t)
	entries := make([]impEntry, dicomMaxEntries+1)
	for i := range entries {
		entries[i].name = strconv.Itoa(i)
	}
	entries[0].data = impFile(1)
	many := impZip(t, entries...)
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, many), 413).Error, "more than 20000 files")

	long := make([]impEntry, 200)
	for i := range long {
		long[i].name = strings.Repeat("n", 60000)
	}
	long[0].data = impFile(1)
	huge := impZip(t, long...)
	if _, err := openBoundedZip(bytes.NewReader(huge), int64(len(huge))); !errors.Is(err, errZipDirectory) {
		t.Errorf("a directory of 12 MB: %v", err)
	}
	stored := impSeriesZip(t, 1)
	at := bytes.Index(stored, []byte("PK\x01\x02"))
	stored[at+10] = 99 // a compression method nobody knows
	for name, data := range map[string][]byte{
		"too long a directory": huge, "unknown compression": stored, "not a ZIP": []byte(zipMagic + "x"), "no DICOM": impZip(t, impEntry{"d/", nil}, impEntry{"a", []byte("x")}),
	} {
		if files, parts := s.splitDicomUploads(impHeaders(t, data)); len(parts) != 0 || len(files) != 1 {
			t.Errorf("%s: taken for DICOM", name)
		}
	}
	// Files that change between the look and the import.
	broken := &multipart.FileHeader{}
	if files, _ := s.splitDicomUploads([]*multipart.FileHeader{broken}); len(files) != 1 {
		t.Error("an unreadable part is not left to the upload")
	}
	fresh := impHeaders(t, []byte("x"), impFile(1))
	for i, part := range []dicomPart{{header: fresh[0], number: 1, zip: true}, {header: broken, number: 2, zip: true}} {
		_, err := openDicomParts([]dicomPart{part}, math.MaxInt64)
		if err == nil || !strings.Contains(err.Error(), "uploaded file "+strconv.Itoa(i+1)) {
			t.Errorf("part %d: %v", i+1, err)
		}
	}
	plain := make([]dicomPart, dicomMaxEntries+1)
	for i := range plain {
		plain[i].header = fresh[1]
	}
	if _, err := openDicomParts(plain, math.MaxInt64); !errors.Is(err, errDicomTooManyFiles) {
		t.Errorf("too many plain files: %v", err)
	}
	// An entry of an unknown compression next to a good one is a problem.
	two := impSeriesZip(t, 1, 2)
	at = bytes.Index(two, []byte("PK\x01\x02"))
	two[at+10] = 99
	a := impWant(t, impUpload(t, s, nil, two), 200)
	if len(a.Problems) != 1 || a.Problems[0].Message != "the file cannot be read" {
		t.Errorf("%+v", a.Problems)
	}
}

func TestDicomInventoryLimit(t *testing.T) {
	s := impServer(t)
	im := &dicomImport{s: s, req: &dicomImportRequest{subjectID: "S"}, result: &dicomImportResult{}}
	files := make([]dicomFile, dicomMaxUploadSeries+1)
	for i := range files {
		files[i] = impSource(i+1, impFile(1, dicomElement{0x0020, 0x000E, "UI", "2.25." + strconv.Itoa(i+1)}), nil)
	}
	if _, err := im.readDicomHeaders(t.Context(), files); !errors.Is(err, errDicomTooManySeries) {
		t.Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := im.readDicomHeaders(ctx, files); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if err := im.run(ctx, []dicomPart{{header: impHeaders(t, impFile(1))[0], number: 1}}); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}
