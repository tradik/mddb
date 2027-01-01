package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const uplFormType = "multipart/form-data; boundary=upl"

// uplPart is one part of a form; a filename makes it a file.
func uplPart(name, filename, content string) string {
	if filename != "" {
		filename = `"; filename="` + filename
	}
	return "--upl\r\nContent-Disposition: form-data; name=\"" + name + filename + "\"\r\n\r\n" + content + "\r\n"
}

// uplBody is a body of unknown length that reports how much was read of it.
type uplBody struct {
	io.Reader
	read int
}

func (b *uplBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

// uplSend posts a form to a handler as a user, without saying how long it is.
func uplSend(as *JWTClaims, handler http.HandlerFunc, target, contentType string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, target, struct{ io.Reader }{body})
	r.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	asUser(as, handler).ServeHTTP(rec, r)
	return rec
}

// uplInUse is how many places are taken.
func uplInUse() int {
	uploads.mu.Lock()
	defer uploads.mu.Unlock()
	return uploads.inUse
}

// uplWait waits until n uploads have a place.
func uplWait(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); uplInUse() != n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d uploads have a place, want %d", uplInUse(), n)
		}
	}
}

// R-07: uploads on their way are counted, on both routes together, for each
// user and for the server. Beyond the limit nothing is read, and every way an
// upload can end gives its place back.
func TestUploadsAreLimited(t *testing.T) {
	s := serServer(t)
	uplOwnTempDir(t)
	routes := []struct {
		name, contentType, start string
		handler                  http.HandlerFunc
	}{
		{"/v1/upload", uplFormType, uplPart("collection", "", "docs") + "--upl\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.md\"\r\n\r\nx", s.handleUpload},
		{"/v1/dicom/mask", mskFormType, "--msk\r\nContent-Disposition: form-data; name=\"collection\"\r\n\r\ndo", s.handleDicomMask},
	}
	for _, route := range routes {
		ends := map[string]func(*io.PipeWriter){
			"the client goes away": func(w *io.PipeWriter) { _ = w.CloseWithError(io.ErrUnexpectedEOF) },
			"the form ends early":  func(w *io.PipeWriter) { _ = w.Close() },
			"too slow":             func(w *io.PipeWriter) { _ = w.CloseWithError(os.ErrDeadlineExceeded) },
		}
		for name, end := range ends {
			done := make(chan struct{}, maxCallerUploads)
			writers := make([]*io.PipeWriter, maxCallerUploads)
			for i := range writers {
				var body *io.PipeReader
				body, writers[i] = io.Pipe()
				go func() {
					uplSend(alice, route.handler, route.name, route.contentType, body)
					done <- struct{}{}
				}()
				_, _ = io.WriteString(writers[i], route.start)
			}
			uplWait(t, maxCallerUploads)
			for _, other := range routes {
				body := &uplBody{Reader: strings.NewReader(other.start)}
				rec := uplSend(alice, other.handler, other.name, other.contentType, body)
				if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "10" || body.read != 0 {
					t.Errorf("%s, one more to %s: %d %v %s, %d bytes read", route.name, other.name, rec.Code, rec.Header(), rec.Body, body.read)
				}
			}
			for _, w := range writers {
				end(w)
			}
			for range writers {
				<-done
			}
			if n := uplInUse(); n != 0 {
				t.Errorf("%s, %s: %d places are still taken", route.name, name, n)
			}
		}
		func() {
			defer func() { _ = recover() }()
			uplSend(alice, route.handler, route.name, route.contentType, panicBody{})
			t.Error("no panic")
		}()
		if n := uplInUse(); n != 0 {
			t.Errorf("%s, a panic: %d places are still taken", route.name, n)
		}
	}
	for range maxUploads {
		release, err := uploads.take(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	for _, route := range routes {
		body := &uplBody{Reader: strings.NewReader(route.start)}
		rec := uplSend(alice, route.handler, route.name, route.contentType, body)
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" || body.read != 0 {
			t.Errorf("a full server, %s: %d %v %s, %d bytes read", route.name, rec.Code, rec.Header(), rec.Body, body.read)
		}
	}
	// One that says it is small stays in memory and needs no place, and with the
	// module off none does.
	if rec := impPost(t, s, nil, covJFile{"note.md", []byte("x")}); rec.Code != http.StatusOK {
		t.Errorf("a small file: %d %s", rec.Code, rec.Body)
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	form := uplPart("file", "a.md", "x") + uplPart("collection", "", "docs") + uplPart("lang", "", "en") + "--upl--\r\n"
	if rec := uplSend(alice, s.handleUpload, "/v1/upload", uplFormType, strings.NewReader(form)); rec.Code != http.StatusOK {
		t.Errorf("module off: %d %s", rec.Code, rec.Body)
	}
	left, err := filepath.Glob(filepath.Join(os.TempDir(), "*"))
	if err != nil || len(left) != 0 {
		t.Errorf("files left: %q %v", left, err)
	}
}

type panicBody struct{}

func (panicBody) Read([]byte) (int, error) { panic("read") }

// A form that names its collection first is refused before its file is read; one
// that starts with a file is read up to a limit. Both work as ever otherwise.
func TestUploadCollectionComesFirst(t *testing.T) {
	s := impServer(t)
	old := uploadUnnamedLimit
	uploadUnnamedLimit = 64 << 10
	t.Cleanup(func() { uploadUnnamedLimit = old })
	big := strings.Repeat("x", 256<<10)
	lang, end := uplPart("lang", "", "en"), "--upl--\r\n"
	docs, secret := uplPart("collection", "", "docs"), uplPart("collection", "", "secret")
	send := func(target, form string) (*httptest.ResponseRecorder, int) {
		body := &uplBody{Reader: iotest.HalfReader(strings.NewReader(form))}
		return uplSend(alice, s.handleUpload, target, uplFormType, body), body.read
	}
	for name, c := range map[string]struct {
		target, form string
		status, most int
		says         string
	}{
		"collection first":           {"/v1/upload", lang + docs + uplPart("file", "a.md", big) + end, 200, 1 << 30, ""},
		"in the query":               {"/v1/upload?collection=docs", uplPart("file", "a.md", big) + lang + end, 200, 1 << 30, ""},
		"small, file first":          {"/v1/upload", uplPart("file", "a.md", "x") + docs + lang + end, 200, 1 << 30, ""},
		"another's, first":           {"/v1/upload", secret + uplPart("file", "a.md", big) + end, 403, 16 << 10, "forbidden"},
		"two, the first counts":      {"/v1/upload", secret + docs + uplPart("file", "a.md", big) + end, 403, 16 << 10, "forbidden"},
		"two, the other way":         {"/v1/upload", docs + secret + uplPart("file", "a.md", big) + lang + end, 200, 1 << 30, ""},
		"large, file first":          {"/v1/upload", uplPart("file", "a.md", big) + docs + lang + end, 413, 80 << 10, "send the field collection before the files"},
		"large, a file named so":     {"/v1/upload", uplPart("collection", "a.md", big) + docs + end, 413, 80 << 10, "send the field collection"},
		"large, an empty collection": {"/v1/upload", uplPart("collection", "", "") + uplPart("file", "a.md", big) + docs + end, 413, 80 << 10, "send the field collection"},
		"another's, file first":      {"/v1/upload", uplPart("file", "a.md", "x") + secret + lang + end, 403, 1 << 30, "forbidden"},
	} {
		rec, read := send(c.target, c.form)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.says) || read > c.most {
			t.Errorf("%s: %d %.200s, %d bytes read", name, rec.Code, rec.Body, read)
		}
	}
	if rec := uplSend(alice, s.handleUpload, "/v1/upload", "text/plain", strings.NewReader("x")); rec.Code != http.StatusBadRequest {
		t.Errorf("no form: %d %s", rec.Code, rec.Body)
	}
	// Fields that go on for ever count as a collection that is not known.
	if rec, read := send("/v1/upload", uplPart("meta", "", strings.Repeat("x", 2*uploadLeadingFields))+docs+end); rec.Code != http.StatusRequestEntityTooLarge || read > uploadLeadingFields+64<<10 {
		t.Errorf("a long field: %d %.200s, %d bytes read", rec.Code, rec.Body, read)
	}
	broken := uplPart("collection", "", "docs")
	r := httptest.NewRequest(http.MethodPost, "/v1/upload", io.MultiReader(strings.NewReader(broken[:len(broken)-4]), iotest.ErrReader(io.ErrUnexpectedEOF)))
	r.Header.Set("Content-Type", uplFormType)
	body, known, err := s.checkFormCollection(r)
	if known || err != nil {
		t.Errorf("a broken form: %v %v", known, err)
	}
	if raw, err := io.ReadAll(body); string(raw) != broken[:len(broken)-4] || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("what was read is not all there: %q %v", raw, err)
	}
}

