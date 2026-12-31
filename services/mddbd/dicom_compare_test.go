package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"

	"gopkg.in/yaml.v3"
)

const (
	cmpFraction = "fraction:-20..100"
	cmpVolume   = "volumeMm3:-20..100"
)

func TestDicomCompareOnePoint(t *testing.T) {
	s := dicomTestServer(t)
	key := cmpHistory(t, s, 20)[0]
	r := cmpResult(t, s, "")
	m := cmpMeasure(t, r, 0, cmpFraction)
	if len(r.Points) != 1 || !r.Points[0].Baseline || r.Points[0].SeriesKey != key || *m.Value != 0.2 || m.Basis != imgcompare.BasisNone || m.ReviewCandidate {
		t.Errorf("%+v", r)
	}
	// 4 slices of 20 voxels of 0.5 × 0.5 × 2 mm.
	if v := cmpMeasure(t, r, 0, cmpVolume); *v.Value != 40 || v.Kind != imgcompare.KindVolume {
		t.Errorf("volume: %+v", v)
	}
	if !cmpHasCaveat(r, dicomCaveatReference) || cmpHasCaveat(r, dicomCaveatPicked) || cmpHasCaveat(r, "not aligned") == false {
		t.Errorf("caveats: %q", r.Summary.Caveats)
	}
}

// With 2 to 4 dates the change since the previous date decides.
func TestDicomCompareThreshold(t *testing.T) {
	s := dicomTestServer(t)
	cmpHistory(t, s, 20, 21, 30, 29)
	r := cmpResult(t, s, "")
	m := cmpMeasure(t, r, 2, cmpFraction)
	if !m.ReviewCandidate || m.Basis != imgcompare.BasisThreshold || m.Threshold.LimitPercent != 20 ||
		m.Previous.StudyDate != "2025-02-10" || m.FromBaseline.StudyDate != "2025-01-10" || *m.FromBaseline.Percent != 50 ||
		m.FromBaseline.Difference != 0.1 || !strings.Contains(m.Statement, "history is too short") {
		t.Errorf("%+v", m)
	}
	if cmpMeasure(t, r, 1, cmpFraction).ReviewCandidate || cmpMeasure(t, r, 3, cmpFraction).ReviewCandidate || !cmpHasCaveat(r, "history is too short") {
		t.Errorf("%+v", r.Summary)
	}
	r = cmpResult(t, s, `,"minChangePercent":60,"intervals":[{"min":100,"max":300}]`)
	if len(r.Summary.Candidates) != 0 || len(r.Points[0].Measures) != 2 || r.Summary.Rules.MinChangePercent != 60 {
		t.Errorf("own interval and limit: %+v", r)
	}
	r = cmpResult(t, s, `,"baseline":"2025-03-10"`)
	if r.Summary.Baseline.StudyDate != "2025-03-10" || !r.Points[2].Baseline {
		t.Errorf("baseline by date: %+v", r.Summary)
	}
}

// From five dates on, the band of the others decides.
func TestDicomCompareHistory(t *testing.T) {
	s := dicomTestServer(t)
	cmpHistory(t, s, 20, 21, 20, 21, 20, 23)
	r := cmpResult(t, s, "")
	m := cmpMeasure(t, r, 5, cmpFraction)
	if !m.ReviewCandidate || m.Basis != imgcompare.BasisHistory || m.Band.Points != 5 || m.Threshold != nil {
		t.Errorf("%+v", m)
	}
	if cmpMeasure(t, r, 1, cmpFraction).ReviewCandidate {
		t.Errorf("%+v", r.Points[1])
	}
}

