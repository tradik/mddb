package main

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/storage"
	"mddb/internal/volume"

	bolt "go.etcd.io/bbolt"
)

// Synthetic studies for the timeline and the comparison. A slice has 10×10
// voxels: some of 40 HU, the rest of 200 HU, so the first number is the
// fraction in -20..100 in percent.

const cmpCollection = "docs"

// cmpSeries describes a stored series. The zero value of a field means the
// ordinary case.
type cmpSeries struct {
	study, series int
	date          string
	soft          int                 // voxels of 40 HU in every slice
	slices        int                 // default 4
	meta          map[string][]string // replaces metadata; nil values remove it
	header        func(*volume.Manifest)
	noPixels      bool
}

func (c cmpSeries) studyKey() string { return fmt.Sprintf("dicom/1.%d", c.study) }
func (c cmpSeries) key() string      { return fmt.Sprintf("%s/2.%d.%d", c.studyKey(), c.study, c.series) }

// cmpSoftSlice is one slice of stored values, which rescale by -1024.
func cmpSoftSlice(soft int) []uint16 {
	values := make([]uint16, 100)
	for i := range values {
		values[i] = 1224
		if i < soft {
			values[i] = 1064
		}
	}
	return values
}

func cmpHeader(change func(*volume.Manifest)) volume.Manifest {
	header := volumeHeader(10, 10)
	header.PixelSpacing = &volume.PixelSpacing{Row: 0.5, Col: 0.5, Anatomical: true}
	if change != nil {
		change(&header)
	}
	return header
}

func cmpStoredVolume(t *testing.T, s *Server, docID string, header volume.Manifest, slices ...[]uint16) volume.Manifest {
	t.Helper()
	w, err := s.newVolumeWriter(cmpCollection, docID, header)
	if err != nil {
		t.Fatal(err)
	}
	for i, values := range slices {
		slice := volumeSliceAt(2 * i)
		slice.Hounsfield = true
		if err := w.writeSlice(slice, values); err != nil {
			t.Fatal(err)
		}
	}
	m, err := w.finish()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// cmpStoredSeries writes the series document and its pixels and returns its key.
func cmpStoredSeries(t *testing.T, s *Server, c cmpSeries) string {
	t.Helper()
	if c.slices == 0 {
		c.slices = 4
	}
	meta := map[string][]string{
		metaKind: {dicomKindSeries}, metaParent: {c.studyKey()}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {c.date},
		dicomMetaStudyUID: {fmt.Sprintf("1.%d", c.study)}, dicomMetaSeriesUID: {fmt.Sprintf("2.%d.%d", c.study, c.series)},
		dicomMetaModality: {"CT"}, dicomMetaBodyPart: {"PART-A"}, dicomMetaFrameOfRef: {fmt.Sprintf("3.%d", c.study)},
		dicomMetaSliceCount: {fmt.Sprint(c.slices)}, dicomMetaSliceThickness: {"2"}, dicomMetaPixelSpacing: {`0.5\0.5`},
		dicomMetaKernel: {"K40"}, dicomMetaKvp: {"120"}, dicomMetaContrast: {"no"}, dicomMetaOrientation: {`1\0\0\0\1\0`},
		dicomMetaCoverageMm: {fmt.Sprint(2 * c.slices)}, dicomMetaBurnedIn: {"no"}, dicomMetaHasPixels: {"true"},
		dicomMetaCalibrated: {"true"}, dicomMetaImportState: {dicomImportComplete},
	}
	maps.Copy(meta, c.meta)
	maps.DeleteFunc(meta, func(_ string, values []string) bool { return values == nil })
	doc := addTestDoc(t, s, cmpCollection, c.key(), dicomDocumentLang, "a series", meta)
	if !c.noPixels {
		slices := make([][]uint16, c.slices)
		for i := range slices {
			slices[i] = cmpSoftSlice(c.soft)
		}
		cmpStoredVolume(t, s, doc.ID, cmpHeader(c.header), slices...)
	}
	return c.key()
}

// cmpHistory stores one study per value, a month apart, and returns the keys.
func cmpHistory(t *testing.T, s *Server, soft ...int) []string {
	t.Helper()
	keys := make([]string, len(soft))
	for i, n := range soft {
		keys[i] = cmpStoredSeries(t, s, cmpSeries{study: i + 1, series: 1, date: fmt.Sprintf("2025-%02d-10", i+1), soft: n})
	}
	return keys
}

// cmpCall posts a comparison as alice and requires the status.
func cmpCall(t *testing.T, s *Server, status int, body string) string {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/dicom/compare", strings.NewReader(body), nil)
	if rec.Code != status {
		t.Fatalf("%s: %d %s, want %d", body, rec.Code, rec.Body.String(), status)
	}
	return rec.Body.String()
}

const cmpSubject = `"collection":"docs","subjectId":"S1","bodyPart":"PART-A","modality":"CT"`

// cmpResult compares subject S1 with more parameters, or the given body.
func cmpResult(t *testing.T, s *Server, more string) imgcompare.Result {
	t.Helper()
	body := `{` + cmpSubject + more + `}`
	if strings.HasPrefix(more, "{") {
		body = more
	}
	var r imgcompare.Result
	if err := json.Unmarshal([]byte(cmpCall(t, s, http.StatusOK, body)), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// cmpMeasure finds a measure of point i.
func cmpMeasure(t *testing.T, r imgcompare.Result, i int, id string) imgcompare.MeasureResult {
	t.Helper()
	for _, m := range r.Points[i].Measures {
		if m.Measure == id {
			return m
		}
	}
	t.Fatalf("point %d has no measure %s: %+v", i, id, r.Points[i])
	return imgcompare.MeasureResult{}
}

func cmpHasCaveat(r imgcompare.Result, part string) bool {
	return strings.Contains(strings.Join(r.Summary.Caveats, "\n"), part)
}

// cmpKeys are the series keys of the points.
func cmpKeys(r imgcompare.Result) string {
	keys := make([]string, len(r.Points))
	for i := range r.Points {
		keys[i] = r.Points[i].SeriesKey
	}
	return strings.Join(keys, " ")
}

// cmpBreakDoc makes a stored document unreadable.
func cmpBreakDoc(t *testing.T, s *Server, key, lang string) {
	t.Helper()
	if err := s.DBUpdateC(cmpCollection, func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("docs")).Put(storage.DocKey(cmpCollection, genID(cmpCollection, key, lang)), []byte("{"))
	}); err != nil {
		t.Fatal(err)
	}
}

// cmpStoredStudy writes a study document.
func cmpStoredStudy(t *testing.T, s *Server, study int, date string, more map[string][]string) string {
	t.Helper()
	key := cmpSeries{study: study}.studyKey()
	meta := map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {date},
		dicomMetaStudyUID: {fmt.Sprintf("1.%d", study)}, dicomMetaModality: {"CT"}, dicomMetaBodyPart: {"PART-A"}}
	maps.Copy(meta, more)
	addTestDoc(t, s, cmpCollection, key, dicomDocumentLang, "a study", meta)
	return key
}

