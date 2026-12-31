package main

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
)

// mskSphere is a CT of 20 slices of 40×40 voxels with a sphere of 40 HU,
// radius 6 voxels around (10, 20, 20), in a volume of another value.
func mskSphere(around int) (*serSeries, int64) {
	inside := func(slice, row, col int) bool {
		return (slice-10)*(slice-10)+(row-20)*(row-20)+(col-20)*(col-20) <= 36
	}
	c := serCT()
	header := volumeHeader(40, 40)
	header.PixelSpacing = c.header.PixelSpacing
	c.header = header
	positions := make([]float64, 20)
	for i := range positions {
		positions[i] = 2 * float64(i)
	}
	c.place(positions...)
	c.value = func(slice, row, col int) uint16 {
		if inside(slice, row, col) {
			return uint16(1024 + 40 + (row+col)%2) // #nosec G115 -- small
		}
		return uint16(1024 + around) // #nosec G115 -- small
	}
	voxels := int64(0)
	for i := range 20 * 40 * 40 {
		if inside(i/1600, i/40%40, i%40) {
			voxels++
		}
	}
	return c, voxels
}

const mskSphereSeed = `"seeds":[{"slice":10,"row":20,"column":20}]`

// A sphere comes back with its exact number of voxels and its volume.
func TestDicomSegmentFindsASphere(t *testing.T) {
	s := dicomTestServer(t)
	c, voxels := mskSphere(serAir)
	c.meta[dicomMetaSubjectID] = "S1"
	c.store(t, s, "docs", serKey)
	m := mskSegment(t, s, `"label":"Kula","huMin":0,"huMax":100,`+mskSphereSeed)
	if m.VoxelCount != voxels || !mskNear(m.VolumeMm3, float64(voxels)*0.5) || m.MinHu != 40 || m.MaxHu != 41 || m.MeanHu <= 40 || m.MeanHu >= 41 || m.SdHu <= 0 {
		t.Errorf("%d voxels expected: %+v", voxels, m)
	}
	span := dicomRange{14, 27}
	if m.Bounds != (dicomIndexBox{dicomRange{4, 17}, span, span}) {
		t.Errorf("bounds %+v", m.Bounds)
	}
	if m.Collection != "docs" || m.Key != serKey+"/masks/kula" || m.SeriesKey != serKey || m.StudyDate != "2025-01-10" || m.Label != "Kula" ||
		m.Method != "regionGrow" || m.ReviewStatus != "candidate" || len(m.Caveats) != 2 || !strings.Contains(m.Caveats[1], "candidate for review") {
		t.Errorf("%+v", m)
	}
	if r := m.Report; r == nil || r.Min != 0 || r.Max != 100 || r.Voxels != voxels || r.BorderVoxels != 0 {
		t.Errorf("report %+v", r)
	}
	stored, err := s.loadDicomMask(t.Context(), "docs", m.Key)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Mask.Count() != voxels || *stored.Grown != (dicomMaskGrowth{0, 100, 0}) || !mskNear(stored.VolumeMm3, *m.VolumeMm3) {
		t.Errorf("stored: %+v", stored.dicomMaskInfo)
	}

	// By tolerance, with a name of its own; the same name replaces the mask.
	again := mskSegment(t, s, `"label":"Other","name":"kula","tolerance":10,"openingRadius":1,"maxVoxels":5000,"slices":{"start":2,"end":19},"box":{"rows":{"start":5,"end":35}},`+mskSphereSeed)
	if again.Key != m.Key || again.Label != "Other" || again.Report.Max > 51 || again.VoxelCount > voxels || again.VoxelCount < voxels*8/10 {
		t.Errorf("by tolerance: %+v %+v", again, again.Report)
	}
	if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 1 || masks[0].Label != "Other" || masks[0].VoxelCount != again.VoxelCount {
		t.Errorf("replaced: %+v %v", masks, err)
	}
}