func TestDicomCompareLeavesOut(t *testing.T) {
	for code, c := range map[string]cmpSeries{
		"calibration": {meta: map[string][]string{dicomMetaCalibrated: {"false"}}},
		"sliceGaps":   {meta: map[string][]string{dicomMetaGeometryIssues: {volume.IssueSliceGap}}},
		"modality":    {meta: map[string][]string{dicomMetaModality: {"MR"}}},
		"bodyPart":    {meta: map[string][]string{dicomMetaBodyPart: {"PART-B"}}},
	} {
		s := dicomTestServer(t)
		keys := cmpHistory(t, s, 20, 20)
		c.study, c.series, c.date, c.soft = 3, 1, "2025-03-10", 60
		keys = append(keys, cmpStoredSeries(t, s, c))
		r := cmpResult(t, s, `{"collection":"docs","series":["`+strings.Join(keys, `","`)+`"]}`)
		if len(r.Summary.LeftOut) != 1 || r.Summary.LeftOut[0].Reasons[0].Code != code || r.Points[2].Status != imgcompare.StatusLeftOut || len(r.Summary.Candidates) != 0 {
			t.Errorf("%s: %+v", code, r.Summary)
		}
	}
}

// The slices that are stored decide about a gap, not only the metadata.
func TestDicomCompareSeesAGapInTheManifest(t *testing.T) {
	s := dicomTestServer(t)
	cmpHistory(t, s, 20)
	cmpStoredSeries(t, s, cmpSeries{study: 2, series: 1, date: "2025-02-10", soft: 60, header: func(m *volume.Manifest) {
		m.GeometryIssues = []string{"tiltGap"}
	}})
	if r := cmpResult(t, s, ""); len(r.Summary.LeftOut) != 1 || r.Summary.LeftOut[0].Reasons[0].Code != "sliceGaps" {
		t.Errorf("%+v", r.Summary)
	}
}

func TestDicomCompareWithholdsCandidates(t *testing.T) {
	for code, meta := range map[string]map[string][]string{
		"kernel":         {dicomMetaKernel: {"K70"}},
		"contrast":       {dicomMetaContrast: {"yes"}},
		"sliceThickness": {dicomMetaSliceThickness: {"2.6"}},
		"pixelSpacing":   {dicomMetaPixelSpacing: {`0.5\0.7`}},
		"coverage":       {dicomMetaCoverageMm: {"9"}},
		"orientation":    {dicomMetaOrientation: {`0.99\0.141\0\-0.141\0.99\0`}},
	} {
		s := dicomTestServer(t)
		cmpHistory(t, s, 20)
		cmpStoredSeries(t, s, cmpSeries{study: 2, series: 1, date: "2025-02-10", soft: 60, meta: meta})
		r := cmpResult(t, s, "")
		m := cmpMeasure(t, r, 1, cmpFraction)
		if m.ReviewCandidate || len(m.SuppressedBy) != 1 || m.SuppressedBy[0] != code || *m.Value != 0.6 || r.Summary.FlagSuppressed != 1 {
			t.Errorf("%s: %+v", code, m)
		}
	}
}

// A projection X-ray is listed without numbers, and needs no stored pixels.
func TestDicomCompareXRay(t *testing.T) {
	s := dicomTestServer(t)
	for n, kernel := range []string{"A", "B"} {
		cmpStoredSeries(t, s, cmpSeries{study: n + 1, series: 1, date: fmt.Sprintf("2025-0%d-10", n+1), noPixels: true,
			meta: map[string][]string{dicomMetaModality: {"DX"}, dicomMetaKernel: {kernel}, dicomMetaHasPixels: {"false"}}})
	}
	const xray = `{"collection":"docs","subjectId":"S1","bodyPart":"PART-A","modality":"DX"`
	r := cmpResult(t, s, xray+`}`)
	if r.Summary.ValuesCompared || len(r.Summary.Candidates) != 0 || r.Points[1].Status != imgcompare.StatusTechnicalOnly ||
		len(r.Points[1].Measures) != 0 || r.Points[1].Comparability[0].Code != "calibration" || !cmpHasCaveat(r, "Projection X-ray") {
		t.Errorf("%+v", r)
	}
	if cmpHasCaveat(r, dicomCaveatReference) {
		t.Error("explains a fraction that is not there")
	}
	body := cmpCall(t, s, http.StatusBadRequest, xray+`,"regions":[{"key":"dicom/1.1/2.1.1"}]}`)
	if !strings.Contains(body, "regions[0]: the values of this series are not calibrated") {
		t.Error(body)
	}
}

