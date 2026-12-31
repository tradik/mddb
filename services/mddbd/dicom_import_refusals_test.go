package main

import (
	"bytes"
	"errors"
	"image/color"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// impTruncated makes the pixel data of a file longer than the file is: the header
// reads well, the pixels do not.
func impTruncated(n int) []byte { f := impFile(n); return f[:len(f)-2] }

// With the module off an upload is what it was; without authentication DICOM
// is refused and nothing else is.
func TestDicomImportGates(t *testing.T) {
	s := impServer(t)
	s.Dicom.AllowNoAuth = false
	am := s.AuthManager
	s.AuthManager = nil
	rec := impUpload(t, s, nil, impFile(1))
	allOf(t, "the refusal", impWant(t, rec, 403).Error, "MDDB_DICOM_ALLOW_NO_AUTH")
	if rec := uploadFile(t, s, "a.md", []byte("x"), covJFields); rec.Code != 200 {
		t.Errorf("markdown without authentication: %d", rec.Code)
	}
	s.AuthManager = am
	if rec := impPost(t, s, map[string]string{"collection": "secret"}, covJFile{"a", impFile(1)}); rec.Code != 403 {
		t.Errorf("no write permission: %d", rec.Code)
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	if rec := impUpload(t, s, map[string]string{"lang": ""}, impFile(1)); rec.Code != 400 || !strings.Contains(rec.Body.String(), "missing required fields") {
		t.Errorf("module off, no language: %d %s", rec.Code, rec.Body)
	}
	if rec := impUpload(t, s, nil, impFile(1)); strings.Contains(rec.Body.String(), "studies") {
		t.Errorf("module off, imported: %s", rec.Body)
	}
}

// DICOM and other files in one upload each go their way.
func TestDicomImportMixedUpload(t *testing.T) {
	s := impServer(t)
	a := impWant(t, impPost(t, s, nil, covJFile{"note.md", []byte("hello")}, covJFile{"x", impFile(1)}, covJFile{"y", impTruncated(2)}), 200)
	if a.Added != 2 || a.Failed != 1 || len(a.Results) != 1 || len(a.Studies) != 1 || a.Problems[0].Entry != 3 || a.Problems[0].File != 0 {
		t.Errorf("%+v", a)
	}
	impDoc(t, s, "note")
	a = impWant(t, impPost(t, s, map[string]string{"extractImages": "true"}, covJFile{"p.png", solidPNG(2, 2, color.NRGBA{A: 255})}, covJFile{"x", impFile(1)}), 200)
	if a.Failed != 1 || len(a.Errors) != 1 || len(a.Studies) != 1 {
		t.Errorf("%+v", a)
	}
	none := map[string]string{"lang": ""}
	impWant(t, impUpload(t, s, none, impFile(1)), 200)
	if rec := impPost(t, s, none, covJFile{"note.md", []byte("x")}, covJFile{"x", impFile(1)}); rec.Code != 400 {
		t.Errorf("a text without a language: %d", rec.Code)
	}
}

// Files that are left out are named by their number, with the reason.
func TestDicomImportProblems(t *testing.T) {
	s := impServer(t)
	a := impWant(t, impUpload(t, s, nil, impZip(t,
		impEntry{"DICOMDIR", impFile(0, dicomElement{0x7FE0, 0x0010, "OW", ""})},
		impEntry{"1", impFile(1)}, impEntry{"2", impFile(2)}, impEntry{"3", impFile(3)},
		impEntry{"4", impTruncated(4)},
		impEntry{"5", impFile(5, dicomElement{0x0010, 0x0020, "LO", ""})},
		impEntry{"6", impFile(6, dicomElement{0x0010, 0x0020, "LO", "SECRET-2"})},
		impEntry{"7", impFile(7, dicomElement{0x0020, 0x000D, "UI", "../2.25.1"})},
		impEntry{"8", impFile(8, dicomElement{0x0028, 0x1053, "DS", "0"})},
		impEntry{"9", impFile(9, dicomElement{0x0020, 0x0037, "DS", `0\1\0\0\0\-1`})},
		impEntry{"10", impFile(10, dicomElement{0x0028, 0x0100, "US", "\x10"})}, // a value of one byte
	)), 200)
	want := map[int]string{
		1: "no image", 5: "data ends early", 6: "no patient ID", 7: "another patient",
		8: "UID is missing or malformed", 9: "slope is 0", 10: "differs from the rest",
	}
	for _, p := range a.Problems {
		if p.File != 1 || want[p.Entry] == "" && p.Entry != 11 || !strings.Contains(p.Message, want[p.Entry]) {
			t.Errorf("problem %+v", p)
		}
		delete(want, p.Entry)
	}
	if len(want) != 0 || a.Failed != len(a.Problems)-1 {
		t.Errorf("missing %v, failed %d of %d", want, a.Failed, len(a.Problems))
	}
	if got := impStored(t, s, impSeriesKey); !slices.Equal(got, []int{10, 20, 30}) {
		t.Errorf("stored %v", got)
	}
}

// Without one stored series the upload fails with the first reason.
func TestDicomImportNothingStored(t *testing.T) {
	s := impServer(t)
	a := impWant(t, impUpload(t, s, nil, impFile(1, dicomElement{0x7FE0, 0x0010, "OW", ""})), 400)
	allOf(t, "the error", a.Error, "entry 1", "no image")
	im := &dicomImport{s: s, result: &dicomImportResult{}}
	allOf(t, "the error", im.nothingStored().Error(), "no DICOM image")
	for range dicomMaxProblems + 5 {
		im.fail(dicomFile{entry: 1}, "x")
	}
	if len(im.result.Problems) != dicomMaxProblems || im.result.failed != dicomMaxProblems+5 {
		t.Errorf("%d problems listed, %d counted", len(im.result.Problems), im.result.failed)
	}
}

// Compressed images are stored as metadata; so is a series of which no image
// can be decoded.
func TestDicomImportMetadataOnly(t *testing.T) {
	s := impServer(t)
	a := impWant(t, impUpload(t, s, nil, impJPEG(1), impJPEG(2), impJPEG(5)), 200)
	r := a.Studies[0].Series[0]
	if r.HasPixels || r.SliceCount != 3 || r.ImportState != "complete" || !strings.Contains(r.Reason, "transfer syntax") || a.Failed != 0 {
		t.Errorf("%+v", r)
	}
	doc := impDoc(t, s, impSeriesKey)
	impMeta(t, doc, "hasPixels", "false")
	impMeta(t, doc, "geometryIssues", "sliceGap")
	impMeta(t, doc, "coverageMm", "6.250")
	allOf(t, "the text", doc.ContentMD, "- **Pixels:** not stored")
	a = impWant(t, impUpload(t, s, nil, impJPEG(1)), 200)
	if r := a.Studies[0].Series[0]; r.SliceCount != 3 || a.Updated != 1 {
		t.Errorf("%+v", r)
	}
	a = impWant(t, impUpload(t, s, nil, impTruncated(1)), 200)
	if r := a.Studies[0].Series[0]; r.HasPixels || r.Reason != "none of the images could be decoded" || a.Failed != 1 {
		t.Errorf("%+v", r)
	}
	many := impJPEG(1, dicomElement{0x0028, 0x0008, "IS", "4001"})
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, many), 413).Error, "more than 4000 slices")
}

