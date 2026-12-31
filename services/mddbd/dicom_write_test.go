package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"mddb/internal/mesh"
)

// dicomWriteServer serves size bytes through serveDicom, one search slot in
// all, after run has taken work. The channel gets a value when a request has
// left the handler.
func dicomWriteServer(t *testing.T, stall, writeTimeout, work time.Duration, size int) (*Server, *httptest.Server, <-chan struct{}) {
	t.Helper()
	return dicomWriteServerOf(t, stall, writeTimeout, work, size, 0)
}

// dicomWriteServerSized is a server whose answers say how large they are.
func dicomWriteServerSized(t *testing.T, stall time.Duration, size int, said int64) (*Server, *httptest.Server, <-chan struct{}) {
	t.Helper()
	return dicomWriteServerOf(t, stall, 0, 0, size, said)
}

func dicomWriteServerOf(t *testing.T, stall, writeTimeout, work time.Duration, size int, said int64) (*Server, *httptest.Server, <-chan struct{}) {
	t.Helper()
	before := dicomWriteStall
	dicomWriteStall = stall
	s := &Server{Dicom: defaultDicomConfig(), SearchLimiter: limiterWith(t, 1, "1")}
	s.Dicom.AllowNoAuth = true
	done := make(chan struct{}, 1)
	endpoint := fakeDicomEndpoint(fakeDicomRequest{}, func(context.Context, fakeDicomRequest) (string, error) {
		time.Sleep(work)
		return "", nil
	})
	endpoint.size = func(string) int64 { return said }
	endpoint.write = func(w http.ResponseWriter, _ string) error {
		// As a surface is written: many small writes.
		part := make([]byte, 32<<10)
		for sent := 0; sent < size; sent += len(part) {
			if _, err := w.Write(part); err != nil {
				return nil
			}
		}
		return nil
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveDicom(s, w, r, endpoint)
		done <- struct{}{}
	}))
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	t.Cleanup(func() {
		srv.Close()
		dicomWriteStall = before
	})
	return s, srv, done
}

func slotsInUse(s *Server) uint64 {
	inUse, _, _, _ := s.SearchLimiter.Stats()
	return inUse
}

// dicomDial sends a request and returns the connection, nothing read from it.
func dicomDial(t *testing.T, srv *httptest.Server) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return conn
}

// S-04: a client that stops reading is cut off. R-06: it holds no search slot
// until then, the work is done.
func TestDicomStalledClientIsCutOff(t *testing.T) {
	s, srv, done := dicomWriteServer(t, time.Second, 0, 0, 256<<20)
	dicomDial(t, srv)
	time.Sleep(300 * time.Millisecond) // the socket buffers are full by now
	select {
	case <-done:
		t.Fatal("the handler ended before the client had stalled long enough")
	default:
	}
	if got := slotsInUse(s); got != 0 {
		t.Errorf("%d search slots in use during the write", got)
	}
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("a client that does not read holds the answer")
	}
	if got := slotsInUse(s); got != 0 {
		t.Errorf("%d slots in use after the write", got)
	}
}

// A client that keeps reading gets all of it, however long that takes, and so
// does one whose answer took longer to make than the server's write timeout.
func TestDicomSlowClientGetsTheWholeAnswer(t *testing.T) {
	const size = 24 << 20
	_, srv, _ := dicomWriteServer(t, 600*time.Millisecond, 50*time.Millisecond, 200*time.Millisecond, size)
	conn := dicomDial(t, srv)
	started := time.Now()
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	total := int64(0)
	for {
		n, err := io.CopyN(io.Discard, resp.Body, 1<<20)
		total += n
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("after %d bytes: %v", total, err)
		}
		time.Sleep(60 * time.Millisecond)
	}
	if total != size || time.Since(started) < 2*dicomWriteStall {
		t.Errorf("%d bytes in %v", total, time.Since(started))
	}
}

// deadlineRecorder records the write deadlines set on a response, and fails
// writes once room bytes are taken.
type deadlineRecorder struct {
	httptest.ResponseRecorder
	deadlines []time.Time
	room      int
}

func (d *deadlineRecorder) SetWriteDeadline(at time.Time) error {
	d.deadlines = append(d.deadlines, at)
	return nil
}