// A mask upload takes an import slot once its volume is here, not before: slow
// transfers do not keep DICOM imports waiting.
func TestDicomMaskSlotAfterTheVolume(t *testing.T) {
	s := serServer(t)
	uplOwnTempDir(t)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	fields, volume := form[:strings.Index(form, mskHalves)], strings.NewReader(mskHalves+"\r\n--msk--\r\n")
	taken := make([]func(), dicomMaxImports)
	for i := range taken {
		var err error
		if taken[i], err = takeDicomImportSlot(); err != nil {
			t.Fatal(err)
		}
	}
	rec := uplSend(alice, s.handleDicomMask, "/v1/dicom/mask", mskFormType, iotest.OneByteReader(io.MultiReader(strings.NewReader(fields), volume)))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" || volume.Len() != 0 {
		t.Errorf("no free slot: %d %v %s, %d bytes of the volume are left", rec.Code, rec.Header(), rec.Body, volume.Len())
	}
	for _, release := range taken {
		release()
	}

	// As many slow uploads as there are import slots.
	writers, done := make([]*io.PipeWriter, dicomMaxImports), make(chan int)
	for i := range writers {
		var body *io.PipeReader
		body, writers[i] = io.Pipe()
		go func() { done <- uplSend(alice, s.handleDicomMask, "/v1/dicom/mask", mskFormType, body).Code }()
		_, _ = io.WriteString(writers[i], fields)
		_, _ = io.WriteString(writers[i], mskHalves[:len(mskHalves)/2])
	}
	if n := len(dicomImportSlots); n != 0 || uplInUse() != len(writers) {
		t.Errorf("%d import slots and %d uploads while the volumes arrive", n, uplInUse())
	}
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "S9"}, impFile(1)), http.StatusOK)
	for _, w := range writers {
		_ = w.CloseWithError(io.ErrUnexpectedEOF)
	}
	for range writers {
		if status := <-done; status != http.StatusBadRequest {
			t.Errorf("an upload that broke off: %d", status)
		}
	}
	if n := len(dicomImportSlots); n != 0 || uplInUse() != 0 {
		t.Errorf("%d import slots and %d uploads left", n, uplInUse())
	}
	if left, err := os.ReadDir(os.TempDir()); err != nil || len(left) != 0 {
		t.Errorf("files left: %v %v", left, err)
	}
}

// uplOwnTempDir gives the test a temporary directory that holds nothing else, so
// that it can see what an upload leaves behind. Windows reads TMP, the others
// TMPDIR.
func uplOwnTempDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
}