// impRLE is a file whose run-length encoded pixels are broken in a way only
// decoding shows.
func impRLE(n int) []byte {
	f := bytes.Replace(impFile(n, dicomElement{0x7FE0, 0x0010, "OW", ""}), []byte("1.2.840.10008.1.2.1\x00"), []byte("1.2.840.10008.1.2.5\x00"), 1)
	f = append(f, "\xE0\x7F\x10\x00OB\x00\x00\xFF\xFF\xFF\xFF"+"\xFE\xFF\x00\xE0\x00\x00\x00\x00"+"\xFE\xFF\x00\xE0\x40\x00\x00\x00"...)
	return append(append(f, make([]byte, 64)...), "\xFE\xFF\xDD\xE0\x00\x00\x00\x00"...)
}

// An image that fails while it is decoded is left out, the others are stored.
func TestDicomImportUndecodable(t *testing.T) {
	s := impServer(t)
	a := impWant(t, impUpload(t, s, nil, impRLE(1), impFile(2)), 200)
	if a.Failed != 1 || a.Problems[0].Entry != 1 || a.Studies[0].Series[0].SliceCount != 1 {
		t.Errorf("%+v", a)
	}
}

// Image files alone have no document to belong to.
func TestUploadOnlyImages(t *testing.T) {
	s := impServer(t)
	png := covJFile{"p.png", solidPNG(2, 2, color.NRGBA{A: 255})}
	if rec := impPost(t, s, map[string]string{"extractImages": "true"}, png, png); rec.Code != 400 || !strings.Contains(rec.Body.String(), "only image files") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	a := impWant(t, impPost(t, s, map[string]string{"extractImages": "true"}, png, png, covJFile{"x", impFile(1)}), 200)
	if a.Added != 1 || a.Failed != 1 || len(a.Errors) != 1 {
		t.Errorf("next to DICOM: %+v", a)
	}
	impWant(t, impPost(t, s, map[string]string{"extractImages": "true"}, png, covJFile{"note.md", []byte("x")}), 200)
	unreadable := &multipart.FileHeader{Filename: "p.png"}
	if rest, assets := splitImageUploads([]*multipart.FileHeader{unreadable}); len(rest) != 1 || len(assets) != 0 {
		t.Error("an unreadable image is not left to fail as a file")
	}
}