// cmpImaging stores studies on the server of the output-schema test and
// opens the module, without authentication, for one call.
func cmpImaging(t *testing.T, s *Server) func() {
	t.Helper()
	features, allowed := s.Features, s.Dicom.AllowNoAuth
	switchModules(t, s, FeatureDicom)
	s.Dicom.AllowNoAuth = true
	cmpHistory(t, s, 20, 21, 20, 21, 20, 40)
	cmpStoredSeries(t, s, cmpSeries{study: 7, series: 1, date: "2025-07-10", soft: 60, slices: 5})
	cmpStoredSeries(t, s, cmpSeries{study: 8, series: 1, date: "2025-08-10", soft: 60, meta: map[string][]string{
		dicomMetaGeometryIssues: {"sliceGap"}}})
	for n := 21; n < 23; n++ {
		cmpStoredSeries(t, s, cmpSeries{study: n, series: 1, date: fmt.Sprintf("2024-01-%d", n), soft: 3 * n, slices: 1, meta: map[string][]string{
			dicomMetaBodyPart: {"PART-B"}}})
	}
	text := map[string][]string{dicomMetaDescription: {"text"}}
	study := cmpStoredStudy(t, s, 9, "2025-09-10", text)
	text[dicomMetaGeometryIssues] = []string{"irregularSpacing"}
	key := cmpStoredSeries(t, s, cmpSeries{study: 9, series: 1, date: "2025-09-10", meta: text})
	addTestDoc(t, s, cmpCollection, study+"/findings/a", "en", "Text.", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {key},
		dicomMetaSliceIndex: {"1"}, dicomMetaSource: {"agent"}})
	mskStoreSlice(t, s, cmpCollection, key)
	s3Grown(t, s, key, 4, 0, 100, 1)
	described := dicomNewDescription{model: "eyes-1", language: "en", indexes: []int{0}, orientation: dicomOrientationUnknown}
	addTestDoc(t, s, cmpCollection, key+"/descriptions/a", dicomDocumentLang, "Text.",
		described.meta(&storage.Doc{Key: key, Meta: map[string][]string{dicomMetaSubjectID: {"S1"}}}))
	return func() { s.Features, s.Dicom.AllowNoAuth = features, allowed }
}

func cmpTimelineCases() []outputCase {
	return []outputCase{
		{name: "studies", args: map[string]any{"collection": cmpCollection, "subjectId": "S1"}, prepare: cmpImaging},
		{name: "none", args: map[string]any{"collection": cmpCollection, "subjectId": "S9"}, prepare: cmpImaging},
	}
}

func cmpCompareCases() []outputCase {
	args := func(bodyPart string, percent float64) map[string]any {
		return map[string]any{"collection": cmpCollection, "subjectId": "S1", "bodyPart": bodyPart, "modality": "CT", "minChangePercent": percent}
	}
	return []outputCase{
		{name: "history", args: args("PART-A", 20), prepare: cmpImaging},
		{name: "threshold", args: args("PART-B", 1), prepare: cmpImaging},
	}
}
