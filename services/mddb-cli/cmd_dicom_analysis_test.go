package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const testLater = "dicom/1.3/3.4"

func TestDicomSpinePrintsItsLevels(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"spine":{"labelsCertain":false,
		"vertebrae":[{"label":"L1","heights":{"anteriorMm":25,"middleMm":24.5,"posteriorMm":26},"trabecularHu":150,"canalMm":null}],
		"discs":[{"label":"L1/L2","heights":{"anteriorMm":9,"middleMm":8,"posteriorMm":7}}],
		"levelsToReview":[{"label":"L1","measurement":"bodyHeight","value":18,"unit":"mm","comparison":25,"threshold":0.8,"reason":"It is low.",
			"centre":{"voxel":{"slice":10.4,"row":20,"column":30}}}],
		"warnings":["thick\u001b slices"]},
		"masks":[{"level":1,"label":"L1","key":"k"}],"disclaimer":"No diagnosis."}`,
		"spine", testSeries, "-c", "scans", "--store-masks", "--options", `{"maxOffsetMm":5}`)
	want := "the names of the levels are not certain\nvertebra\theight front / middle / back\tdensity inside\tcanal\nL1\t25 / 24.5 / 26 mm\t150 HU\t-\n" +
		"disc space\theight front / middle / back\nL1/L2\t9 / 8 / 7 mm\nto review\tL1\tbodyHeight 18 mm against 25\tlimit 0.8\tat 10,20,30\tIt is low.\n" +
		"mask\tL1\tk\nwarning: thick\uFFFD slices\nNo diagnosis.\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/spine", `{"collection":"scans","key":"`+testSeries+`","storeMasks":true,"options":{"maxOffsetMm":5}}`)
}

func TestDicomAortaPrintsItsParts(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"aorta":{"zonesCertain":false,
		"summary":{"maxMm":35,"maxUncertainty":{"plusMinus":2},"lengthMm":200,"zones":[{"zone":"thoracic","maxMm":28,"uncertainty":{"plusMinus":2,"interval":{"low":27,"high":31}}}]},
		"bifurcation":{"leftIliac":{"maxMm":12},"rightIliac":null},
		"calcium":{"volumeMm3":120,"score":80,"scoreUncertainty":{"plusMinus":9}},
		"placesToReview":[{"zone":"thoracic","level":"","measurement":"maxMm","value":35,"unit":"mm","threshold":30,"reason":"Wide.","uncertainty":{"plusMinus":2}}]},
		"masks":{"vessel":"v","calcium":"c"}}`, "aorta", testSeries, "-c", "scans")
	want := "largest diameter\t35 +/- 2 mm\n  thoracic\t28 (27 to 31) mm\n  left common iliac artery\t12 mm\nlength\t200 mm\ncalcium\t120 mm³\ncalcium score\t80 +/- 9\n" +
		"the parts of the aorta are not certain\nto review\tthoracic\tmaxMm 35 +/- 2 mm\tlimit 30\tat 0,0,0\tWide.\nmask\tcalcium\tc\nmask\tvessel\tv\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/aorta", `{"collection":"scans","key":"`+testSeries+`"}`)
}

func TestDicomBodyPrintsItsTissues(t *testing.T) {
	answer := `{"body":{"reference":{"level":"L3","levelCertain":false,"slice":43,"slab":{
		"circumferenceMm":{"value":900,"lowerBound":true,"uncertainty":{"low":890,"high":910}},"muscleHu":null}}},
		"stated":{"weightKg":80},"masks":{"bone":"b","muscle":""}}`
	out, _, err := askDicom(t, 200, answer, "body", testSeries, "-c", "scans")
	if want := "level\tL3, not certain\tslice 43\ncircumference\tat least 900 (890 to 910) mm\nstated with the scan\tweight 80 kg\theight -\nmask\tbone\tb\n"; err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if out, _, err = askDicom(t, 200, `{"body":{}}`, "--json", "body", testSeries, "-c", "scans"); err != nil || !json.Valid([]byte(out)) {
		t.Errorf("%q %v", out, err)
	}
	outputJSON = false
}