// From several series of a study the one that matches the baseline is taken.
func TestDicomComparePicksOneSeriesPerStudy(t *testing.T) {
	s := dicomTestServer(t)
	kernel := func(k string) map[string][]string { return map[string][]string{dicomMetaKernel: {k}} }
	// The first study has a gap, so the second gives the baseline: its series
	// with the most slices.
	cmpStoredSeries(t, s, cmpSeries{study: 1, series: 1, date: "2025-01-10", meta: map[string][]string{dicomMetaGeometryIssues: {"sliceGap"}}})
	cmpStoredSeries(t, s, cmpSeries{study: 2, series: 1, date: "2025-02-10", soft: 10, slices: 4, meta: kernel("K70")})
	baseline := cmpStoredSeries(t, s, cmpSeries{study: 2, series: 2, date: "2025-02-10", soft: 20, slices: 5})
	cmpStoredSeries(t, s, cmpSeries{study: 3, series: 1, date: "2025-03-10", soft: 10, slices: 9, meta: kernel("K70")})
	matching := cmpStoredSeries(t, s, cmpSeries{study: 3, series: 2, date: "2025-03-10", soft: 21, slices: 5})
	r := cmpResult(t, s, "")
	if cmpKeys(r) != "dicom/1.1/2.1.1 "+baseline+" "+matching || r.Summary.Baseline.SeriesKey != baseline || !cmpHasCaveat(r, dicomCaveatPicked) {
		t.Errorf("%s, baseline %+v, %q", cmpKeys(r), r.Summary.Baseline, r.Summary.Caveats)
	}
	// A series the request names is taken, and the others follow it.
	r = cmpResult(t, s, `,"baseline":"dicom/1.2/2.2.1","regions":[{"key":"dicom/1.3/2.3.2"}]`)
	if cmpKeys(r) != "dicom/1.1/2.1.1 dicom/1.2/2.2.1 dicom/1.3/2.3.2" || r.Summary.Baseline.SeriesKey != "dicom/1.2/2.2.1" {
		t.Errorf("named: %s %+v", cmpKeys(r), r.Summary.Baseline)
	}
	body := cmpCall(t, s, http.StatusBadRequest, `{`+cmpSubject+`,"baseline":"dicom/1.2/2.2.1","regions":[{"key":"dicom/1.2/2.2.2"}]}`)
	if !strings.Contains(body, "regions[0] names none of the compared series") {
		t.Error(body)
	}
}

func TestDicomCompareSkipsUnfinishedStudies(t *testing.T) {
	s := dicomTestServer(t)
	partial := map[string][]string{dicomMetaImportState: {dicomImportPartial}}
	unfinished := cmpStoredSeries(t, s, cmpSeries{study: 8, series: 1, date: "2025-08-10", meta: partial, noPixels: true})
	if body := cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`}`); !strings.Contains(body, "no matching series has a finished import") {
		t.Error(body)
	}
	cmpHistory(t, s, 20, 20)
	r := cmpResult(t, s, "")
	if len(r.Points) != 2 || !cmpHasCaveat(r, "1 of the matching studies is not listed") {
		t.Errorf("%+v", r.Summary)
	}
	cmpStoredSeries(t, s, cmpSeries{study: 9, series: 1, date: "2025-09-10", noPixels: true, meta: map[string][]string{dicomMetaHasPixels: {"false"}}})
	if r = cmpResult(t, s, ""); !cmpHasCaveat(r, "2 of the matching studies are not listed") {
		t.Errorf("%q", r.Summary.Caveats)
	}
	if body := cmpCall(t, s, http.StatusConflict, `{`+cmpSubject+`,"baseline":"`+unfinished+`"}`); !strings.Contains(body, "import of this series is not finished") {
		t.Error(body)
	}
}

