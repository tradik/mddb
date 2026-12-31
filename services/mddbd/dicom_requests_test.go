package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/mesh"
)

// decodeAndCheck does what serveDicom does with a request before its function.
func decodeAndCheck[Req dicomRequest](decode func(*http.Request) (Req, error), target, body string) (Req, error) {
	req, err := decode(httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)))
	if err == nil {
		err = req.validate()
	}
	return req, err
}

// wantDicomRefusal requires a 400 whose text contains want.
func wantDicomRefusal(t *testing.T, input string, err error, want string) {
	t.Helper()
	detail := dicomErrorDetail(err)
	if detail == nil || detail["status"] != http.StatusBadRequest || !strings.Contains(err.Error(), want) {
		t.Errorf("%.80s: %v, want 400 with %q", input, err, want)
	}
}

var longDicomText = strings.Repeat("x", 513)

func TestDicomTimelineRequest(t *testing.T) {
	q, err := decodeAndCheck(decodeDicomTimeline, "/?collection=c&subjectId=S1&bodyPart=PART-A&modality=CT", "")
	if err != nil || *q != (dicomTimelineRequest{"c", "S1", "PART-A", "CT"}) {
		t.Errorf("%+v, %v", q, err)
	}
	for query, want := range map[string]string{
		"subjectId=S1":                                       "missing collection",
		"collection=c":                                       "missing subjectId",
		"collection=c&subjectId=%20":                         "missing subjectId",
		"collection=c&subjectId=" + longDicomText:            "subjectId is longer than 128 bytes",
		"collection=c&subjectId=S&bodyPart=" + longDicomText: "bodyPart is longer than 64 bytes",
		"collection=c&subjectId=S&modality=" + longDicomText: "modality is longer than 16 bytes",
	} {
		_, err := decodeAndCheck(decodeDicomTimeline, "/?"+query, "")
		wantDicomRefusal(t, query, err, want)
	}
}

func TestDicomImageRequest(t *testing.T) {
	q, err := decodeAndCheck(decodeDicomImage, "/?collection=c&key=k", "")
	if err != nil || q.Index != 0 || q.Center != nil || q.Width != nil || q.MaxSize != 1024 {
		t.Errorf("defaults: %+v, %v", q, err)
	}
	q, err = decodeAndCheck(decodeDicomImage, "/?collection=c&key=k&index=3999&center=-600&width=1500.5&maxSize=2048", "")
	if err != nil || q.Index != 3999 || *q.Center != -600 || *q.Width != 1500.5 || q.MaxSize != 2048 {
		t.Errorf("%+v, %v", q, err)
	}
	const size, window = "maxSize must be 16 to 2048", "center and width must be finite"
	for query, want := range map[string]string{
		"key=k":                             "missing collection",
		"collection=c":                      "missing key",
		"collection=c&key=" + longDicomText: "key is longer than 512 bytes",
	} {
		_, err := decodeAndCheck(decodeDicomImage, "/?"+query, "")
		wantDicomRefusal(t, query, err, want)
	}
	for query, want := range map[string]string{
		"index=-1": "index must be 0 to 3999", "index=4000": "index must be 0 to 3999", "index=a": "index must be an integer",
		"maxSize=15": size, "maxSize=2049": size, "maxSize=1e3": "maxSize must be an integer",
		"center=40": "given together", "width=40": "given together",
		"center=NaN&width=400": window, "center=0&width=Inf": window, "center=1e9&width=400": window, "center=0&width=0": window,
		"center=x&width=y": "center must be a number", "center=1&width=y": "width must be a number",
	} {
		_, err := decodeAndCheck(decodeDicomImage, "/?collection=c&key=k&"+query, "")
		wantDicomRefusal(t, query, err, want)
	}
}