// A region that leaks to the border is refused with the numbers a caller needs
// to do better.
func TestDicomSegmentRefusesALeak(t *testing.T) {
	s := dicomTestServer(t)
	c, _ := mskSphere(45)
	c.store(t, s, "docs", serKey)
	for more, limited := range map[string]bool{"": false, `"maxVoxels":100,`: true} {
		rec := mskCall(t, s, "/v1/dicom/segment", "application/json", `{"collection":"docs","key":"`+serKey+`","label":"x","huMin":0,"huMax":100,`+more+mskSphereSeed+`}`)
		got := mskDecode[struct {
			Error  string
			Report *segment.Report
		}](t, rec, http.StatusConflict)
		if !strings.Contains(got.Error, "not bounded") || !strings.Contains(got.Error, "openingRadius") || got.Report == nil || got.Report.Voxels < 100 || got.Report.LimitReached != limited {
			t.Errorf("%q: %+v %+v", more, got, got.Report)
		}
	}
	if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 0 {
		t.Errorf("a refused region was stored: %v %v", masks, err)
	}
}

func TestDicomSegmentLeavesPaddingOut(t *testing.T) {
	s := serServer(t)
	m := mskSegment(t, s, `"label":"Box","seeds":[{"slice":2,"row":5,"column":6}],"huMin":400,"huMax":3000`)
	if m.VoxelCount != mskBoxVoxels || !m.Report.PaddingExcluded || m.MaxHu != serDense {
		t.Errorf("%+v %+v", m, m.Report)
	}
	for i, c := range []struct {
		name    string
		padding *int
		known   bool
	}{{"none", nil, false}, {"no stored value", new(-5), false}, {"one", new(serPadding), true}} {
		series := serCT()
		series.header.PaddingValue = c.padding
		key := fmt.Sprint(serKey, i)
		series.store(t, s, "docs", key)
		d, err := s.openDicomSeries(t.Context(), "docs", key)
		if err != nil {
			t.Fatal(err)
		}
		if _, padding := d.maskReader(); (padding != nil) != c.known || c.known && *padding != serPadding-1024 {
			t.Errorf("%s: %v", c.name, padding)
		}
	}
}

func TestDicomSegmentRefusals(t *testing.T) {
	s := serServer(t)
	call := func(key, fields string) (int, string) {
		rec := mskCall(t, s, "/v1/dicom/segment", "application/json", `{"collection":"docs","key":"`+key+`",`+fields+`}`)
		return rec.Code, rec.Body.String()
	}
	const seed = `"seeds":[{"slice":2,"row":5,"column":6}]`
	const values = `"huMin":400,"huMax":600`
	seeds := `"seeds":[` + strings.TrimSuffix(strings.Repeat(`{"slice":2,"row":5,"column":6},`, dicomMaxSeeds+1), ",") + `]`
	for fields, want := range map[string]string{
		`"label":""` + "," + seed + "," + values:                                           "a mask needs a label",
		`"label":"腎",` + seed + "," + values:                                               "give a name",
		`"label":"x","name":"` + strings.Repeat("x", 65) + `",` + seed + "," + values:      "name",
		`"label":"x",` + values:                                                            "seeds must hold 1 to 16 voxels",
		`"label":"x",` + seeds + "," + values:                                              "seeds must hold 1 to 16 voxels",
		`"label":"x",` + seed:                                                              "either huMin and huMax, or tolerance",
		`"label":"x","tolerance":5,` + seed + "," + values:                                 "either huMin and huMax, or tolerance",
		`"label":"x","huMin":5,` + seed:                                                    "huMin and huMax go together",
		`"label":"x","huMin":5,"huMax":4,` + seed:                                          "huMin must not exceed huMax",
		`"label":"x","huMin":5,"huMax":40000,` + seed:                                      "huMin must not exceed huMax",
		`"label":"x","tolerance":0,` + seed:                                                "tolerance must be",
		`"label":"x","openingRadius":4,` + seed + "," + values:                             "openingRadius must be 0 to 3",
		`"label":"x","maxVoxels":-1,` + seed + "," + values:                                "maxVoxels must be",
		`"label":"x","slices":{"start":3,"end":3},` + seed + "," + values:                  "slices",
		`"label":"x","slices":{"start":3,"end":99},` + seed + "," + values:                 "slices",
		`"label":"x","box":{"rows":{"start":3,"end":1}},` + seed + "," + values:            "rows",
		`"label":"x","seeds":[{"slice":6,"row":0,"column":0}],` + values:                   "outside",
		`"label":"x","slices":{"start":3,"end":5},` + seed + "," + values:                  "outside",
		`"label":"x","seeds":[{"slice":0,"row":5,"column":5}],` + values:                   "outside the range",
		`"label":"x","seeds":[{"slice":1,"row":3,"column":4}],"openingRadius":3,` + values: "too large for the structure",
		`"label":"x","seeds":"middle",` + values:                                           "",
	} {
		if status, body := call(serKey, fields); status != http.StatusBadRequest || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s, want %q", fields, status, body, want)
		}
	}
	if status, body := call(serKey+"7", mskBox); status != http.StatusNotFound || !strings.Contains(body, "no such series") {
		t.Errorf("unknown series: %d %s", status, body)
	}
	plain := serXray()
	plain.store(t, s, "docs", serKey+"8")
	if status, body := call(serKey+"8", mskBox); status != http.StatusConflict || !strings.Contains(body, "not calibrated") {
		t.Errorf("an X-ray: %d %s", status, body)
	}
	// A series that fails while it is read is not the fault of the request.
	req := &dicomSegmentRequest{Seeds: []dicomSeed{{2, 5, 6}}, Tolerance: new(5)}
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	memory := &dicomMemory{}
	defer memory.release()
	if err := memory.reserve(t.Context(), 1<<20, errDicomSegmentTooLarge); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.grow(cancelled, req, memory); err == nil || dicomErrorDetail(err) != nil {
		t.Errorf("cancelled: %v", err)
	}
}