func TestDicomAnalysisComparisons(t *testing.T) {
	pair := `"beforeKey":"` + testSeries + `","afterKey":"` + testLater + `"`
	for _, c := range []struct {
		name, answer, out, more, asked string
	}{
		{"spine", `{"beforeDate":"2024-01-10","afterDate":"","comparison":{"changesToReview":[
			{"label":"L2","measurement":"anteriorMm","before":28,"after":20,"unit":"mm","threshold":2}],"warnings":["w"]}}`,
			"from 2024-01-10 to unknown date\nL2\tanteriorMm\t28 to 20 mm\tlimit 2\nwarning: w\n", `{"bodyHeightChangeMm":3}`, `,"compareOptions":{"bodyHeightChangeMm":3}`},
		{"aorta", `{"comparison":{"maximum":[{"segment":-1,"measurement":"maxMm","before":30,"after":31,"unit":"mm","change":1,"uncertainty":{"plusMinus":3},
			"beyondMeasurementError":false,"perYear":{"value":1,"plusMinus":3,"low":-2,"high":4}}],
			"calcium":{"segment":-1,"measurement":"calciumMm3","before":0,"after":9,"unit":"mm³","change":9,"beyondMeasurementError":true},
			"segments":[{"zone":"thoracic","level":"T11"}],"changesToReview":[{"segment":0,"measurement":"maxMm","before":1,"after":9,"unit":"mm","change":8}]}}`,
			"from unknown date to unknown date\nwhole aorta\tmaxMm\t30 to 31 mm\tchange 1 +/- 3, within its error\t1 +/- 3 in a year\n" +
				"whole aorta\tcalciumMm3\t0 to 9 mm³\tchange 9, larger than its error\nto review thoracic T11\tmaxMm\t1 to 9 mm\tchange 8, not judged\n", "", ""},
		{"body", `{"sideBySide":{"rows":[{"name":"weight","unit":"kg","source":"stated","before":80,"after":null,"change":null}],"notes":["n"]}}`,
			"from unknown date to unknown date\nweight\t80 to -\tchange -\tstated, not judged\nnote: n\n", "", ""},
	} {
		args := []string{c.name + "-compare", testSeries, testLater, "-c", "scans"}
		if c.more != "" {
			args = append(args, "--compare-options", c.more)
		}
		out, asked, err := askDicom(t, 200, c.answer, args...)
		if err != nil || out != c.out {
			t.Errorf("%s: %q %v", c.name, out, err)
		}
		wantAsked(t, asked, "/v1/dicom/"+c.name+"/compare", `{"collection":"scans",`+pair+c.asked+`}`)
	}
}

func TestDicomAnalysisRefusals(t *testing.T) {
	for _, args := range [][]string{
		{"spine", testSeries, "--options", "x"}, {"spine-compare", testSeries, testLater, "--options", "x"}, {"aorta-compare", testSeries, testLater, "--compare-options", "[]"},
	} {
		if _, asked, err := askDicom(t, 200, `{}`, append(args, "-c", "scans")...); err == nil || !strings.Contains(err.Error(), "is not a JSON object") || asked != "" {
			t.Errorf("%v: %v, asked %q", args, err, asked)
		}
	}
	// What the server says is shown without a hint about an import.
	for status, text := range map[int]string{400: "the two series are of different subjects", 413: "the series is too large", 422: "too thick"} {
		_, _, err := askDicom(t, status, `{"error":"`+text+`"}`, "spine-compare", testSeries, testLater, "-c", "scans")
		if err == nil || !strings.Contains(err.Error(), text) || strings.Contains(err.Error(), "--subject") || strings.Contains(err.Error(), "MDDB_") {
			t.Errorf("%d: %v", status, err)
		}
	}
}
