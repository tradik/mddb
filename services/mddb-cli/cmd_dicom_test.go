package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeDicom is a file the CLI takes for DICOM: preamble, magic, and one
// element so that the files differ.
func fakeDicom(text string) []byte {
	b := append(make([]byte, dicomPreambleBytes), dicomMagic...)
	b = append(b, 0x08, 0x00, 0x60, 0x00, 'L', 'O', byte(len(text)), 0)
	return append(b, text...)
}

func writeTestFile(t *testing.T, content []byte, elem ...string) string {
	t.Helper()
	path := filepath.Join(elem...)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// receivedUpload is one POST /v1/upload as the server saw it.
type receivedUpload struct {
	fields map[string][]string
	names  []string
	files  [][]byte
}

// dicomServer answers the module check with check, and the n-th upload with
// answers[n].
type dicomServer struct {
	*httptest.Server
	uploads []receivedUpload
}

func newDicomServer(t *testing.T, check failure, answers ...failure) *dicomServer {
	t.Helper()
	ds := &dicomServer{}
	ds.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := check
		if r.URL.Path == "/v1/upload" {
			up := receivedUpload{}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("the upload is not a form: %v", err)
				return
			}
			up.fields = r.MultipartForm.Value
			for _, fh := range r.MultipartForm.File["files[]"] {
				f, err := fh.Open()
				if err != nil {
					t.Error(err)
					return
				}
				data, _ := io.ReadAll(f)
				_ = f.Close()
				up.names, up.files = append(up.names, fh.Filename), append(up.files, data)
			}
			answer = answers[len(ds.uploads)]
			ds.uploads = append(ds.uploads, up)
		} else if r.URL.Path != "/v1/dicom/timeline" || r.URL.Query().Get("collection") != "scans" {
			t.Errorf("unexpected request %s", r.URL)
		}
		if answer.status == http.StatusServiceUnavailable && !strings.Contains(answer.body, "without") {
			w.Header().Set("Retry-After", "7")
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(ds.Close)
	return ds
}

// moduleOn is the answer of a server that can import: it wants a subject.
var moduleOn = failure{400, `{"error":"missing subjectId"}`}

// runDicomCLI runs the command and returns stdout, stderr and the error.
func runDicomCLI(t *testing.T, server string, args ...string) (string, string, error) {
	t.Helper()
	log, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = log
	out, runErr := runCLI(t, server, append([]string{"dicom", "import"}, args...)...)
	os.Stderr = orig
	_ = log.Close()
	text, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	return out, string(text), runErr
}

const oneSeries = `{"studies":[{"key":"dicom/1","subjectId":"case-17"}],"series":[{"key":"dicom/1/2","sliceCount":2,"state":"complete"}]}`

func TestDicomImportDirectory(t *testing.T) {
	dir := t.TempDir()
	first, second := fakeDicom("one"), fakeDicom("two")
	writeTestFile(t, first, dir, "Kowalski Jan", "IM0001")
	writeTestFile(t, second, dir, "Kowalski Jan", "b.dcm")
	writeTestFile(t, []byte("a viewer's manual"), dir, "README.dcm")
	ds := newDicomServer(t, moduleOn, failure{200, oneSeries})

	out, progress, err := runDicomCLI(t, ds.URL, dir, "-c", "scans", "--subject", "case-17", "--body-part", "CHEST")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "1 study(ies), 1 series in scans")
	mustContain(t, out, "study dicom/1\tsubject case-17")
	mustContain(t, out, "✓ series dicom/1/2\t2 slice(s)\tcomplete")
	mustContain(t, out, "skipped 1 file(s) that are not DICOM")
	mustContain(t, progress, "sending request 1 of 1: 2 file(s)")

	up := ds.uploads[0]
	if got := strings.Join(up.names, " "); got != "file-000001.dcm file-000002.dcm" {
		t.Errorf("names sent: %s", got)
	}
	if !bytes.Equal(up.files[0], first) || !bytes.Equal(up.files[1], second) {
		t.Error("the files did not arrive as they are on disk")
	}
	want := map[string][]string{"collection": {"scans"}, "lang": {"en_US"}, "subjectId": {"case-17"}, "bodyPart": {"CHEST"}}
	if !jsonEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
}

