package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testSeries = "dicom/1.2/3.4"
	testMask   = testSeries + dicomMasksPart + "left-kidney"
)

// askDicom runs a dicom command against a server that gives one answer, and
// returns the output with what the server was asked.
func askDicom(t *testing.T, status int, answer string, args ...string) (out, asked string, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = r.Method + " " + r.URL.Path + " " + string(body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	out, err = runCLI(t, server.URL, append([]string{"dicom"}, args...)...)
	return out, asked, err
}

// wantAsked compares a request without the order of its keys.
func wantAsked(t *testing.T, asked, path, body string) {
	t.Helper()
	sent, ok := strings.CutPrefix(asked, "POST "+path+" ")
	var got, want any
	if !ok || json.Unmarshal([]byte(sent), &got) != nil || json.Unmarshal([]byte(body), &want) != nil {
		t.Fatalf("asked %s", asked)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("asked %s, want %s", a, b)
	}
}

func TestDicomSegmentOrgan(t *testing.T) {
	answer := `{"key":"` + testMask + `","label":"Left \u001bkidney","volumeMm3":150250,"caveats":["check it"]}`
	out, asked, err := askDicom(t, 200, answer, "segment", testSeries, "-c", "scans", "--organ", "leftKidney", "--name", "one")
	if err != nil || out != testMask+"\tLeft \uFFFDkidney\t150.2 ml\nnote: check it\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/segment", `{"collection":"scans","key":"`+testSeries+`","organ":"leftKidney","name":"one"}`)
	if out, _, err = askDicom(t, 200, answer, "--json", "segment", testSeries, "-c", "scans", "--organ", "liver"); err != nil || !json.Valid([]byte(out)) {
		t.Errorf("%q %v", out, err)
	}
	outputJSON = false
}

func TestDicomSegmentFocus(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"key":"m","label":"Left kidney focus 1"}`,
		"segment", testSeries, "-c", "scans", "--focus", testMask, "--at", "4,5,6")
	if err != nil || out != "m\tLeft kidney focus 1\tvolume unknown\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/segment",
		`{"collection":"scans","key":"`+testSeries+`","focus":{"mask":"`+testMask+`","centre":{"slice":4,"row":5,"column":6}}}`)
}

func TestDicomReviewPrintsItsLists(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{
		"dates":[{"studyDate":"2025-01-10","volumeMl":150,"meanHu":31.5},{"studyDate":"2025-07-10","meanHu":30}],
		"candidates":[{"direction":"lower","centre":{"slice":1,"row":2,"column":3},"volumeMl":1.5,"differenceHu":-20}],
		"denseFoci":[{"centre":{"slice":4,"row":5,"column":6},"maxDiameterMm":4.5,"maxHu":600,"suggestion":"possibleStone","confidence":0.7}],
		"novelty":{"regions":[{"centre":{"slice":7,"row":8,"column":9},"volumeMl":0.5,"score":6,"flaggedBy":["self","prior"]}]},
		"caveats":[],"disclaimer":"Not a diagnosis."}`,
		"review", testMask, "-c", "scans", "--novelty", "--reference", "other")
	want := "date 2025-01-10\t150.0 ml\tmean 31.5 HU\ndate 2025-07-10\tvolume unknown\tmean 30 HU\n" +
		"density lower\tat 1,2,3\t1.5 ml\tdifference -20 HU\n" +
		"dense focus\tat 4,5,6\t4.5 mm\tmaximum 600 HU\tsuggestion possibleStone, confidence 0.7\n" +
		"unusual region\tat 7,8,9\t500 mm³\tscore 6\tunlike self, prior\nNot a diagnosis.\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/review",
		`{"collection":"scans","key":"`+testSeries+`","mask":"`+testMask+`","reference":"other","novelty":{}}`)
}

func TestDicomReviewPrintsTheLiver(t *testing.T) {
	for answer, want := range map[string]string{
		`{"liverDensity":{"meanHu":31,"liverMinusSpleenHu":-17,"suggestions":[
			{"suggestion":"lowLiverDensity","reasons":["below 40 HU"]},{"suggestion":"lowLiverDensity","part":"upperLeft","reasons":[]}]}}`: "liver tissue\tmean 31 HU\tliver minus spleen -17 HU\n" +
			"suggestion lowLiverDensity\tthe whole liver\n  reason: below 40 HU\nsuggestion lowLiverDensity\tupperLeft\n",
		`{"liverDensity":{"meanHu":110,"contrastReason":"contrast agent","suggestions":[]}}`: "liver tissue\tmean 110 HU\nliver density not judged: contrast agent\n",
	} {
		if out, _, err := askDicom(t, 200, answer, "review", testMask, "-c", "scans"); err != nil || out != want {
			t.Errorf("%q %v", out, err)
		}
	}
}

func TestDicomReviewAndSegmentRefusals(t *testing.T) {
	for want, args := range map[string][]string{
		"give either --organ or --focus": {"segment", testSeries, "-c", "scans"},
		"--focus needs --at":             {"segment", testSeries, "-c", "scans", "--focus", testMask, "--at", "1,2"},
		"is not the key of a mask":       {"review", testSeries, "-c", "scans"},
	} {
		if _, asked, err := askDicom(t, 200, `{}`, args...); err == nil || !strings.Contains(err.Error(), want) || asked != "" {
			t.Errorf("%s: %v, asked %q", want, err, asked)
		}
	}
	if _, _, err := askDicom(t, 422, `{"error":"the organ was not found"}`, "segment", testSeries, "-c", "scans", "--organ", "gallbladder"); err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Errorf("%v", err)
	}
	if _, _, err := askDicom(t, 404, `{"error":"no such mask"}`, "review", testMask, "-c", "scans"); err == nil || strings.Contains(err.Error(), "does not offer") {
		t.Errorf("%v", err)
	}
	if _, _, err := askDicom(t, 200, `not JSON`, "review", testMask, "-c", "scans"); err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("%v", err)
	}
}