// Missing slices make the volume a lower bound; without a voxel size there is
// none.
func TestDicomSegmentVolume(t *testing.T) {
	s := dicomTestServer(t)
	gaps := serCT()
	gaps.place(0, 2, 4, 6, 10, 12)
	gaps.header.GeometryIssues = []string{"sliceGap"}
	gaps.store(t, s, "docs", serKey)
	if m := mskSegment(t, s, mskBox); !slices.Contains(m.Caveats, dicomCaveatGaps) == (m.VolumeMm3 != nil) {
		t.Errorf("gaps: %+v", m)
	}
	flat := serCT()
	flat.header.PixelSpacing = nil
	flat.store(t, s, "docs", serKey+"1")
	d, err := s.openDicomSeries(t.Context(), "docs", serKey+"1")
	if err != nil {
		t.Fatal(err)
	}
	n := &dicomNewMask{label: "x", slug: "x", method: dicomMaskImported,
		mask: mskOf(t, dicomDims(d.manifest), func(slice, _, _ int) bool { return slice == 2 })}
	if err := d.measureMask(t.Context(), n); err != nil || n.stats.VolumeMm3 != nil {
		t.Errorf("no pixel spacing: %+v %v", n.stats, err)
	}
	if m, err := s.storedDicomMask(t.Context(), "docs", serKey+"1", n); err != nil || m.VolumeMm3 != nil || m.Report != nil || len(m.Caveats) != 2 || m.Caveats[0] != dicomCaveatImported {
		t.Errorf("%+v %v", m, err)
	}
}