func TestDicomImportZipIsSentAsItIs(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("IM0001")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(fakeDicom("one"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := writeTestFile(t, buf.Bytes(), t.TempDir(), "kowalski.zip")
	ds := newDicomServer(t, moduleOn, failure{200, `{"studies":[{"key":"dicom/1","series":[{"key":"dicom/1/2","slices":1,"importState":"complete"}]}],
		"problems":[{"entry":1,"reason":"not an image"}]}`})

	out, problems, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "✓ series dicom/1/2\t1 slice(s)\tcomplete")
	mustContain(t, problems, "! entry 1: not an image")
	up := ds.uploads[0]
	if up.names[0] != "file-000001.zip" || !bytes.Equal(up.files[0], buf.Bytes()) {
		t.Errorf("the ZIP was not sent as it is: %v", up.names)
	}
	if _, sent := up.fields["subjectId"]; sent {
		t.Error("an empty subject was sent")
	}
}

// A series in a compression the server does not decode is stored, but offers
// no image: the summary must not pass it off as complete.
func TestDicomImportShowsSeriesWithoutPixels(t *testing.T) {
	ds := newDicomServer(t, moduleOn, failure{200, `{"added":2,"studies":[{"key":"dicom/1","series":[
		{"key":"dicom/1/2","sliceCount":1,"importState":"complete","hasPixels":false,"reason":"transfer syntax not supported"},
		{"key":"dicom/1/3","sliceCount":4,"importState":"complete","hasPixels":true}]}]}`})
	path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
	out, _, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "! series dicom/1/2\t1 slice(s)\tstored without pixels: transfer syntax not supported")
	mustContain(t, out, "✓ series dicom/1/3\t4 slice(s)\tcomplete")
}

