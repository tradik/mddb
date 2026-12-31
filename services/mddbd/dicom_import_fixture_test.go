package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"mddb/internal/storage"
)

// impWith returns elements with some replaced or added; an empty value removes
// one.
func impWith(base []dicomElement, changes ...dicomElement) []dicomElement {
	out := slices.Clone(base)
	for _, c := range changes {
		out = slices.DeleteFunc(out, func(e dicomElement) bool { return e.group == c.group && e.element == c.element })
		if c.value != "" {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b dicomElement) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.element, b.element))
	})
	return out
}

const (
	impStudyKey  = "dicom/2.25.31338"
	impSeriesKey = "dicom/2.25.31338/2.25.40000"
)

// impPixels is a 2×3 slice whose stored values are n*10 and up.
func impPixels(n int) string {
	var b string
	for i := range 6 {
		b += uint16Value(uint16(n*10 + i)) // #nosec G115 -- small
	}
	return b
}

// impSlice are the elements of slice n of a synthetic CT series, 1.25 mm up
// for each n.
func impSlice(n int, changes ...dicomElement) []dicomElement {
	base := impWith(ctElements(),
		dicomElement{0x0008, 0x0018, "UI", fmt.Sprintf("2.25.5%04d", n)},
		dicomElement{0x0020, 0x000E, "UI", "2.25.40000"},
		dicomElement{0x0020, 0x0013, "IS", strconv.Itoa(n)},
		dicomElement{0x0020, 0x0032, "DS", fmt.Sprintf(`-10\-20\%g`, 1.25*float64(n))},
		dicomElement{0x0020, 0x0052, "UI", "2.25.31339"},
		dicomElement{0x0028, 0x0002, "US", uint16Value(1)},
		dicomElement{0x0028, 0x0004, "CS", "MONOCHROME2"},
		dicomElement{0x0028, 0x0100, "US", uint16Value(16)},
		dicomElement{0x0028, 0x0101, "US", uint16Value(16)},
		dicomElement{0x0028, 0x0102, "US", uint16Value(15)},
		dicomElement{0x0028, 0x0103, "US", uint16Value(0)},
		dicomElement{0x7FE0, 0x0010, "OW", impPixels(n)},
	)
	return impWith(base, changes...)
}

func impFile(n int, changes ...dicomElement) []byte { return testDicomFile(impSlice(n, changes...)...) }

// impJPEG is a file whose pixels are compressed in a way the reader does not
// decode.
func impJPEG(n int, changes ...dicomElement) []byte {
	return bytes.Replace(impFile(n, changes...), []byte("1.2.840.10008.1.2.1\x00"), []byte("1.2.840.10008.1.2.4\x2e"), 1)
}

// impEntry is one entry of a ZIP.
type impEntry struct {
	name string
	data []byte
}

func impZip(t *testing.T, entries ...impEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, e := range entries {
		w, err := z.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// impSeriesZip is a ZIP of the given slices.
func impSeriesZip(t *testing.T, numbers ...int) []byte {
	t.Helper()
	entries := make([]impEntry, len(numbers))
	for i, n := range numbers {
		entries[i] = impEntry{fmt.Sprintf("IM%d", n), impFile(n)}
	}
	return impZip(t, entries...)
}

func impServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	s.Dicom.PseudonymKey = []byte("0123456789abcdef0123456789abcdef")
	return s
}

// impUpload posts files, named so that a leak of the name shows, as alice.
func impUpload(t *testing.T, s *Server, fields map[string]string, files ...[]byte) *httptest.ResponseRecorder {
	t.Helper()
	parts := make([]covJFile, len(files))
	for i, f := range files {
		parts[i] = covJFile{"PHANTOM.dcm", f}
	}
	return impPost(t, s, fields, parts...)
}

func impPost(t *testing.T, s *Server, fields map[string]string, files ...covJFile) *httptest.ResponseRecorder {
	t.Helper()
	all := map[string]string{"collection": "docs", "lang": "en_US"}
	for k, v := range fields {
		all[k] = v
	}
	body, contentType := covJMultipart(t, all, files)
	req := httptest.NewRequest(http.MethodPost, "/v1/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	asUser(alice, http.HandlerFunc(s.handleUpload)).ServeHTTP(rec, req)
	return rec
}

// impAnswer is an upload's answer as a client reads it.
type impAnswer struct {
	Added, Updated, Failed, Skipped int
	Errors                          []string
	Results                         []UploadResponse
	Studies                         []dicomStudyResult
	Problems                        []dicomImportProblem
	Error                           string
}

// impWant checks the status and decodes the answer, which must hold nothing
// about the person or the file's name.
func impWant(t *testing.T, rec *httptest.ResponseRecorder, status int) impAnswer {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	noneOf(t, "the answer", rec.Body.String(), dicomPrivate[1:]...)
	var a impAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	return a
}

// impDoc loads a document an import wrote.
func impDoc(t *testing.T, s *Server, key string) *storage.Doc {
	t.Helper()
	doc, err := s.loadDocByRef("docs", key, "en_US")
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return doc
}

func impMeta(t *testing.T, doc *storage.Doc, key string, want ...string) {
	t.Helper()
	if got := doc.Meta[key]; !slices.Equal(got, want) {
		t.Errorf("meta.%s = %q, want %q", key, got, want)
	}
}

// impStored are the first pixels of the stored slices, in order.
func impStored(t *testing.T, s *Server, key string) []int {
	t.Helper()
	r, err := s.openVolume("docs", genID("docs", key, "en_US"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int, len(r.manifest.Slices))
	for i := range out {
		values, err := r.readSlice(i, nil)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = int(values[0])
	}
	return out
}
