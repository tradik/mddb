package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testJobDone = `{"id":"ab12","state":"done","startedAt":"2027-01-02T03:04:05Z","series":[
	{"key":"dicom/1/2","state":"done","model":{"id":"m","version":"2"},"masks":[{"key":"dicom/1/2/masks/x","label":"Li\u001bver","volumeMm3":1500000}],
	 "notStored":[{"name":"table","message":"the operator left this structure out"}]},
	{"key":"dicom/1/3","state":"skipped","message":"it is not a CT"}]}`

const testJobText = "job ab12\tdone\t2027-01-02T03:04:05Z\n  dicom/1/2\tdone\tmodel m, version 2\n    dicom/1/2/masks/x\tLi\uFFFDver\t1500.0 ml\n" +
	"    not stored: table\tthe operator left this structure out\n  dicom/1/3\tskipped\tit is not a CT\n"

// jobServer answers one request after the other and notes them.
func jobServer(t *testing.T, answers ...string) (url string, asked *[]string) {
	t.Helper()
	dicomJobPause = 0
	asked = &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		answer := answers[min(len(*asked), len(answers))-1]
		if status, ok := strings.CutPrefix(answer, "!"); ok {
			http.Error(w, status, http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	return server.URL, asked
}

const testJobRunning = `{"id":"ab12","state":"running","startedAt":"now","series":[{"key":"dicom/1/2","state":"running","progress":0.25}]}`

func TestDicomSegmenterRunWaits(t *testing.T) {
	url, asked := jobServer(t, testJobRunning, testJobRunning, testJobDone)
	out, err := runCLI(t, url, "dicom", "segmenter", "run", "dicom/1/2", "-c", "scans", "--allow-recognizable")
	if err != nil || out != testJobText {
		t.Errorf("%q %v", out, err)
	}
	if got := *asked; len(got) != 3 || got[2] != "GET /v1/dicom/segmenter/job?collection=scans&id=ab12 " {
		t.Fatalf("%q", got)
	}
	wantAsked(t, (*asked)[0], "/v1/dicom/segmenter/run", `{"collection":"scans","key":"dicom/1/2","allowRecognizable":true}`)
}

func TestDicomSegmenterRunOnAStudy(t *testing.T) {
	url, asked := jobServer(t, testJobRunning)
	out, err := runCLI(t, url, "dicom", "segmenter", "run", "dicom/1", "-c", "scans", "--no-wait")
	if err != nil || !strings.HasSuffix(out, "  dicom/1/2\trunning 25 %\n") || len(*asked) != 1 {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, (*asked)[0], "/v1/dicom/segmenter/run", `{"collection":"scans","study":"dicom/1"}`)
}

func TestDicomSegmenterRunFails(t *testing.T) {
	for want, answers := range map[string][]string{
		"no model":            {`!{"error":"no model"}`},
		"not JSON":            {"<html>"},
		"job ab12":            {testJobRunning, `!{"error":"no such job"}`},
		"finished: failed":    {`{"id":"ab12","state":"failed"}`},
		"finished: cancelled": {testJobRunning, `{"id":"ab12","state":"cancelled"}`},
		"cannot unmarshal":    {`{"state":"done","series":[],"id":1}`},
	} {
		url, _ := jobServer(t, answers...)
		if out, err := runCLI(t, url, "dicom", "segmenter", "run", "dicom/1/2", "-c", "scans"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q %v", want, out, err)
		}
	}
}

func TestDicomSegmenterInfoAndJobs(t *testing.T) {
	url, asked := jobServer(t, `{"model":{"id":"m","version":"2"},"ready":true,"structures":[{"name":"kidney_left","organ":"leftKidney","stored":true},
		{"name":"bone","stored":true},{"name":"table","stored":false}],"jobs":[`+testJobDone+`]}`)
	out, err := runCLI(t, url, "dicom", "segmenter", "info", "-c", "scans")
	if want := "model m, version 2\tready\n  kidney_left\tstored as leftKidney\n  bone\n  table\tnot stored\n" + testJobText; err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if (*asked)[0] != "GET /v1/dicom/segmenter?collection=scans " {
		t.Errorf("%q", *asked)
	}
	url, _ = jobServer(t, `{"problem":"the segmenter cannot be reached","model":{"id":"m","version":"2"},"ready":false}`)
	if out, err = runCLI(t, url, "dicom", "segmenter", "info", "-c", "scans"); err != nil || out != "problem: the segmenter cannot be reached\nmodel m, version 2\tbusy\n" {
		t.Errorf("%q %v", out, err)
	}
	url, asked = jobServer(t, testJobDone)
	for _, name := range []string{"status", "cancel"} {
		if out, err := runCLI(t, url, "dicom", "segmenter", name, "ab12", "-c", "scans"); err != nil || out != testJobText {
			t.Errorf("%s: %q %v", name, out, err)
		}
	}
	if (*asked)[0] != "GET /v1/dicom/segmenter/job?collection=scans&id=ab12 " {
		t.Errorf("%q", *asked)
	}
	wantAsked(t, (*asked)[1], "/v1/dicom/segmenter/cancel", `{"collection":"scans","id":"ab12"}`)
}

func TestDicomCurrent(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"outlines":[{"maskKey":"a","source":"segmenter","reviewStatus":"candidate","model":{"id":"m","version":"2"},"current":true},
		{"maskKey":"b","source":"builtin","reviewStatus":"confirmed","current":false}]}`, "current", "a", "-c", "scans")
	if err != nil || out != "a\tsegmenter\tcandidate\tmodel m, version 2\tcurrent\nb\tbuiltin\tconfirmed\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/mask/current", `{"collection":"scans","mask":"a"}`)
}

// The organ of the model is asked for, and the answer says when the server had to
// find it.
func TestDicomSegmentPrefer(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"key":"k","label":"Liver","volumeMm3":1500000,"fallback":{"reason":"notRun","message":"it has not worked on this series yet"}}`,
		"segment", testSeries, "-c", "scans", "--organ", "liver", "--prefer", "segmenter")
	if err != nil || out != "k\tLiver\t1500.0 ml\nfound by the server: it has not worked on this series yet\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/segment", `{"collection":"scans","key":"`+testSeries+`","organ":"liver","prefer":"segmenter"}`)
}
