package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// Shared by the tests of masks.

const mskFormType = "multipart/form-data; boundary=msk"

// mskParts is a form of name and value pairs, in their order.
func mskParts(pairs ...string) string {
	var b strings.Builder
	name := ""
	for i, text := range pairs {
		if i%2 == 0 {
			name = text
			continue
		}
		b.WriteString("--msk\r\nContent-Disposition: form-data; name=\"" + name + "\"")
		if name == dicomMaskFilePart {
			b.WriteString("; filename=\"LEAKNAME\"")
		}
		b.WriteString("\r\n\r\n" + text + "\r\n")
	}
	return b.String() + "--msk--\r\n"
}

// mskForm is the form of a mask import.
func mskForm(collection, key, labels, volume string) string {
	return mskParts("collection", collection, "key", key, "labels", labels, dicomMaskFilePart, volume)
}

// mskBox is the part of a segment request that finds the box of serCT.
const mskBox = `"label":"Box","seeds":[{"slice":2,"row":5,"column":6}],"huMin":400,"huMax":600`

// mskBoxVoxels is the size of that box.
const mskBoxVoxels = 192

// mskCall sends a request as alice. An error must hold no UID and no name.
func mskCall(t *testing.T, s *Server, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, path, strings.NewReader(body), map[string]string{"Content-Type": contentType})
	if text := rec.Body.String(); strings.Contains(text, "LEAK") || rec.Code >= http.StatusBadRequest && strings.Contains(text, "2.25") {
		t.Errorf("%s: an identifier in %s", path, text)
	}
	return rec
}

func mskDecode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) (out T) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%d %s, want %d", rec.Code, rec.Body.String(), status)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// mskSegment grows a region in the series serKey of docs.
func mskSegment(t *testing.T, s *Server, fields string) *dicomMaskAnswer {
	t.Helper()
	return mskDecode[*dicomMaskAnswer](t, mskCall(t, s, "/v1/dicom/segment", "application/json",
		`{"collection":"docs","key":"`+serKey+`",`+fields+`}`), http.StatusCreated)
}

// mskLabels is a label volume of the size of serCT.
func mskLabels(value func(slice, row, col int) byte) string {
	out := make([]byte, 0, serSlices*serRows*serCols)
	for i := range serSlices * serRows * serCols {
		out = append(out, value(i/(serRows*serCols), i/serCols%serRows, i%serCols))
	}
	return string(out)
}

// mskKeys counts the stored slices of the mask with a document ID.
func mskKeys(t *testing.T, s *Server, collection, docID string) int {
	t.Helper()
	n := 0
	if err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		n = len(prefixedKeys(tx.Bucket(bucketVolumes), maskPrefix(collection, docID), isMaskSuffix))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// mskSetSlice replaces a stored slice; nil removes it.
func mskSetSlice(t *testing.T, s *Server, collection, docID string, slice int, value []byte) {
	t.Helper()
	ref := mskRef(t, s, collection, docID)
	if err := s.DBUpdateC(collection, func(tx *bolt.Tx) error {
		b, key := tx.Bucket(bucketVolumes), ref.key(slice)
		if value == nil {
			return b.Delete(key)
		}
		return b.Put(key, value)
	}); err != nil {
		t.Fatal(err)
	}
}

// mskUnnest undoes nestBucket on a slice of a mask in docs.
func mskUnnest(t *testing.T, s *Server, key []byte) {
	t.Helper()
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error { return tx.Bucket(bucketVolumes).DeleteBucket(key) }); err != nil {
		t.Fatal(err)
	}
}

// mskTestBits is the set mskWrite stores.
const mskTestBits = "0123456789abcdef"

// mskRef names the bits a mask document names, or those of mskWrite when there
// is no such document.
func mskRef(t *testing.T, s *Server, collection, docID string) maskRef {
	t.Helper()
	ref := maskRef{collection, docID, mskTestBits}
	if err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		if data := tx.Bucket([]byte("docs")).Get(storage.DocKey(collection, docID)); data != nil {
			doc, err := loadDoc(data)
			if err != nil {
				return err
			}
			ref.bits = first(doc.Meta[dicomMetaMaskBits])
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return ref
}

// mskNextBits makes run, called once, choose the name of the next set of bits.
func mskNextBits(t *testing.T, name string, run func()) {
	t.Helper()
	standard := newMaskBits
	t.Cleanup(func() { newMaskBits = standard })
	newMaskBits = func() string {
		newMaskBits = standard
		run()
		return name
	}
}

// mskDocID is the ID of a mask document in docs.
func mskDocID(key string) string { return genID("docs", key, dicomDocumentLang) }

// mskOf is a mask of the voxels for which in is true.
func mskOf(t *testing.T, dims segment.Dims, in func(slice, row, col int) bool) *segment.Mask {
	t.Helper()
	labels := make([]byte, 0, dims.Slices*dims.Rows*dims.Columns)
	for i := range cap(labels) {
		value := byte(0)
		if in(i/(dims.Rows*dims.Columns), i/dims.Columns%dims.Rows, i%dims.Columns) {
			value = 1
		}
		labels = append(labels, value)
	}
	masks, err := segment.FromLabels(dims, strings.NewReader(string(labels)), []uint8{1})
	if err != nil {
		t.Fatal(err)
	}
	return masks[1]
}

// mskNear requires a number up to rounding.
func mskNear(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 1e-6 }

func mskSegmentCases() []outputCase {
	args := func(more map[string]any) map[string]any {
		out := map[string]any{"collection": "gold", "key": serKey, "label": "box", "seeds": []any{map[string]any{"slice": 2, "row": 5, "column": 6}}}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	return []outputCase{
		{name: "range", args: args(map[string]any{"huMin": 400, "huMax": 600}), prepare: serPrepareCT},
		{name: "tolerance", args: args(map[string]any{"tolerance": 50, "slices": map[string]any{"start": 0, "end": 6},
			"openingRadius": 1, "name": "part"}), prepare: serPrepareCT},
	}
}

// mskServe answers a prepared request as alice.
func mskServe(s *Server, req *http.Request) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	s.registerRoutes(mux, true)
	rec := httptest.NewRecorder()
	asUser(&JWTClaims{Username: "alice"}, mux).ServeHTTP(rec, req)
	return rec
}

// mskStoreSlice stores the second slice of a series as an imported mask.
func mskStoreSlice(t *testing.T, s *Server, collection, key string) {
	t.Helper()
	n := &dicomNewMask{label: "slice", slug: "slice", method: dicomMaskImported}
	err := s.readDicomSeries(t.Context(), collection, key, func(d *dicomSeries) error {
		n.mask = mskOf(t, dicomDims(d.manifest), func(slice, _, _ int) bool { return slice == 1 })
		return d.measureMask(t.Context(), n)
	})
	if err == nil {
		_, _, err = s.storeDicomMask(t.Context(), collection, key, n)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// mskConfigure gives the collection docs a configuration.
func mskConfigure(t *testing.T, s *Server, cfg *CollectionConfig) {
	t.Helper()
	if s.CollectionManager == nil {
		s.CollectionManager = NewCollectionManager(s.DB)
		if err := s.CollectionManager.EnsureBucket(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CollectionManager.put("docs", cfg); err != nil {
		t.Fatal(err)
	}
}