func TestDicomImportHelpers(t *testing.T) {
	for in, want := range map[string]string{" a \n b\xff": "a b", "żżżż": "żż", "abcde f": "abcde"} {
		if got := clipDicomText(in, 5); got != want {
			t.Errorf("clip %q = %q", in, got)
		}
	}
	for _, tc := range [][3]string{{"yes", "no", "yes"}, {"no", "no", "no"}, {"no", "unknown", "unknown"}} {
		if got := combineBurnedIn(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%v: %s", tc, got)
		}
	}
	got := dicomGeometryIssues(dicom.Geometry{Duplicates: []int{1}, Gaps: []dicom.Gap{{}}, IrregularSpacing: true})
	if !slices.Equal(got, []string{"duplicatePosition", "irregularSpacing", "sliceGap"}) {
		t.Error(got)
	}
	// Two pictures that differ in one property are not of one volume.
	base := func() *dicomVolumePlan {
		return newDicomVolumePlan(&dicomImage{header: sliceHeader(&impParse(t, impFile(1)).Tech)}, "CT")
	}
	for name, change := range map[string]func(*volume.Manifest){
		"no spacing": func(m *volume.Manifest) { m.PixelSpacing = nil }, "spacing": func(m *volume.Manifest) { m.PixelSpacing.Row = 0.9 },
		"no geometry": func(m *volume.Manifest) { m.Geometry = nil }, "padding": func(m *volume.Manifest) { m.PaddingValue = new(5) },
	} {
		a, b := base(), base()
		if !a.sameFormat(b) {
			t.Fatal("equal pictures differ")
		}
		a.header.PaddingValue = new(4)
		change(&b.header)
		if a.sameFormat(b) || b.sameFormat(a) {
			t.Errorf("%s: taken for the same", name)
		}
	}
}

func impParse(t *testing.T, data []byte) *dicom.Instance {
	t.Helper()
	in, err := dicom.Parse(bytes.NewReader(data), dicom.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// A database that takes no writes refuses them before the handler runs.
func TestGuardWriteWhileReadOnly(t *testing.T) {
	bg := &backgroundFreelist{err: errors.New("bad page"), clock: newStartupClock()}
	bg.done.Store(true)
	rec := httptest.NewRecorder()
	(&Server{freelistLoad: bg}).guardWrite(func(http.ResponseWriter, *http.Request) { t.Error("the handler ran") })(
		rec, httptest.NewRequest(http.MethodPost, "/v1/upload", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
