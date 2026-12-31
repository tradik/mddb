package main

import (
	"strings"
	"testing"
)

func TestDicomOrgans(t *testing.T) {
	answer := `{"organs":[
		{"organ":"liver","status":"found","maskKey":"m1","volumeMl":1500,"confidence":0.8,"incomplete":true},
		{"organ":"spleen","status":"found","maskKey":"m2","kept":true},
		{"organ":"gallbladder","status":"notFound","reason":"notFound","message":"nothing \u001blooks like it","confidence":0.2}],
		"notLocated":[{"structure":"duodenum","reason":"it needs contrast agent"}],"caveats":["check it"]}`
	out, asked, err := askDicom(t, 200, answer, "organs", testSeries, "-c", "scans")
	want := "liver\tfound\t1500.0 ml\tm1\tconfidence 0.8\tthe scan ends inside it\n" +
		"spleen\tfound\tvolume unknown\tm2\tstored before\n" +
		"gallbladder\tnotFound\tconfidence 0.2\tnothing \uFFFDlooks like it\n" +
		"not looked for: duodenum\tit needs contrast agent\nnote: check it\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/organs", `{"collection":"scans","key":"`+testSeries+`"}`)

	_, asked, err = askDicom(t, 200, answer, "organs", testSeries, "-c", "scans", "--organs", "liver,spleen", "--prefer", "segmenter", "--replace")
	if err != nil {
		t.Fatal(err)
	}
	wantAsked(t, asked, "/v1/dicom/organs",
		`{"collection":"scans","key":"`+testSeries+`","organs":["liver","spleen"],"prefer":"segmenter","replace":true}`)
	if _, _, err = askDicom(t, 503, `{"error":"busy"}`, "organs", testSeries, "-c", "scans"); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Errorf("%v", err)
	}
}

func TestDicomReviewPrintsThePancreas(t *testing.T) {
	const start = `{"pancreasDensity":{"bodyThicknessMm":14.5,"tailThicknessMm":18,"meanHu":38,`
	const line = "pancreas\tbody 14.5 mm\ttail 18 mm\tmean 38 HU"
	for rest, want := range map[string]string{
		`"caveats":["no spleen"]}}`: line + "\n  note: no spleen\n",
		`"pancreasMinusSpleenHu":-9,"beyondMeasurementError":{"pancreasMinusSpleenHu":true}}}`:  line + "\tpancreas minus spleen -9 HU\n",
		`"pancreasMinusSpleenHu":-1,"beyondMeasurementError":{"pancreasMinusSpleenHu":false}}}`: line + "\tpancreas minus spleen -1 HU (within the measurement error)\n",
	} {
		if out, _, err := askDicom(t, 200, start+rest, "review", testMask, "-c", "scans"); err != nil || out != want {
			t.Errorf("%q %v", out, err)
		}
	}
}