func (d *deadlineRecorder) Write(p []byte) (int, error) {
	if d.room < len(p) {
		return 0, io.ErrClosedPipe
	}
	d.room -= len(p)
	return d.ResponseRecorder.Write(p)
}

func TestDicomWriterRenewsPerChunk(t *testing.T) {
	rec := &deadlineRecorder{ResponseRecorder: *httptest.NewRecorder(), room: 3 * dicomWriteChunk}
	w := newDicomWriter(rec, httptest.NewRequest(http.MethodGet, "/", nil), 0)
	data := bytes.Repeat([]byte("ab"), dicomWriteChunk) // two chunks in one write
	if n, err := w.Write(data); n != len(data) || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
	// Lifted, set for the start, then set for the second chunk.
	if len(rec.deadlines) != 3 || !rec.deadlines[0].IsZero() || time.Until(rec.deadlines[2]) < dicomWriteStall-5*time.Second {
		t.Errorf("deadlines: %v", rec.deadlines)
	}
	if !bytes.Equal(rec.Body.Bytes(), data) {
		t.Error("the bytes changed on the way")
	}
	if n, err := w.Write(data); n != dicomWriteChunk || err == nil {
		t.Errorf("a client that left: %d, %v", n, err)
	}
	if w.Unwrap() != http.ResponseWriter(rec) {
		t.Error("the response is not reachable through the writer")
	}
}

