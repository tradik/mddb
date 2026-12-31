package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// impDeadlines records the deadlines a handler sets.
type impDeadlines struct {
	http.ResponseWriter

	read, write []time.Time
}

func (d *impDeadlines) SetReadDeadline(at time.Time) error { d.read = append(d.read, at); return nil }
func (d *impDeadlines) SetWriteDeadline(at time.Time) error {
	d.write = append(d.write, at)
	return nil
}

// With the module on, an upload may take its time and be as large as the
// setting says, with auditing on as well, but it has to keep moving.
func TestDicomUploadBody(t *testing.T) {
	s := impServer(t)
	request := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v1/upload", strings.NewReader("body"))
		return r.WithContext(asContext(alice))
	}
	d := &impDeadlines{ResponseWriter: httptest.NewRecorder()}
	r := request()
	n, err := s.openUploadBody(&auditResponseWriter{ResponseWriter: d}, r)
	if err != nil || n != uploadBodyLimit+s.Dicom.MaxUploadBytes || len(d.write) != 1 || !d.write[0].IsZero() || len(d.read) != 1 || d.read[0].IsZero() {
		t.Errorf("limit %d %v, deadlines %v %v", n, err, d.read, d.write)
	}
	// At the end of the body the import may take as long as it takes.
	if _, err := io.ReadAll(r.Body); err != nil || len(d.read) != 2 || !d.read[1].IsZero() {
		t.Errorf("%v, deadlines %v", err, d.read)
	}
	s.Dicom.MaxUploadBytes = math.MaxInt64
	if n, err := s.openUploadBody(d, request()); n != math.MaxInt64 || err != nil {
		t.Errorf("limit %d %v", n, err)
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	d, r = &impDeadlines{}, httptest.NewRequest(http.MethodPost, "/v1/upload", nil)
	if n, err := s.openUploadBody(d, r); n != uploadBodyLimit || err != nil || d.read != nil || d.write != nil {
		t.Errorf("module off: limit %d %v, deadlines %+v", n, err, d)
	}
}

// slowBody delivers so many bytes per read, each after a pause.
type slowBody struct {
	bytes int
	pause time.Duration
	err   error
}

func (b slowBody) Read(p []byte) (int, error) {
	time.Sleep(b.pause)
	return min(len(p), b.bytes), b.err
}

func (slowBody) Close() error { return nil }

func lowerUploadWindow(t *testing.T, window time.Duration) {
	t.Helper()
	old := uploadRateWindow
	uploadRateWindow = window
	t.Cleanup(func() { uploadRateWindow = old })
}

func TestPacedBody(t *testing.T) {
	lowerUploadWindow(t, 100*time.Millisecond) // 1638 bytes
	read := func(b slowBody) (n int64, moved int, err error) {
		d := &impDeadlines{ResponseWriter: httptest.NewRecorder()}
		body := newPacedBody(b, http.NewResponseController(d))
		n, err = io.Copy(io.Discard, io.LimitReader(body, 20_000))
		if err != nil {
			if _, again := body.Read(make([]byte, 1)); !errors.Is(again, err) {
				t.Errorf("after %v: %v", err, again)
			}
		}
		return n, len(d.read), err
	}
	if n, moved, err := read(slowBody{bytes: 1000, pause: 20 * time.Millisecond}); err != nil || n != 20_000 || moved != 11 {
		t.Errorf("three times the least speed: %d bytes, %d deadlines, %v", n, moved, err)
	}
	if n, moved, err := read(slowBody{bytes: 1, pause: 10 * time.Millisecond}); !errors.Is(err, errUploadTooSlow) || n > 15 || moved != 1 {
		t.Errorf("a trickle: %d bytes, %d deadlines, %v", n, moved, err)
	}
	if _, _, err := read(slowBody{err: os.ErrDeadlineExceeded}); !errors.Is(err, errUploadTooSlow) {
		t.Errorf("a connection that ran out of time: %v", err)
	}
	if _, _, err := read(slowBody{err: io.ErrUnexpectedEOF}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a connection that broke: %v", err)
	}
}

