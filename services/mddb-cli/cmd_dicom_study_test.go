package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDicomReport(t *testing.T) {
	var asked string
	status, answer := http.StatusOK, "Study\n  volumeMl: 150 \x1b[31mml\n\nLimits\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	run := func(args ...string) (string, error) {
		return runCLI(t, server.URL, append([]string{"dicom", "report", "dicom/1.2", "-c", "scans"}, args...)...)
	}

	out, err := run()
	if err != nil || out != "Study\n  volumeMl: 150 \uFFFD[31mml\n\nLimits\n" {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/report?collection=scans&format=text&study=dicom%2F1.2" {
		t.Errorf("asked %s", asked)
	}

	answer = `{"schemaVersion":1}`
	out, err = run("--json", "--deidentify", "--measure-missing", "--reference-collection", "others")
	outputJSON = false
	if err != nil || out != answer+"\n" {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/report?collection=scans&deidentify=true&measureMissing=true&referenceCollection=others&study=dicom%2F1.2" {
		t.Errorf("asked %s", asked)
	}

	for value, want := range map[string]string{"none": "references=false", "one,two": "references=one%2Ctwo"} {
		if _, err = run("--references", value); err != nil || !strings.Contains(asked, want) {
			t.Errorf("asked %s, %v", asked, err)
		}
	}

	status, answer = http.StatusConflict, `{"error":"the study has no usable mask of an organ","reason":"nothingMeasured"}`
	if out, err = run(); err == nil || out != "" || !strings.Contains(err.Error(), "no usable mask") {
		t.Errorf("%q %v", out, err)
	}
}