// Studies without a usable date cannot be the baseline.
func TestDicomCompareUndatedStudies(t *testing.T) {
	s := dicomTestServer(t)
	cmpStoredSeries(t, s, cmpSeries{study: 1, series: 1, date: "", soft: 20})
	if r := cmpResult(t, s, ""); len(r.Points) != 0 || r.Summary.LeftOut[0].Reasons[0].Code != imgcompare.ReasonInvalidDate || r.Summary.Baseline != nil {
		t.Errorf("%+v", r)
	}
	cmpStoredSeries(t, s, cmpSeries{study: 2, series: 1, date: "2025-02-10", soft: 20, meta: map[string][]string{dicomMetaCalibrated: {"false"}}})
	r := cmpResult(t, s, "")
	if len(r.Points) != 1 || r.Summary.Baseline.StudyDate != "2025-02-10" || cmpHasCaveat(r, "requested baseline") {
		t.Errorf("%+v", r.Summary)
	}
}

func TestDicomCompareRefuses(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	other := cmpStoredSeries(t, s, cmpSeries{study: 3, series: 1, date: "2025-03-10", meta: map[string][]string{dicomMetaSubjectID: {"S2"}}})
	partial := cmpStoredSeries(t, s, cmpSeries{study: 4, series: 1, date: "2025-04-10", noPixels: true, meta: map[string][]string{
		dicomMetaSubjectID: {"S4"}, dicomMetaImportState: {dicomImportPartial}}})
	bare := cmpStoredSeries(t, s, cmpSeries{study: 5, series: 1, date: "2025-05-10", noPixels: true, meta: map[string][]string{
		dicomMetaSubjectID: {"S5"}, dicomMetaHasPixels: {"false"}}})
	lost := cmpStoredSeries(t, s, cmpSeries{study: 6, series: 1, date: "2025-06-10", noPixels: true})
	addTestDoc(t, s, cmpCollection, "note", dicomDocumentLang, "not a series", nil)
	two := func(a, b, more string) string {
		return fmt.Sprintf(`{"collection":"docs","series":[%q,%q]%s}`, a, b, more)
	}
	region := func(more string) string {
		return two(keys[0], keys[1], `,"regions":[{"key":"`+keys[1]+`",`+more+`}]`)
	}
	for _, c := range []struct {
		status     int
		body, want string
	}{
		{404, two(keys[0], "dicom/9/9", ""), "series[1]: no such series"},
		{404, two("note", keys[0], ""), "series[0]: no such series"},
		{404, `{"collection":"docs","subjectId":"S9","bodyPart":"PART-A","modality":"CT"}`, "no series matches"},
		{404, `{"collection":"docs","subjectId":"S1","bodyPart":"PART-Z","modality":"CT"}`, "no series matches"},
		{409, two(partial, keys[0], ""), "series[0]: the import of this series is not finished"},
		{409, two(bare, keys[0], ""), "series[0]: the pixels of this series are not stored"},
		{409, two(keys[0], lost, ""), "series[1]: the pixels of this series are not stored"},
		{400, two(keys[0], other, ""), "series[1] belongs to another subject"},
		{400, two(keys[0], keys[1], `,"baseline":"2024-01-01"`), "baseline names none"},
		{400, two(keys[0], keys[1], `,"baseline":"`+other+`"`), "baseline names none"},
		{400, `{` + cmpSubject + `,"baseline":"2024-01-01"}`, "baseline names none"},
		{400, region(`"slices":{"start":0,"end":5}`), "regions[0]: slices must satisfy 0"},
		{400, region(`"box":{"rows":{"start":0,"end":11}}`), "regions[0]: box.rows must satisfy"},
		{400, region(`"box":{"columns":{"start":0,"end":11}}`), "regions[0]: box.columns must satisfy"},
	} {
		if body := cmpCall(t, s, c.status, c.body); !strings.Contains(body, c.want) || strings.Contains(body, "dicom/1.") {
			t.Errorf("%s: %s, want %q", c.body, body, c.want)
		}
	}
}