// uploadTrickle announces a large upload to a server with a short read
// timeout, sends a few bytes at a time and returns the status line, or "" when
// none came.
func uploadTrickle(t *testing.T, s *Server, as *JWTClaims, query string) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(asUser(as, http.HandlerFunc(s.handleUpload)))
	srv.Config.ReadTimeout, srv.Config.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	srv.Start()
	defer srv.Close()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprintf(conn, "POST /v1/upload%s HTTP/1.1\r\nHost: x\r\nContent-Type: multipart/form-data; boundary=b\r\nContent-Length: 1900000000\r\n\r\n"+
		"--b\r\nContent-Disposition: form-data; name=\"files[]\"; filename=\"a\"\r\n\r\n", query)
	go func() {
		for range 100 {
			if _, err := io.WriteString(conn, "x"); err != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	status := make([]byte, 12)
	_, _ = io.ReadFull(conn, status)
	return strings.TrimPrefix(string(status), "HTTP/1.1 ")
}

// A caller who may not write is refused before the body arrives, and one who
// may cannot keep the server reading for ever.
func TestDicomUploadIsNotReadForEveryone(t *testing.T) {
	s := impServer(t)
	stranger := &JWTClaims{Username: "stranger"}
	start := time.Now()
	for _, c := range []struct {
		as    *JWTClaims
		query string
	}{{stranger, ""}, {stranger, "?collection=docs"}, {alice, "?collection=secret"}} {
		if got := uploadTrickle(t, s, c.as, c.query); got != "403" {
			t.Errorf("%s%s: %q", c.as.Username, c.query, got)
		}
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the refusals took %v", took)
	}
	lowerUploadWindow(t, 300*time.Millisecond)
	if got := uploadTrickle(t, s, alice, "?collection=docs"); got != "408" {
		t.Errorf("a trickle: %q", got)
	}
}

func TestUploadPermissionBeforeTheBody(t *testing.T) {
	s := impServer(t)
	am := s.AuthManager
	am.groups["writers"] = &Group{Name: "writers", Members: []string{"member"}}
	am.groupPermissions["writers"] = []*GroupPermission{{GroupName: "writers", Collection: "docs", Read: true}}
	allowed := func(c *JWTClaims, collection string) bool {
		return am.checkUpload(asContext(c), collection) == nil
	}
	member := &JWTClaims{Username: "member"}
	if !allowed(alice, "") || !allowed(root, "") || allowed(member, "") || allowed(alice, "secret") || !allowed(alice, "docs") {
		t.Error("the wrong callers may upload")
	}
	am.groupPermissions["writers"][0].Write = true
	if !allowed(member, "") {
		t.Error("a member of a group that writes is refused")
	}
	if am.checkUpload(t.Context(), "") == nil {
		t.Error("a caller without a session may upload")
	}
	if err := (&AuthManager{}).checkUpload(t.Context(), ""); err != nil {
		t.Errorf("authentication off: %v", err)
	}
}

// asContext is a context as the auth middleware leaves it for a user.
func asContext(c *JWTClaims) context.Context {
	return context.WithValue(context.Background(), authContextKey, c)
}

// No more than dicomMaxImports run at once; the next is told to come back.
func TestDicomImportSlots(t *testing.T) {
	s := impServer(t)
	var give func()
	for range dicomMaxImports {
		release, err := takeDicomImportSlot()
		if err != nil {
			t.Fatal(err)
		}
		give = sync.OnceFunc(release)
		t.Cleanup(give)
	}
	rec := impUpload(t, s, nil, impFile(1))
	allOf(t, "the refusal", impWant(t, rec, http.StatusServiceUnavailable).Error, "try again")
	if rec.Header().Get("Retry-After") != "10" {
		t.Errorf("Retry-After %q", rec.Header().Get("Retry-After"))
	}
	if rec := impPost(t, s, nil, covJFile{"note.md", []byte("x")}); rec.Code != 200 {
		t.Errorf("a text file: %d", rec.Code)
	}
	give()
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	impWant(t, impUpload(t, s, nil, impFile(1)), 200) // the slot was given back
}

// The limits on a tenant's writes hold for an import as for any other write.
func TestDicomImportCountsAsAWrite(t *testing.T) {
	s := impServer(t)
	s.Tenants = NewTenantManager(s.DB)
	if err := s.Tenants.LoadAll(); err != nil {
		t.Fatal(err)
	}
	frozen := time.Unix(1_700_000_000, 0)
	s.tenantLimiter().now = func() time.Time { return frozen }
	setLimits(t, s, "t1", TenantLimits{WritePerSecond: 1})
	upload := func() *httptest.ResponseRecorder {
		body, contentType := covJMultipart(t, map[string]string{"collection": "t1/scans"}, []covJFile{{"a", impFile(1)}})
		r := httptest.NewRequest(http.MethodPost, "/v1/upload", body)
		r.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		asUser(tina, http.HandlerFunc(s.handleUpload)).ServeHTTP(rec, r)
		return rec
	}
	if rec := upload(); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := upload(); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
