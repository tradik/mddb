package main

import (
	"net/http"
	"strings"
	"testing"
)

const testStudyJSON = `"study":{"citation":{"authors":"Smith A, Jones B","year":2019,"doi":"10.1/x\u001b"},"population":{"n":120,"description":"Healthy adults"}}`

func TestDicomReferencesList(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"entries":[{"id":"one","measurement":"volumeMl","place":"spleen","unit":"ml",`+testStudyJSON+`}],"statement":"The clinician decides."}`,
		"references", "list")
	want := "one\tvolumeMl, spleen\tml\tSmith A 2019, doi:10.1/x\uFFFD\tn = 120, Healthy adults\nnote: The clinician decides.\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if !strings.HasPrefix(asked, "GET /v1/dicom/references ") {
		t.Errorf("asked %s", asked)
	}
	if _, _, err = askDicom(t, http.StatusForbidden, `{"error":"no"}`, "references", "list"); err == nil {
		t.Error("a refusal was not reported")
	}
}

const testReferences = `"references":[{"measurement":{"name":"muscleCm2","place":"L3","value":{"value":150,"uncertainty":{"low":145,"high":156}}},"statement":"The clinician decides.","results":[
	{"entryId":"one","applicable":true,"unit":"cm²","definition":"Muscles in one slice.","notes":["Another scanner."],` + testStudyJSON + `,
		"percentile":{"value":{"percent":40},"low":{"percent":5,"edge":"below"},"high":{"percent":55}},
		"range":{"from":100,"to":200,"side":"within"},"cutOffs":[{"value":130,"side":"above","derivedAgainst":"survival"}]},
	{"entryId":"two","applicable":false,"reasons":["the height is not known","the age is not known"],` + testStudyJSON + `}]}]`

const testReferencesOut = "published values for muscleCm2, L3\t150 (145 to 156)\n" +
	"  one\tSmith A 2019, doi:10.1/x\uFFFD\tn = 120, Healthy adults\n    percentile 40, by the error of the measurement below 5 to 55\n" +
	"    range of the group 100 to 200 cm², the value is within\n    above the published limit of 130 cm², set against survival\n" +
	"    definition: Muscles in one slice.\n    notes: Another scanner.\n" +
	"  two\tSmith A 2019, doi:10.1/x\uFFFD\tn = 120, Healthy adults\n    not applicable because the height is not known; the age is not known\nnote: The clinician decides.\n"

func TestDicomAnalysisPrintsReferences(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"body":{},`+testReferences+`}`, "body", testSeries, "-c", "scans", "--references", "one,two")
	if err != nil || !strings.HasSuffix(out, testReferencesOut) {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/body", `{"collection":"scans","key":"`+testSeries+`","references":["one","two"]}`)
	if _, _, err = askDicom(t, 200, `{}`, "wall", testSeries, "-c", "scans", "--references", "none"); err == nil {
		t.Error("the wall has no published values and took the flag")
	}
}

func TestDicomReviewPrintsStones(t *testing.T) {
	estimate := `{"name":"A score","treatment":"shock waves","outcome":"stone free",` + `"population":{"patients":133},"citation":{"authors":"Tran TY, Pareek G","year":2015,"doi":"10.1/y"}`
	out, asked, err := askDicom(t, 200, `{"denseFoci":[
		{"centre":{"slice":1,"row":2,"column":3},"maxDiameterMm":5,"maxHu":900,"suggestion":"stone","confidence":0.8,"stoneFacts":{
			"size":{"largestDiameterMm":{"value":5.1,"uncertainty":{"low":4.6,"high":5.9}},"volumeMm3":{"value":60,"uncertainty":{}}},
			"density":{"meanHu":{"value":700}},"skinDistance":{"meanMm":null},"statement":"The clinician decides.",
			"planningFactors":[{"name":"largestDiameter","relation":"below","references":[10,20],"unit":"mm","withinError":true},{"name":"position","relation":"same","reference":"lower"}],
			"outcomeEstimates":[`+estimate+`,"estimate":{"percent":78.7,"score":2,"lowPercent":70,"highPercent":85},"lowPercent":41.3,"highPercent":78.7,"notes":["No limits."]},
				`+estimate+`,"reasons":["the age is not known"]}]}},
		{"centre":{"slice":4,"row":5,"column":6},"stoneFactsReason":"too many"}],`+testReferences+`}`,
		"review", testMask, "-c", "scans", "--references", "none", "--stone-options", `{"models":[]}`)
	want := "dense focus\tat 1,2,3\t5 mm\tmaximum 900 HU\tsuggestion stone, confidence 0.8\n" +
		"  largest diameter\t5.1 (4.6 to 5.9) mm\n  volume\t60 mm³\n  mean density\t700 HU\n  distance to the skin\t-\n" +
		"  beside a mark\tlargestDiameter\tbelow\tmarks 10, 20 mm\twithin the error\n  beside a mark\tposition\tsame\tmarks lower\n" +
		"  published rate\tA score\tshock waves, stone free\n    78.7 % with a score of 2, 95 % confidence interval 70 to 85, 41.3 to 78.7 % within the errors of the measurements\n" +
		"    from 133 patients, Tran TY 2015, doi:10.1/y\n    notes: No limits.\n" +
		"  published rate\tA score\tshock waves, stone free\n    not applicable because the age is not known\n    from 133 patients, Tran TY 2015, doi:10.1/y\n  note: The clinician decides.\n" +
		"dense focus\tat 4,5,6\t0 mm\tmaximum 0 HU\tsuggestion , confidence 0\n  not measured as a stone: too many\n" + testReferencesOut
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/review", `{"collection":"scans","key":"`+testSeries+`","mask":"`+testMask+`","references":false,"stoneFacts":{"models":[]}}`)
	if _, _, err = askDicom(t, 200, `{}`, "review", testMask, "-c", "scans", "--stone-options", "x"); err == nil {
		t.Error("options that are no JSON were sent")
	}
}