func TestDicomSurfaceRequest(t *testing.T) {
	q, err := decodeAndCheck(decodeDicomSurface, "/?collection=c&key=k&huMin=300&huMax=3071", "")
	if err != nil || *q.HuMin != 300 || *q.HuMax != 3071 || q.MaxTriangles != mesh.DefaultMaxTriangles || q.Box != (mesh.Box{}) {
		t.Errorf("defaults: %+v, %v", q, err)
	}
	q, err = decodeAndCheck(decodeDicomSurface, "/?collection=c&key=k&huMin=-200&huMax=-200&maxTriangles=5000&box=1,2,3,4,5,%206", "")
	box := mesh.Box{Slices: mesh.Range{Start: 1, End: 2}, Rows: mesh.Range{Start: 3, End: 4}, Cols: mesh.Range{Start: 5, End: 6}}
	if err != nil || q.MaxTriangles != 5000 || q.Box != box {
		t.Errorf("%+v, %v", q, err)
	}
	const order, triangles, six = "huMin must not exceed huMax", "maxTriangles must be 1000 to 1000000", "box must be six integers"
	for query, want := range map[string]string{
		"huMin=1": "huMin and huMax are required", "huMin=2&huMax=1": order, "huMin=-32769&huMax=1": order, "huMin=1&huMax=32768": order,
		"huMin=1&huMax=2&maxTriangles=999": triangles, "huMin=1&huMax=2&maxTriangles=1000001": triangles,
		"huMin=1&huMax=2&box=1,2,3": six, "huMin=1&huMax=2&box=1,2,3,4,5,x": six,
		"huMin=1&huMax=2&box=0,4001,0,1,0,1":  "box slices must satisfy 0 <= start < end <= 4000",
		"huMin=1&huMax=2&box=0,1,5,5,0,1":     "box rows must satisfy",
		"huMin=1&huMax=2&box=0,1,0,1,0,65536": "box columns must satisfy",
	} {
		_, err := decodeAndCheck(decodeDicomSurface, "/?collection=c&key=k&"+query, "")
		wantDicomRefusal(t, query, err, want)
	}
	_, err = decodeAndCheck(decodeDicomSurface, "/?collection=c", "")
	wantDicomRefusal(t, "no key", err, "missing key")
}

func TestDicomMeasureRequest(t *testing.T) {
	q, err := decodeAndCheck(decodeDicomMeasure, "/", `{"collection":"c","key":"k","slices":{"start":2,"end":9},
		"box":{"rows":{"start":0,"end":512},"columns":{"start":1,"end":65535}},"intervals":[{"min":-20,"max":100}]}`)
	if err != nil || *q.Slices != (dicomRange{2, 9}) || *q.Box.Columns != (dicomRange{1, 65535}) || len(q.Intervals) != 1 {
		t.Errorf("%+v, %v", q, err)
	}
	if q, err = decodeAndCheck(decodeDicomMeasure, "/", `{"collection":"c","key":"k"}`); err != nil || q.Slices != nil || q.Box != nil || q.Intervals != nil {
		t.Errorf("only a key: %+v, %v", q, err)
	}
	many, _ := json.Marshal(make([]imgcompare.Interval, 33))
	for body, want := range map[string]string{
		`{`:                `not valid JSON`,
		`{"key":"k"}`:      "missing collection",
		`{"collection":1}`: "not valid JSON",
		`{"collection":"c","key":"k","slices":{"start":0,"end":4001}}`:                   "slices must satisfy 0 <= start < end <= 4000",
		`{"collection":"c","key":"k","slices":{"start":-1,"end":1}}`:                     "slices must satisfy",
		`{"collection":"c","key":"k","box":{"rows":{"start":4,"end":4}}}`:                "box.rows must satisfy",
		`{"collection":"c","key":"k","box":{"columns":{"start":0,"end":65536}}}`:         "box.columns must satisfy",
		`{"collection":"c","key":"k","intervals":[{"min":0,"max":1},{"min":5,"max":5}]}`: "intervals[1] must have a min below its max",
		`{"collection":"c","key":"k","intervals":` + string(many) + `}`:                  "at most 32 intervals",
	} {
		_, err := decodeAndCheck(decodeDicomMeasure, "/", body)
		wantDicomRefusal(t, body, err, want)
	}
}

