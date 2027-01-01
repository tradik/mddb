// Package fakeservice is a segmentation service for tests: it speaks the
// contract of package segmenter over HTTP, labels voxels by a rule of the test,
// and can break the contract in any place.
package fakeservice

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	json "mddb/internal/jsonx"
	"mddb/internal/segmenter"
)

// infoCall is the kind of call that asks what the service is.
const infoCall = "GET info"

// Received is a request to segment a volume.
type Received struct {
	// Line is its first line, Header the HTTP header.
	Line   string
	Header http.Header
	Grid   segmenter.Grid
	Values []int16
}

// Service is a running service. Change its fields before a request is made.
type Service struct {
	*httptest.Server

	Token     string
	Info      map[string]any
	Model     segmenter.Model
	Table     []segmenter.Structure
	Label     func(slice, row, column int, hu int16) uint8
	Dimension int
	Patches   *segmenter.Patches
	// Hold keeps jobs running until it is closed; nil for no wait.
	Hold chan struct{}
	// Status answers a kind of call, such as "POST job" or "GET result", with a
	// status, and State a poll with a body.
	Status map[string]int
	State  string
	// Line, Numbers and Packed change the parts of a result.
	Line    func(map[string]any)
	Numbers func([]byte) []byte
	Packed  func([]byte) []byte

	mu       sync.Mutex
	jobs     map[string]Received
	received []Received
	calls    []string
}

// New starts a service that labels nothing. Close it when the test ends.
func New() *Service {
	s := &Service{
		Model: segmenter.Model{ID: "test model", Version: "1"}, jobs: map[string]Received{}, Status: map[string]int{},
		Label: func(int, int, int, int16) uint8 { return 0 },
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Received are the volumes that arrived, Calls the kinds of all calls.
func (s *Service) Received() []Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Received{}, s.received...)
}

// Calls lists the kinds of all calls in order.
func (s *Service) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.calls...)
}

// Jobs is how many volumes the service still holds.
func (s *Service) Jobs() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	id, isResult := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/v1/jobs/"), "/result")
	kind := r.Method + " job"
	switch {
	case r.URL.Path == "/v1/info":
		kind = infoCall
	case isResult:
		kind = "GET result"
	}
	s.mu.Lock()
	s.calls = append(s.calls, kind)
	status := s.Status[kind]
	job, known := s.jobs[id]
	s.mu.Unlock()
	switch {
	case s.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.Token:
		status = http.StatusUnauthorized
	case status == 0 && r.Method != http.MethodPost && kind != infoCall && !known:
		status = http.StatusNotFound
	}
	if status != 0 {
		http.Error(w, "SECRET words of the service", status)
		return
	}
	switch kind {
	case infoCall:
		s.info(w)
	case "POST job":
		s.take(w, r)
	case "DELETE job":
		s.mu.Lock()
		delete(s.jobs, id)
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case "GET result":
		_, _ = w.Write(s.result(id, job))
	default:
		s.state(w)
	}
}

func (s *Service) info(w http.ResponseWriter) {
	names := []string{}
	for _, t := range s.Table {
		names = append(names, t.Name)
	}
	info := map[string]any{"contractVersion": 1, "model": s.Model, "ready": true, "structures": names, "embeddingDimension": s.Dimension}
	for name, value := range s.Info {
		info[name] = value
	}
	_ = json.NewEncoder(w).Encode(info)
}

func (s *Service) state(w http.ResponseWriter) {
	state := s.State
	if state == "" {
		state = `{"state":"done","progress":1}`
		if s.Hold != nil {
			select {
			case <-s.Hold:
			default:
				state = `{"state":"running","progress":0.5}`
			}
		}
	}
	_, _ = io.WriteString(w, state)
}

func (s *Service) take(w http.ResponseWriter, r *http.Request) {
	unpacked, err := gzip.NewReader(r.Body)
	if err != nil {
		http.Error(w, "not gzip", http.StatusBadRequest)
		return
	}
	body := bufio.NewReader(unpacked)
	line, err := body.ReadString('\n')
	var job struct {
		JobID string         `json:"jobId"`
		Grid  segmenter.Grid `json:"grid"`
	}
	_ = json.Unmarshal([]byte(line), &job)
	values := make([]int16, job.Grid.Slices*job.Grid.Rows*job.Grid.Columns)
	if err != nil || binary.Read(body, binary.LittleEndian, values) != nil {
		http.Error(w, "too short", http.StatusBadRequest)
		return
	}
	got := Received{Line: line, Header: r.Header.Clone(), Grid: job.Grid, Values: values}
	s.mu.Lock()
	s.jobs[job.JobID], s.received = got, append(s.received, got)
	s.mu.Unlock()
	w.WriteHeader(http.StatusAccepted)
}

func (s *Service) result(id string, job Received) []byte {
	line := map[string]any{"contractVersion": 1, "jobId": id, "model": s.Model, "grid": job.Grid, "structures": s.Table}
	g := &job.Grid
	numbers := make([]byte, len(job.Values))
	for i, hu := range job.Values {
		numbers[i] = s.Label(i/(g.Rows*g.Columns), i/g.Columns%g.Rows, i%g.Columns, hu)
	}
	if s.Dimension > 0 {
		var vectors []byte
		line["embeddings"], vectors = s.vectors()
		numbers = append(numbers, vectors...)
	}
	if s.Line != nil {
		s.Line(line)
	}
	if s.Numbers != nil {
		numbers = s.Numbers(numbers)
	}
	head, _ := json.Marshal(line)
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	_, _ = z.Write(append(append(head, '\n'), numbers...))
	_ = z.Close()
	if s.Packed != nil {
		return s.Packed(packed.Bytes())
	}
	return packed.Bytes()
}

func (s *Service) vectors() (table map[string]any, out []byte) {
	add := func(vector []float32) {
		for _, v := range vector {
			out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
		}
	}
	labels := []int{}
	for _, t := range s.Table {
		if t.Vector != nil {
			labels = append(labels, int(t.Label))
			add(t.Vector)
		}
	}
	table = map[string]any{"dimension": s.Dimension, "structures": labels}
	if p := s.Patches; p != nil {
		table["patches"] = map[string]any{
			"originMm": p.OriginMm, "stepMm": p.StepMm, "sizeMm": p.SizeMm, "dimensions": p.Dimensions, "count": len(p.List),
		}
		for _, patch := range p.List {
			for _, at := range patch.At {
				out = binary.LittleEndian.AppendUint16(out, uint16(at)) // #nosec G115 -- small numbers of a test
			}
			add(patch.Vector)
		}
	}
	return table, out
}