func TestDicomCompareTooManyStudies(t *testing.T) {
	s := dicomTestServer(t)
	for n := range dicomMaxComparedSeries + 1 {
		cmpStoredSeries(t, s, cmpSeries{study: n, series: 1, date: "2025-01-10", noPixels: true})
	}
	if body := cmpCall(t, s, http.StatusBadRequest, `{`+cmpSubject+`}`); !strings.Contains(body, "65 studies match and at most 64 are compared") {
		t.Error(body)
	}
}

func TestDicomCompareRegions(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	// The first two rows hold the 20 voxels of 40 HU.
	r := cmpResult(t, s, `,"regions":[{"key":"`+keys[1]+`","slices":{"start":1,"end":3},"box":{"rows":{"start":1,"end":5},"columns":{"start":0,"end":5}}}]`)
	if m := cmpMeasure(t, r, 1, cmpFraction); *m.Value != 0.25 || m.SuppressedBy[0] != imgcompare.CheckCoverage {
		t.Errorf("%+v", m)
	}
	if m := cmpMeasure(t, r, 1, cmpVolume); *m.Value != 5 {
		t.Errorf("%+v", m)
	}
	if !cmpHasCaveat(r, "Of 1 of the 2 series only the requested region was measured") {
		t.Errorf("%q", r.Summary.Caveats)
	}
}

// Errors of the storage reach the caller as they are and are answered as 500.
func TestDicomCompareStorageErrors(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 20)
	bySubject := &dicomCompareRequest{Collection: "docs", SubjectID: "S1", BodyPart: "PART-A", Modality: "CT"}
	byKeys := &dicomCompareRequest{Collection: "docs", Series: keys}
	for _, q := range []*dicomCompareRequest{bySubject, byKeys} {
		if err := q.validate(); err != nil {
			t.Fatal(err)
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.dicomCompare(cancelled, byKeys); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	cmpBreakDoc(t, s, keys[0], dicomDocumentLang)
	if _, err := s.dicomCompare(context.Background(), bySubject); err == nil || dicomErrorDetail(err) != nil {
		t.Errorf("by subject: %v", err)
	}
	if _, err := s.dicomCompare(context.Background(), byKeys); !errors.Is(err, errDicomComparedRead) {
		t.Errorf("by keys: %v", err)
	}
}

// The answer, the tool's output schema and docs/openapi.yaml name the kinds of
// measure alike.
func TestDicomCompareKindsAgree(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas struct {
				Measure struct {
					Properties struct {
						Kind struct {
							Enum []string `yaml:"enum"`
						} `yaml:"kind"`
					} `yaml:"properties"`
				} `yaml:"DicomMeasureResult"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	kinds := []string{imgcompare.KindFraction, imgcompare.KindVolume, imgcompare.KindScalar}
	if got := spec.Components.Schemas.Measure.Properties.Kind.Enum; !slices.Equal(got, kinds) {
		t.Errorf("openapi.yaml: %v, want %v", got, kinds)
	}
	schema := mcpToolOutputSchemas["dicom_compare"]
	for _, name := range []string{"points", "measures"} {
		schema = schema["properties"].(map[string]any)[name].(map[string]any)["items"].(map[string]any)
	}
	if got := schema["properties"].(map[string]any)["kind"].(map[string]any)["enum"]; !slices.Equal(got.([]string), kinds) {
		t.Errorf("output schema: %v, want %v", got, kinds)
	}
	s := dicomTestServer(t)
	cmpHistory(t, s, 20)
	for _, m := range cmpResult(t, s, "").Points[0].Measures {
		if !slices.Contains(kinds, m.Kind) || !strings.HasPrefix(m.Measure, m.Kind+":") {
			t.Errorf("answer: %s of kind %s", m.Measure, m.Kind)
		}
	}
}