func TestDicomCompareRequest(t *testing.T) {
	const subject = `"collection":"c","subjectId":"S1","bodyPart":"PART-A","modality":"CT"`
	q, err := decodeAndCheck(decodeDicomCompare, "/", `{`+subject+`,"baseline":"2025-01-10","intervals":[{"min":-20,"max":100}]}`)
	if err != nil || *q.MinChangePercent != 20 || q.Baseline != "2025-01-10" {
		t.Errorf("by subject: %+v, %v", q, err)
	}
	q, err = decodeAndCheck(decodeDicomCompare, "/", `{"collection":"c","series":["a","b"],"minChangePercent":7.5,
		"regions":[{"key":"a","slices":{"start":0,"end":5},"box":{"rows":{"start":0,"end":5}}},{"key":"b"}]}`)
	if err != nil || *q.MinChangePercent != 7.5 || len(q.Regions) != 2 || q.Regions[0].Slices.End != 5 {
		t.Errorf("by series: %+v, %v", q, err)
	}
	const percent = "minChangePercent must be above 0"
	for body, want := range map[string]string{
		`{}`:                                  "missing collection",
		`{"collection":"c"}`:                  "missing subjectId",
		`{"collection":"c","subjectId":"S1"}`: "missing bodyPart",
		`{"collection":"c","subjectId":"S1","bodyPart":"P"}`:                                  "missing modality",
		`{` + subject + `,"series":["a","b"]}`:                                                "give either series, or subjectId",
		`{"collection":"c","series":["a"]}`:                                                   "series must list 2 to 64 keys",
		`{"collection":"c","series":["a","a"]}`:                                               "series[1] repeats an earlier key",
		`{"collection":"c","series":["a",""]}`:                                                "series[1]: missing key",
		`{` + subject + `,"minChangePercent":0}`:                                              percent,
		`{` + subject + `,"minChangePercent":10001}`:                                          percent,
		`{` + subject + `,"baseline":"` + longDicomText + `"}`:                                "baseline is longer than 512 bytes",
		`{` + subject + `,"intervals":[{"min":1,"max":0}]}`:                                   "intervals[0]",
		`{` + subject + `,"regions":[{"key":"a","slices":{"start":1,"end":1}}]}`:              "regions.slices must satisfy",
		`{` + subject + `,"regions":[{"key":"a","box":{"rows":{"start":1,"end":1}}}]}`:        "regions.box.rows must satisfy",
		`{` + subject + `,"regions":[{"key":"a"},{"key":"a"}]}`:                               "regions[1] repeats an earlier key",
		`{` + subject + `,"regions":[` + strings.Repeat(`{"key":"a"},`, 64) + `{"key":"a"}]}`: "at most 64 regions",
	} {
		_, err := decodeAndCheck(decodeDicomCompare, "/", body)
		wantDicomRefusal(t, body, err, want)
	}
}

// A refusal names parameters and never repeats what was sent, which may be a
// UID or a subject.
func TestDicomRefusalsDoNotRepeatTheInput(t *testing.T) {
	secret := "1.2.826.0.1." + longDicomText
	values := url.Values{"collection": {secret}, "key": {secret}, "huMin": {secret}, "index": {secret}, "center": {secret}, "box": {secret}}
	_, imageErr := decodeAndCheck(decodeDicomImage, "/?"+values.Encode(), "")
	_, surfaceErr := decodeAndCheck(decodeDicomSurface, "/?"+values.Encode(), "")
	_, compareErr := decodeAndCheck(decodeDicomCompare, "/", `{"collection":"c","series":["`+secret+`","b"]}`)
	for _, err := range []error{imageErr, surfaceErr, compareErr} {
		if err == nil || strings.Contains(err.Error(), "1.2.826") {
			t.Errorf("refusal: %v", err)
		}
	}
}
