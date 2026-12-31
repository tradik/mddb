package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	json "mddb/internal/jsonx"
)

func mskGzip(t *testing.T, data string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := io.WriteString(w, data)
	if err := errors.Join(err, w.Close()); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// mskHalves labels the box of serCT 1 in its first two slices and 2 in the
// others, and one voxel of air 9.
var mskHalves = mskLabels(func(slice, row, col int) byte {
	switch {
	case slice == 5 && row == 11 && col == 15:
		return 9
	case slice < 1 || slice > 4 || row < 3 || row > 8 || col < 4 || col > 11:
		return 0
	case slice < 3:
		return 1
	}
	return 2
})

func mskImport(t *testing.T, s *Server, body string) (int, dicomMaskImportResponse, string) {
	t.Helper()
	rec := mskCall(t, s, "/v1/dicom/mask", mskFormType, body)
	var got dicomMaskImportResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return rec.Code, got, rec.Body.String()
}

func TestDicomMaskImport(t *testing.T) {
	for name, volume := range map[string]string{"raw": mskHalves, "gzip": mskGzip(t, mskHalves)} {
		s := serServer(t)
		status, got, body := mskImport(t, s, mskForm("docs", serKey, `{"2":"Lower","1":"Upper","9":"Air","7":"Spleen"}`, volume))
		if status != http.StatusCreated || len(got.Masks) != 3 || len(got.Problems) != 1 {
			t.Fatalf("%s: %d %s", name, status, body)
		}
		if p := got.Problems[0]; p.Value != 7 || p.Label != "Spleen" || !strings.Contains(p.Message, "no voxel") {
			t.Errorf("%s: %+v", name, p)
		}
		for i, want := range []struct {
			key    string
			voxels int64
			mean   float64
		}{{"upper", 96, 500}, {"lower", 96, 500}, {"air", 1, -1000}} {
			m := got.Masks[i]
			if m.Key != serKey+"/masks/"+want.key || m.VoxelCount != want.voxels || m.MeanHu != want.mean || m.Method != "imported" || m.Report != nil ||
				!mskNear(m.VolumeMm3, float64(want.voxels)/2) || m.Caveats[0] != dicomCaveatImported {
				t.Errorf("%s: %+v", name, m)
			}
		}
		upper, err := s.loadDicomMask(t.Context(), "docs", serKey+"/masks/upper")
		if err != nil || upper.Mask.Count() != 96 || !upper.Mask.At(1, 3, 4) || upper.Mask.At(3, 3, 4) || upper.Grown != nil {
			t.Errorf("%s: %+v %v", name, upper, err)
		}
	}
	s := serServer(t)
	if status, got, body := mskImport(t, s, mskForm("docs", serKey, `{"7":"Spleen"}`, mskHalves)); status != http.StatusCreated || got.Masks == nil || len(got.Problems) != 1 {
		t.Errorf("no label at all: %d %s", status, body)
	}
}

func TestDicomMaskImportRefusals(t *testing.T) {
	s := serServer(t)
	serXray().store(t, s, "docs", serKey+"8")
	const labels = `{"1":"a"}`
	packed := mskGzip(t, mskHalves)
	for _, c := range []struct {
		name, body string
		status     int
		text       string
	}{
		{"labels not JSON", mskForm("docs", serKey, "x", mskHalves), 400, "labels must be a JSON object"},
		{"no labels", mskForm("docs", serKey, "{}", mskHalves), 400, "labels must be a JSON object"},
		{"background", mskForm("docs", serKey, `{"0":"a"}`, mskHalves), 400, "label values, 1 to 255"},
		{"256", mskForm("docs", serKey, `{"256":"a"}`, mskHalves), 400, "label values, 1 to 255"},
		{"01", mskForm("docs", serKey, `{"01":"a"}`, mskHalves), 400, "label values, 1 to 255"},
		{"a label without letters", mskForm("docs", serKey, `{"3":"腎"}`, mskHalves), 400, "label 3"},
		{"alike", mskForm("docs", serKey, `{"1":"Left kidney","2":"left-kidney"}`, mskHalves), 400, "too much alike"},
		{"no key", mskForm("docs", "", labels, mskHalves), 400, "missing key"},
		{"no volume", mskParts("collection", "docs", "key", serKey, "labels", labels), 400, "no part volume"},
		{"volume first", mskParts("volume", mskHalves, "collection", "docs"), 400, "missing collection"},
		{"a field twice", mskParts("collection", "docs", "collection", "secret"), 400, "each once"},
		{"another field", mskParts("collection", "docs", "lang", "en"), 400, "each once"},
		{"cut in a field", mskForm("docs", serKey, labels, "")[:80], 400, "damaged or incomplete"},
		{"cut in a header", mskForm("docs", serKey, labels, "")[:130], 400, "damaged or incomplete"},
		{"cut in the volume", strings.TrimSuffix(mskForm("docs", serKey, labels, mskHalves), "--msk--\r\n"), 400, "damaged or incomplete"},
		{"long fields", mskForm("docs", serKey, strings.Repeat(" ", dicomMaskFormBytes+1), mskHalves), 413, "too large"},
		{"too short", mskForm("docs", serKey, labels, mskHalves[1:]), 400, "wrong size"},
		{"too long", mskForm("docs", serKey, labels, mskHalves+"\x00"), 400, "wrong size"},
		{"one byte", mskForm("docs", serKey, labels, "x"), 400, "wrong size"},
		{"far too long", mskForm("docs", serKey, labels, strings.Repeat("\x00", dicomMaskFormBytes+2*len(mskHalves))), 413, "too large"},
		{"packed, too long", mskForm("docs", serKey, labels, mskGzip(t, mskHalves+"\x00")), 400, "wrong size"},
		{"packed and cut", mskForm("docs", serKey, labels, packed[:len(packed)-20]), 400, ""},
		{"packed and damaged", mskForm("docs", serKey, labels, packed[:len(packed)-8]+"12345678"), 400, "cannot be unpacked"},
		{"not gzip after all", mskForm("docs", serKey, labels, "\x1f\x8bxxxxxxxxxxxx"), 400, "cannot be unpacked"},
		{"unknown series", mskForm("docs", serKey+"7", labels, mskHalves), 404, "no such series"},
		{"an X-ray", mskForm("docs", serKey+"8", labels, mskHalves), 409, "not calibrated"},
	} {
		if status, _, body := mskImport(t, s, c.body); status != c.status || !strings.Contains(body, c.text) {
			t.Errorf("%s: %d %s, want %d %q", c.name, status, body, c.status, c.text)
		}
	}
	if rec := mskCall(t, s, "/v1/dicom/mask", "application/json", "{}"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "multipart/form-data") {
		t.Errorf("not a form: %d %s", rec.Code, rec.Body.String())
	}
	if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 0 {
		t.Errorf("a refused form stored something: %v %v", masks, err)
	}
}

// Every label is stored, also when they are not all held at once.
func TestDicomMaskBatch(t *testing.T) {
	s := serServer(t)
	req, err := newDicomMaskImport("docs", map[string]string{"key": serKey, "labels": `{"1":"a","2":"b"}`})
	if err != nil {
		t.Fatal(err)
	}
	req.volume = strings.NewReader(mskHalves)
	resp, memory := &dicomMaskImportResponse{}, &dicomMemory{}
	defer memory.release()
	for i := range req.labels {
		if err := s.importMaskBatch(t.Context(), req, req.labels[i:i+1], memory, resp); err != nil {
			t.Fatal(err)
		}
	}
	if len(resp.Masks) != 2 || resp.Masks[1].VoxelCount != 96 {
		t.Errorf("%+v", resp)
	}
	// The series can go between the arrival of the form and its turn, and a
	// client can leave.
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.splitLabels(cancelled, req.volume, req.labels); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	d.calibrated = false
	_, err = d.splitLabels(t.Context(), req.volume, req.labels)
	serWant(t, "no HU any more", err, http.StatusConflict, "not calibrated")
	if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	_, err = s.importDicomMasks(t.Context(), req)
	serWant(t, "deleted meanwhile", err, http.StatusNotFound, "no such series")
}

func TestDicomMaskImportLimits(t *testing.T) {
	s := serServer(t)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	for range dicomMaxImports {
		release, err := takeDicomImportSlot()
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	rec := mskCall(t, s, "/v1/dicom/mask", mskFormType, form)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "importing other") || rec.Header().Get("Retry-After") != "10" {
		t.Errorf("no free slot: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

// The limits on writes count an import as one.
func TestDicomMaskImportRate(t *testing.T) {
	t.Setenv("MDDB_KEY_WRITE_RPS", "1")
	s := serServer(t)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	last := 0
	for range 5 {
		last, _, _ = mskImport(t, s, form)
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("the fifth import in a second: %d", last)
	}
}

// Quotas apply to the documents of masks, and the masks before the refusal
// stay.
func TestDicomMaskImportQuota(t *testing.T) {
	s := serServer(t)
	mskConfigure(t, s, &CollectionConfig{Quota: &CollectionQuota{MaxDocuments: 2}})
	status, _, body := mskImport(t, s, mskForm("docs", serKey, `{"1":"a","2":"b"}`, mskHalves))
	if status != http.StatusInsufficientStorage || !strings.Contains(body, "QUOTA_EXCEEDED") {
		t.Errorf("%d %s", status, body)
	}
}

// Whatever happens, no temporary file stays.
func TestDicomMaskImportCleansUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	s := serServer(t)
	files := func() int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	before := files()
	mskImport(t, s, mskForm("docs", serKey, `{"1":"a"}`, mskHalves))
	mskImport(t, s, mskForm("docs", serKey, `{"1":"a"}`, "x"))
	if n := files(); n != before {
		t.Errorf("%d temporary files left", n-before)
	}
	missing := dir + "/none"
	t.Setenv("TMPDIR", missing)
	t.Setenv("TMP", missing)
	if status, _, body := mskImport(t, s, mskForm("docs", serKey, `{"1":"a"}`, mskHalves)); status != http.StatusInternalServerError || strings.Contains(body, "none") {
		t.Errorf("no place for the file: %d %s", status, body)
	}
}

func TestDicomMaskUploadTooSlow(t *testing.T) {
	lowerUploadWindow(t, 50*time.Millisecond)
	s := serServer(t)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	req, err := http.NewRequest(http.MethodPost, "/v1/dicom/mask", nil)
	if err != nil {
		t.Fatal(err)
	}
	head := strings.NewReader(form[:len(form)/2])
	req.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(head, slowBody{bytes: 1, pause: 20 * time.Millisecond}), io.NopCloser(nil)}
	req.Header.Set("Content-Type", mskFormType)
	rec := mskServe(s, req)
	if rec.Code != http.StatusRequestTimeout {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// A declared length over the limit is refused before the volume is read.
func TestDicomMaskUploadLength(t *testing.T) {
	s := serServer(t)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	req, err := http.NewRequest(http.MethodPost, "/v1/dicom/mask", strings.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = 1 << 40
	req.Header.Set("Content-Type", mskFormType)
	if rec := mskServe(s, req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	// Without one, what follows the form counts as well.
	req, err = http.NewRequest(http.MethodPost, "/v1/dicom/mask", io.MultiReader(strings.NewReader(form+strings.Repeat(" ", 2*dicomMaskFormBytes))))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mskFormType)
	if rec := mskServe(s, req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a long end: %d %s", rec.Code, rec.Body.String())
	}
	b := &budgetBody{io.NopCloser(strings.NewReader("1234")), 3}
	if _, err := io.ReadAll(b); !errors.Is(err, errDicomMaskTooLarge) {
		t.Error(err)
	}
	if _, err := b.Read(make([]byte, 1)); !errors.Is(err, errDicomMaskTooLarge) {
		t.Errorf("read on: %v", err)
	}
	if data, err := io.ReadAll(&budgetBody{io.NopCloser(strings.NewReader("1234")), 4}); err != nil || len(data) != 4 {
		t.Errorf("just enough: %q %v", data, err)
	}
}

// failingSeeker fails at the seek with the given number.
type failingSeeker struct {
	io.ReadSeeker

	at int
}

func (f *failingSeeker) Seek(offset int64, whence int) (int64, error) {
	if f.at--; f.at == 0 {
		return 0, os.ErrClosed
	}
	return f.ReadSeeker.Seek(offset, whence)
}

func TestOpenMaskVolume(t *testing.T) {
	for at := 1; at <= 3; at++ {
		if _, _, err := openMaskVolume(&failingSeeker{strings.NewReader("abc"), at}, 3); !errors.Is(err, os.ErrClosed) {
			t.Errorf("seek %d: %v", at, err)
		}
	}
	// Labels 31 and 139 at the start look like gzip; the size says otherwise.
	r, compressed, err := openMaskVolume(strings.NewReader("\x1f\x8bab"), 4)
	if data, readErr := io.ReadAll(r); err != nil || readErr != nil || compressed || string(data) != "\x1f\x8bab" {
		t.Errorf("%q %t %v %v", data, compressed, err, readErr)
	}
	s := serServer(t)
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	labels := []dicomMaskLabelOf{{1, "a", "a"}}
	closed, err := os.CreateTemp(t.TempDir(), "x")
	if err := errors.Join(err, closed.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.splitLabels(t.Context(), closed, labels); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a file that cannot be read: %v", err)
	}
	if _, err := d.splitLabels(t.Context(), &brokenReader{strings.NewReader("")}, labels); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a file that fails later: %v", err)
	}
}

// brokenReader can be positioned and not read.
type brokenReader struct{ io.Seeker }

func (*brokenReader) Read([]byte) (int, error) { return 0, os.ErrClosed }