// Storing a mask takes the right to write, on both surfaces.
func TestDicomSegmentNeedsWrite(t *testing.T) {
	s := serServer(t)
	serCT().store(t, s, "secret", serKey)
	if _, err := s.AuthManager.CreateTenantUser("reader", "password-123", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthManager.SetPermission(&Permission{Username: "reader", Collection: "docs", Read: true}); err != nil {
		t.Fatal(err)
	}
	reader, alice := &JWTClaims{Username: "reader"}, &JWTClaims{Username: "alice"}
	segmentBody := `{"collection":"%s","key":"` + serKey + `",` + mskBox + `}`
	labels := mskLabels(func(slice, _, _ int) byte { return byte(slice & 1) }) // #nosec G115 -- a bit
	for _, c := range []struct {
		name       string
		user       *JWTClaims
		collection string
		status     int
	}{{"alice", alice, "docs", 201}, {"reader", reader, "docs", 403}, {"another collection", alice, "secret", 403}, {"no credentials", nil, "docs", 401}} {
		for path, body := range map[string]string{
			"/v1/dicom/segment": fmt.Sprintf(segmentBody, c.collection), "/v1/dicom/mask": mskForm(c.collection, serKey, `{"1":"odd"}`, labels),
		} {
			contentType := map[bool]string{true: mskFormType, false: "application/json"}[path == "/v1/dicom/mask"]
			rec := owuiCall(s, c.user, http.MethodPost, path, strings.NewReader(body), map[string]string{"Content-Type": contentType})
			if rec.Code != c.status {
				t.Errorf("%s, %s: %d %s", c.name, path, rec.Code, rec.Body.String())
			}
		}
	}
	args := map[string]any{}
	if err := json.Unmarshal([]byte(fmt.Sprintf(segmentBody, "docs")), &args); err != nil {
		t.Fatal(err)
	}
	if res := mcpCallAs(s, reader, "dicom_segment", args); !mcpDenied(res) {
		t.Errorf("the tool as a reader: %v", res)
	}
	if masks, _ := s.dicomMasksOf("secret", serKey); len(masks) != 0 {
		t.Error("a mask was stored in another collection")
	}
	s.Mode = ModeRead
	if rec := mskCall(t, s, "/v1/dicom/segment", "application/json", fmt.Sprintf(segmentBody, "docs")); rec.Code != http.StatusForbidden {
		t.Errorf("a read-only server: %d %s", rec.Code, rec.Body.String())
	}
}

// The tool gives the answer of the route, and a refusal with its report.
func TestDicomSegmentTool(t *testing.T) {
	s := serServer(t)
	alice := &JWTClaims{Username: "alice"}
	args := map[string]any{}
	if err := json.Unmarshal([]byte(`{"collection":"docs","key":"`+serKey+`",`+mskBox+`}`), &args); err != nil {
		t.Fatal(err)
	}
	res, _ := mcpCallAs(s, alice, "dicom_segment", args)["result"].(map[string]any)
	var got dicomMaskAnswer
	if err := json.Unmarshal([]byte(res["content"].([]map[string]any)[0]["text"].(string)), &got); err != nil || res["structuredContent"] == nil ||
		got.Key != serKey+"/masks/box" || got.VoxelCount != mskBoxVoxels {
		t.Errorf("%v %v", res, err)
	}
	args["huMin"], args["huMax"], args["seeds"] = -1100, -900, []any{map[string]any{"slice": 0, "row": 6, "column": 6}}
	res, _ = mcpCallAs(s, alice, "dicom_segment", args)["result"].(map[string]any)
	if got, _ := res["structuredContent"].(map[string]any); res["isError"] != true || got["status"] != http.StatusConflict || got["report"] == nil {
		t.Errorf("air: %v", res)
	}
	if hints := mcpDicomSegmentTool(); hints.Name != "dicom_segment" || !reflect.DeepEqual(hints.InputSchema["required"], []string{"collection", "key", "label", "seeds"}) {
		t.Errorf("%+v", hints.InputSchema["required"])
	}
}

// A server that serves the module without authentication takes masks, too.
func TestDicomMasksWithoutAuthentication(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureDicom)
	serCT().store(t, s, "docs", serKey)
	form := mskForm("docs", serKey, `{"1":"a"}`, mskHalves)
	call := func() int {
		return owuiCall(s, nil, http.MethodPost, "/v1/dicom/mask", strings.NewReader(form), map[string]string{"Content-Type": mskFormType}).Code
	}
	if status := call(); status != http.StatusForbidden {
		t.Errorf("not allowed by the operator: %d", status)
	}
	s.Dicom.AllowNoAuth = true
	if status := call(); status != http.StatusCreated {
		t.Errorf("allowed: %d", status)
	}
}
