package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// getDicom runs a dicom command that reads, and returns what was asked for.
func getDicom(t *testing.T, status int, answer string, args ...string) (out, asked string, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	out, err = runCLI(t, server.URL, append([]string{"dicom"}, args...)...)
	return out, asked, err
}

const testEvent = `{"key":"dicom/events/1","date":"2023-05","kind":"laboratory","organ":"kidney","test":"uricAcid","value":6.1,"unit":"mg/dL","note":"by \u001bphone"`

func TestDicomEventsList(t *testing.T) {
	answer := `{"events":[` + testEvent + `,"versions":[{"date":"2023","kind":"laboratory","test":"uricAcid"}]},
		{"key":"dicom/events/2","date":"2023-06-01","kind":"shockWave","side":"left","clearedConfirmedByImaging":"no"}]}`
	out, asked, err := getDicom(t, 200, answer, "events", "list", "-c", "scans", "--subject", "case-17", "--versions")
	want := "dicom/events/1\t2023-05\tlaboratory\tkidney\turicAcid 6.1 mg/dL\tnote: by \uFFFDphone\n" +
		"  earlier:\t2023\tlaboratory\turicAcid\n" +
		"dicom/events/2\t2023-06-01\tshockWave\tleft\tcleared on a scan: no\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/events?collection=scans&history=true&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
	if out, _, err = getDicom(t, 200, `{"events":[]}`, "--json", "events", "list", "-c", "scans", "--subject", "s"); err != nil || out != "{\"events\":[]}\n" {
		t.Errorf("%q %v", out, err)
	}
	outputJSON = false
	if _, _, err = getDicom(t, 404, `{"error":"no study of this subject","reason":"noSubject"}`, "events", "list", "-c", "scans", "--subject", "s"); err == nil || !strings.Contains(err.Error(), "no study of this subject") {
		t.Error(err)
	}
	if _, _, err = getDicom(t, 200, `<html>`, "events", "list", "-c", "scans", "--subject", "s"); err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Error(err)
	}
}

func TestDicomEventsAddAndRemove(t *testing.T) {
	out, asked, err := askDicom(t, 201, testEvent+`}`, "events", "add", "-c", "scans", "--subject", "case-17", "--date", "2023-05",
		"--kind", "laboratory", "--test", "uricAcid", "--value", "0", "--unit", "mg/dL", "--cleared", "no")
	if err != nil || !strings.HasPrefix(out, "dicom/events/1\t2023-05\tlaboratory") {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/events/add", `{"collection":"scans","subjectId":"case-17","date":"2023-05","kind":"laboratory",
		"test":"uricAcid","value":0,"unit":"mg/dL","clearedConfirmedByImaging":"no"}`)

	out, asked, err = askDicom(t, 200, `{"deleted":"dicom/events/1"}`, "events", "remove", "dicom/events/1", "-c", "scans")
	if err != nil || out != "removed dicom/events/1\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/events/delete", `{"collection":"scans","key":"dicom/events/1"}`)
}

func TestDicomHistory(t *testing.T) {
	answer := `{"studiesTotal":60,"truncated":true,"disclaimer":"Not a diagnosis.","entries":[
		{"type":"study","study":{"key":"dicom/1","modality":"CT"}},
		{"type":"event","date":"2023-05","event":{"kind":"symptom","side":"left"}},
		{"type":"calculation","daysFromFirst":12,"calculation":{"status":"calculated","outdated":["events"],
			"explanations":[{"name":"One","value":0.5,"low":0.25,"high":0.75},{"name":"Two","value":null,"low":0,"high":1}]}}],
		"organs":[{"organ":"leftKidney","dates":[{"studyDate":"2023-01-01","state":"measured","volumeMl":150,"meanHu":31.5},{"daysFromFirst":0,"state":"notAnalysed"}]}],
		"findings":[{"ref":"f1","kind":"denseFocus","organ":"leftKidney","dates":[
			{"studyDate":"2023-01-01","state":"detected","maxDiameterMm":4.5,"coreHu":600,"peakHu":700},{"studyDate":"2024-01-01","state":"notAssessable","reason":"outsideScan"}]}]}`
	out, asked, err := getDicom(t, 200, answer, "history", "-c", "scans", "--subject", "case-17", "--deidentify")
	want := "no date\tstudy\tCT\tdicom/1\n" +
		"2023-05\tevent\tsymptom\tleft\n" +
		"day 12\tcalculation\tcalculated\tOne 50 % (25 to 75 %)\tTwo 0 to 100 %\toutdated: events\n" +
		"organ leftKidney\t2023-01-01\tmeasured\t150.0 ml\tmean 31.5 HU\n" +
		"organ leftKidney\tday 0\tnotAnalysed\n" +
		"f1 denseFocus leftKidney\t2023-01-01\tdetected\t4.5 mm\tcore 600 HU\tpeak 700 HU\n" +
		"f1 denseFocus leftKidney\t2024-01-01\tnotAssessable (outsideScan)\n" +
		"the oldest of the 60 studies are left out\nNot a diagnosis.\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/history?collection=scans&deidentify=true&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
}

func TestDicomHypotheses(t *testing.T) {
	answer := `{"text":"Explanations\n- One\u001b: 50 %\n","result":{"missing":["newAtPlace"]},"stored":{"key":"dicom/1/hypotheses/2"}}`
	args := []string{"hypotheses", testMask, "-c", "scans", "--subject", "case-17"}
	out, asked, err := askDicom(t, 200, answer, append(args, "--at", "1,2,3", "--set", "a=0.4", "--set", "b=0.1..0.3",
		"--scenario", "x", "--store", "--deidentify")...)
	if err != nil || out != "Explanations\n- One\uFFFD: 50 %\nmissing: --set newAtPlace=...\nstored as dicom/1/hypotheses/2\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/hypotheses", `{"collection":"scans","subjectId":"case-17","text":true,"store":true,"deidentify":true,"scenario":"x",
		"focus":{"mask":"`+testMask+`","centre":{"slice":1,"row":2,"column":3}},"settings":{"factors":{"a":{"value":0.4},"b":{"low":0.1,"high":0.3}}}}`)

	_, asked, err = askDicom(t, 200, `{"text":""}`, args...)
	if err != nil {
		t.Error(err)
	}
	wantAsked(t, asked, "/v1/dicom/hypotheses", `{"collection":"scans","subjectId":"case-17","text":true,"focus":{"mask":"`+testMask+`"},"settings":{"factors":{}}}`)

	for _, wrong := range [][]string{{"--at", "1,2"}, {"--set", "a"}, {"--set", "=1"}, {"--set", "a=x"}, {"--set", "a=0.1.."}, {"--set", "a=..1"},
		{"--set", "a=1", "--set", "a=0"}} {
		if _, asked, err = askDicom(t, 200, answer, append(args, wrong...)...); err == nil || asked != "" {
			t.Errorf("%v: asked %q, %v", wrong, asked, err)
		}
	}
}