// takeAnswers fills the limit on large answers up to places left, as callers
// that are not alice.
func takeAnswers(t *testing.T, left int) {
	t.Helper()
	for range dicomMaxAnswers - left {
		release, err := dicomAnswers.take(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
	}
}

// R-06: a client that reads a surface slowly, but does read, does not keep
// another user from searching. A server with one search slot, over real
// connections.
func TestDicomSlowReaderLeavesTheSearchSlot(t *testing.T) {
	t.Setenv("MDDB_SEARCH_MAX_CONCURRENT", "1")
	t.Setenv("MDDB_SEARCH_QUEUE_TIMEOUT_MS", "100")
	e := e2eStart(t)
	e.s.SearchLimiter = newSearchLimiter()
	// Noise: a surface of the most triangles, far beyond the socket buffers.
	noise := serCT()
	noise.header.Rows, noise.header.Cols, noise.header.PaddingValue = 256, 256, nil
	positions := make([]float64, 24)
	for i := range positions {
		positions[i] = float64(i)
	}
	noise.place(positions...)
	noise.value = func(slice, row, col int) uint16 { return uint16((slice*7919 + row*104729 + col*1299709) % 2000) } // #nosec G115 -- below 2000
	noise.store(t, e.s, "scans", serKey)
	conn, err := net.Dial("tcp", strings.TrimPrefix(e.rest.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.(*net.TCPConn).SetReadBuffer(4096)
	_, _ = fmt.Fprintf(conn, "GET /v1/dicom/surface?collection=scans&key=%s&huMin=-500&huMax=0&maxTriangles=1000000 HTTP/1.1\r\nHost: x\r\nX-API-Key: %s\r\n\r\n",
		url.QueryEscape(serKey), e.keys["clinician"])
	head := make([]byte, 12)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	if _, err := io.ReadFull(conn, head); err != nil || string(head) != "HTTP/1.1 200" {
		t.Fatalf("%q %v", head, err)
	}
	dicomAnswers.mu.Lock()
	writing := dicomAnswers.inUse
	dicomAnswers.mu.Unlock()
	if writing != 1 {
		t.Errorf("%d large answers on their way, want this one", writing)
	}
	if r := e.call("root", http.MethodPost, "/v1/fts", `{"collection":"scans","query":"series"}`); r.status != http.StatusOK {
		t.Errorf("another user's search: %d %s", r.status, r.body)
	}
}

// A large answer needs a place, of which one user gets half; a small one does
// not. Refusals come before the first byte, and places are given back.
func TestDicomLargeAnswersAreLimited(t *testing.T) {
	s := &Server{Dicom: defaultDicomConfig()}
	s.Dicom.AllowNoAuth = true
	size, during := int64(dicomLargeAnswer), func() {}
	endpoint := fakeDicomEndpoint(fakeDicomRequest{}, func(context.Context, fakeDicomRequest) (string, error) { return "done", nil })
	endpoint.size = func(string) int64 { return size }
	endpoint.write = func(w http.ResponseWriter, resp string) error {
		during()
		return writeDicomJSON(w, resp)
	}
	call := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(asContext(alice))
		serveDicom(s, rec, r, endpoint)
		return rec
	}
	refused := func(status int) {
		t.Helper()
		rec := call()
		if rec.Code != status || rec.Header().Get("Retry-After") != "10" || !strings.Contains(rec.Body.String(), "large answers") {
			t.Errorf("%d %v %s, want %d", rec.Code, rec.Header(), rec.Body, status)
		}
	}
	during = func() {
		inUse := 0
		dicomAnswers.mu.Lock()
		inUse = dicomAnswers.held["alice"]
		dicomAnswers.mu.Unlock()
		if inUse != 1 {
			t.Errorf("%d places during the write", inUse)
		}
	}
	if rec := call(); rec.Code != http.StatusOK {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	during = func() {}
	func() { // A panic gives the place back as well.
		defer func() { _ = recover() }()
		during = func() { panic("write") }
		call()
	}()
	during = func() {}
	own := make([]func(), dicomMaxCallerAnswers)
	for i := range own {
		var err error
		if own[i], err = dicomAnswers.take(asContext(alice)); err != nil {
			t.Fatal(err)
		}
	}
	refused(http.StatusTooManyRequests)
	for _, release := range own {
		release()
	}
	takeAnswers(t, 0)
	refused(http.StatusServiceUnavailable)
	size--
	if rec := call(); rec.Code != http.StatusOK {
		t.Errorf("a small answer: %d %s", rec.Code, rec.Body)
	}
}

// A large answer has a time to be read in: a client that takes every chunk in
// time and is still too slow is cut off, a fast enough one is not.
func TestDicomLargeAnswerDeadline(t *testing.T) {
	rec := &deadlineRecorder{ResponseRecorder: *httptest.NewRecorder(), room: 1 << 30}
	const size = 10 * dicomLargeAnswer
	w := newDicomWriter(rec, httptest.NewRequest(http.MethodGet, "/", nil), size)
	if want := time.Now().Add(110 * time.Second); w.end.Sub(want).Abs() > 5*time.Second { // 30 + 10 MiB / 128 KiB/s
		t.Errorf("the end is %v from now", time.Until(w.end))
	}
	if last := rec.deadlines[len(rec.deadlines)-1]; time.Until(last) > dicomWriteStall {
		t.Errorf("the first chunk has %v", time.Until(last))
	}
	w.end = time.Now().Add(time.Second)
	if _, err := w.Write(make([]byte, 2*dicomWriteChunk)); err != nil || !rec.deadlines[len(rec.deadlines)-1].Equal(w.end) {
		t.Errorf("%v, deadlines %v, end %v", err, rec.deadlines, w.end)
	}
	if w := newDicomWriter(rec, httptest.NewRequest(http.MethodGet, "/", nil), dicomLargeAnswer-1); !w.end.IsZero() {
		t.Error("a small answer has an end")
	}
	if got := dicomSurfaceSize(&dicomSurfaceResult{Mesh: mesh.Mesh{Positions: make([]float32, 9), Normals: make([]float32, 9), Indices: make([]uint32, 3)}}); got != 84 {
		t.Errorf("a triangle takes %d bytes", got)
	}
}

func TestDicomSlowReaderIsCutOff(t *testing.T) {
	before := dicomAnswerRate
	dicomAnswerRate = dicomLargeAnswer
	t.Cleanup(func() { dicomAnswerRate = before })
	_, srv, done := dicomWriteServerSized(t, time.Second, 256<<20, 2*dicomLargeAnswer)
	resp, err := http.ReadResponse(bufio.NewReader(dicomDial(t, srv)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	started, total := time.Now(), int64(0)
	for err == nil {
		var n int64
		n, err = io.CopyN(io.Discard, resp.Body, dicomLargeAnswer) // four chunks a time
		total += n
		time.Sleep(100 * time.Millisecond)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the answer is still being written")
	}
	if took := time.Since(started); took < 2*time.Second || took > 15*time.Second || total == 256<<20 {
		t.Errorf("%d bytes in %v", total, took)
	}
}