func TestDicomImportShowsProblemsWithLocalNames(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, fakeDicom("one"), dir, "a", "IM1")
	writeTestFile(t, fakeDicom("two"), dir, "a", "IM2")
	ds := newDicomServer(t, moduleOn, failure{200, `{"series":[{"key":"k","state":"complete"}],
		"problems":[{"entry":2,"message":"no pixels"},{"entry":9,"message":"beyond"}],"errors":["plain text"]}`})

	out, problems, err := runDicomCLI(t, ds.URL, dir, "-c", "scans", "--json")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, problems, "! "+filepath.Join("a", "IM2")+": no pixels")
	mustContain(t, problems, "! entry 9: beyond")
	mustContain(t, problems, "! plain text")
	if strings.Contains(out, "IM2") {
		t.Errorf("a local name is in the result: %s", out)
	}
	var res struct {
		Files    int              `json:"files"`
		Requests []map[string]any `json:"requests"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.Files != 2 || len(res.Requests) != 1 {
		t.Errorf("--json printed %s (%v)", out, err)
	}
}

// manyDicomFiles fills a directory with more files than one request takes.
func manyDicomFiles(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for i := range dicomRequestFiles + 1 {
		writeTestFile(t, fakeDicom("x"), dir, fmt.Sprintf("IM%04d", i))
	}
	return dir
}

func TestDicomImportJoinsRequests(t *testing.T) {
	ds := newDicomServer(t, moduleOn,
		failure{200, `{"studies":[{"key":"s"},{"key":""}],"series":[{"key":"k","slices":500,"state":"partial"}]}`},
		failure{200, `{"studies":[{"key":"s"}],"series":[{"key":"k","slices":501,"state":"complete"}]}`})
	out, _, err := runDicomCLI(t, ds.URL, manyDicomFiles(t), "-c", "scans")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "1 study(ies), 1 series")
	mustContain(t, out, "✓ series k\t501 slice(s)\tcomplete")
	if len(ds.uploads) != 2 || len(ds.uploads[0].names) != dicomRequestFiles || len(ds.uploads[1].names) != 1 {
		t.Errorf("%d uploads", len(ds.uploads))
	}
}

// A request that fails ends the import, but what is stored is still told.
func TestDicomImportStopsAtAFailedRequest(t *testing.T) {
	ds := newDicomServer(t, moduleOn, failure{200, oneSeries}, failure{500, `{"error":"disk full"}`})
	out, _, err := runDicomCLI(t, ds.URL, manyDicomFiles(t), "-c", "scans")
	if err == nil || !strings.Contains(err.Error(), "request 2 of 2") || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("err = %v", err)
	}
	mustContain(t, out, "series dicom/1/2")
}

// A server that says when it is free gets the same request again, up to a
// limit; any other failure ends the import at once.
func TestDicomImportWaitsForABusyServer(t *testing.T) {
	busy, done := failure{503, `{"error":"the server is importing other DICOM files"}`}, failure{200, oneSeries}
	for name, c := range map[string]struct {
		answers []failure
		waits   int
		want    string
	}{
		"free after two":      {[]failure{busy, busy, done}, 2, ""},
		"never free":          {[]failure{busy, busy, busy, busy, busy, busy, busy}, dicomRetries, "importing other"},
		"no time given":       {[]failure{{503, `{"error":"503 without a time"}`}}, 0, "without a time"},
		"another one follows": {[]failure{busy, {500, `{"error":"disk full"}`}}, 1, "disk full"},
	} {
		t.Run(name, func(t *testing.T) {
			var waited []time.Duration
			dicomWait = func(d time.Duration) { waited = append(waited, d) }
			t.Cleanup(func() { dicomWait = time.Sleep })
			path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
			ds := newDicomServer(t, moduleOn, c.answers...)
			_, progress, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			if len(waited) != c.waits || c.waits > 0 && waited[0] != 7*time.Second || len(ds.uploads) != len(c.answers) {
				t.Errorf("waited %v, %d uploads", waited, len(ds.uploads))
			}
			if n := strings.Count(progress, "sending the request again in 7s"); n != c.waits {
				t.Errorf("%d progress lines: %s", n, progress)
			}
			for _, up := range ds.uploads {
				if len(up.files) != 1 || !bytes.Equal(up.files[0], fakeDicom("one")) {
					t.Error("a request was not complete")
				}
			}
		})
	}
}

func TestDicomImportFailsWhenASeriesDid(t *testing.T) {
	for name, c := range map[string]struct{ answer, want, out string }{
		"failed":     {`{"series":[{"key":"a","state":"complete"},{"key":"b","state":"failed","reason":"too many slices"}]}`, "1 of 2 series", "✗ series b\t0 slice(s)\tfailed: too many slices"},
		"error":      {`{"series":[{"error":"mixed sizes"}]}`, "1 of 1 series", "failed: mixed sizes"},
		"partial":    {`{"series":[{"key":"a","state":"partial"}]}`, "1 of 1 series", "✗ series a\t0 slice(s)\tpartial"},
		"nothing":    {`{"failed":1,"errors":["unsupported"]}`, "stored no series", "0 series"},
		"some files": {`{"failed":1,"series":[{"key":"a","state":"complete"}]}`, "refused 1 file(s)", "✓ series a"},
		"not JSON":   {`<html>`, "parse response", ""},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
			ds := newDicomServer(t, moduleOn, failure{200, c.answer})
			out, _, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			mustContain(t, out, c.out)
		})
	}
}

// Nothing is uploaded to a server that cannot import.
func TestDicomImportChecksTheModuleFirst(t *testing.T) {
	for name, c := range map[string]struct {
		check failure
		want  string
	}{
		"module off": {failure{404, `{"error":"feature disabled","feature":"dicom"}`}, "switch its dicom feature on"},
		"no auth":    {failure{403, `{"error":"set MDDB_AUTH_ENABLED=true, or MDDB_DICOM_ALLOW_NO_AUTH=true"}`}, "runs without authentication"},
		"no key":     {failure{401, `{"error":"unauthorized"}`}, "--api-key"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
			ds := newDicomServer(t, c.check)
			_, _, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			if len(ds.uploads) != 0 {
				t.Error("files were uploaded")
			}
		})
	}
}

func TestDicomImportExplainsRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		answer failure
		want   string
	}{
		"not implemented": {failure{501, `{"error":"not implemented"}`}, "switch its dicom feature on"},
		"no subject":      {failure{400, `{"error":"subjectId is required"}`}, "--subject"},
		"read-only key":   {failure{403, `{"error":"forbidden"}`}, "write permission"},
		"too large":       {failure{413, `{"error":"over the limit"}`}, "MDDB_DICOM_MAX_UPLOAD_BYTES"},
		"body too large":  {failure{400, `{"error":"http: request body too large"}`}, "MDDB_DICOM_MAX_UPLOAD_BYTES"},
		"anything else":   {failure{400, `{"error":"bad collection"}`}, "bad collection"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
			// The check is refused for want of read permission: the import goes on.
			ds := newDicomServer(t, failure{403, `{"error":"forbidden"}`}, c.answer)
			out, _, err := runDicomCLI(t, ds.URL, path, "-c", "scans")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			if out != "" {
				t.Errorf("a summary of nothing: %s", out)
			}
		})
	}
}

func TestDicomImportWithoutAServer(t *testing.T) {
	path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if _, _, err := runDicomCLI(t, gone.URL, path, "-c", "scans"); err == nil {
		t.Error("no error without a server")
	}
	if err := errors.New("other"); explainDicomError(err) != err {
		t.Error("an error of another kind was changed")
	}
}

func TestDicomImportNeedsACollection(t *testing.T) {
	if _, _, err := runDicomCLI(t, "http://127.0.0.1:0", t.TempDir()); err == nil || !strings.Contains(err.Error(), "collection") {
		t.Errorf("err = %v", err)
	}
}
