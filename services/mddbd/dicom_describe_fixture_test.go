package main

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	json "mddb/internal/jsonx"
)

// dscModel is a describing model that keeps what it was sent.
type dscModel struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
	header http.Header
	// status and answer are what it says; before runs first, if set.
	status int
	answer string
	before func()
}

const dscText = "A bright box on a dark ground."

// dscSecrets are values of the series that must not leave the server.
var dscSecrets = []string{"2.25", "CASE-17", "PHANTOM", "4711", "1970", "2025", "WORDS", "docs", "dicom", "LEAK", "alice", "S1"}

// dscServer is a server that may send images of serKey, a CT with every kind of
// metadata, and the model it sends them to.
func dscServer(t *testing.T) (*Server, *dscModel) {
	t.Helper()
	s := dicomTestServer(t)
	dscSeries(nil).store(t, s, "docs", serKey)
	m := &dscModel{status: http.StatusOK, answer: `{"choices":[{"message":{"content":"` + dscText + `"}}]}`}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.bodies, m.header = append(m.bodies, string(body)), r.Header.Clone()
		if m.before != nil {
			m.before()
		}
		w.WriteHeader(m.status)
		_, _ = io.WriteString(w, m.answer)
	}))
	t.Cleanup(m.Close)
	s.Dicom.Describe = true
	t.Setenv("MDDB_DESCRIBE_API_URL", m.URL)
	t.Setenv("MDDB_DESCRIBE_API_KEY", "describe-key")
	t.Setenv("MDDB_DESCRIBE_MODEL", "eyes-1")
	return s, m
}

// dscSeries is serCT with identifying metadata, changed by change.
func dscSeries(change func(*serSeries)) *serSeries {
	c := serCT()
	for key, value := range map[string]string{
		dicomMetaSubjectID: "CASE-17", dicomMetaStudyUID: "2.25.1", dicomMetaSeriesUID: "2.25.2", dicomMetaBodyPart: "ABDOMEN",
		dicomMetaPatientName: "PHANTOM", dicomMetaPatientID: "4711", dicomMetaPatientBirthDate: "1970-01-02",
		dicomMetaDescription: "WORDS of the scanner",
	} {
		c.meta[key] = value
	}
	if change != nil {
		change(c)
	}
	return c
}

func dscCall(t *testing.T, s *Server, fields string) *httptest.ResponseRecorder {
	t.Helper()
	return dscCallKey(s, serKey, fields)
}

func dscCallKey(s *Server, key, fields string) *httptest.ResponseRecorder {
	return mskServe(s, dscRequest(`{"collection":"docs","key":"`+key+`"`+fields+`}`))
}

func dscRequest(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/dicom/describe", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func dscMade(t *testing.T, s *Server, fields string) dicomDescriptionAnswer {
	t.Helper()
	return mskDecode[dicomDescribeResponse](t, dscCall(t, s, fields), http.StatusOK).Description
}

// dscRefused requires a refusal that names no stored value, and that nothing was
// sent to the model.
func dscRefused(t *testing.T, name string, m *dscModel, rec *httptest.ResponseRecorder, status int, reason, text string) {
	t.Helper()
	var body struct{ Error, Reason string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != status || body.Reason != reason || !strings.Contains(body.Error, text) {
		t.Errorf("%s: %d %s, want %d %q %q", name, rec.Code, rec.Body, status, reason, text)
	}
	noneOf(t, name, rec.Body.String(), "2.25", "PHANTOM", "CASE-17", "describe-key")
	if len(m.bodies) != 0 {
		t.Errorf("%s: %d requests were sent", name, len(m.bodies))
	}
}

// dscSent is a request as the model got it: its texts in order, and its images.
func dscSent(t *testing.T, body string) (texts []string, images [][]byte) {
	t.Helper()
	var sent struct {
		Model    string
		Messages []struct {
			Role    string
			Content json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(body), &sent); err != nil || sent.Model != "eyes-1" || len(sent.Messages) != 2 ||
		sent.Messages[0].Role != "system" || sent.Messages[1].Role != "user" {
		t.Fatalf("%v: %.300s", err, body)
	}
	var rules string
	var parts []struct {
		Type, Text string
		ImageURL   struct{ URL string } `json:"image_url"`
	}
	if json.Unmarshal(sent.Messages[0].Content, &rules) != nil || json.Unmarshal(sent.Messages[1].Content, &parts) != nil {
		t.Fatalf("%.300s", body)
	}
	texts = []string{rules}
	for _, part := range parts {
		if part.Type == "text" {
			texts = append(texts, part.Text)
			continue
		}
		encoded, ok := strings.CutPrefix(part.ImageURL.URL, "data:image/png;base64,")
		png, err := base64.StdEncoding.DecodeString(encoded)
		if !ok || err != nil {
			t.Fatalf("not an image: %.60s", part.ImageURL.URL)
		}
		images = append(images, png)
	}
	return texts, images
}
