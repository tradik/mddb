package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/mesh"
	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/review"
)

// The left kidney of the phantom with a hollow of fat, in which a stone can
// lie, scanned with small voxels.

var (
	revHollow = phantom.Ellipsoid{Centre: [3]float64{54, -20, -72}, Radius: [3]float64{18, 9, 22}}
	revFirst  = "2025-01-10"
	revSecond = "2025-07-10"
)

func revBall(x, y, z, r float64) phantom.Ellipsoid {
	return phantom.Ellipsoid{Centre: [3]float64{x, y, z}, Radius: [3]float64{r, r, r}}
}

// revStore stores the kidney of a date with dense shapes in it, and its mask as
// an extraction makes it. The body lies elsewhere by moved.
func revStore(t *testing.T, s *Server, key, date string, b *phantom.Body, hollow float64, moved [3]float64, dense ...phantom.Ellipsoid) string {
	t.Helper()
	return revStoreOf(t, s, key, date, b, hollow, 900, moved, dense...)
}

// revScans are the bodies scanned so far. Many tests store the same ones, and
// drawing them takes longer than most of what is tested.
var revScans = map[string]*phantom.Scan{}

// revStoreOf does it for shapes of a density.
func revStoreOf(t *testing.T, s *Server, key, date string, b *phantom.Body, hollow, hu float64, moved [3]float64, dense ...phantom.Ellipsoid) string {
	t.Helper()
	b.Low, b.High = -140, 0
	drawn := fmt.Sprintf("%+v %v %v %v", *b, hollow, hu, dense)
	b.Extra = func(x, y, z float64) (float64, bool) {
		for _, d := range dense {
			if d.Holds(x, y, z) {
				return hu, true
			}
		}
		return hollow, revHollow.Holds(x, y, z)
	}
	scan := revScans[drawn]
	if scan == nil {
		scan = b.Scan(phantom.Supine, 1.25, 1.5, 110)
		revScans[drawn] = scan
	}
	c := phaScan(scan)
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = date, "S1", "dicom/"+date
	for i := range c.slices {
		for a := range 3 {
			c.slices[i].ImagePosition[a] += moved[a]
		}
	}
	c.store(t, s, "docs", key)
	kidney := phantom.Organs[phantom.LeftKidney]
	n := &dicomNewMask{label: "Left kidney", slug: "left-kidney", method: dicomMaskImported}
	err := s.readDicomSeries(t.Context(), "docs", key, func(d *dicomSeries) error {
		n.mask = mskOf(t, dicomDims(d.manifest), func(slice, row, column int) bool {
			x, y, z := scan.Origin[0]+float64(column)*1.25, scan.Origin[1]+float64(row)*1.25, scan.Origin[2]+float64(slice)*1.5
			if _, other := b.Extra(x, y, z); other {
				return false
			}
			return kidney.Holds(x, y, z)
		})
		return d.measureMask(t.Context(), n)
	})
	if err != nil {
		t.Fatal(err)
	}
	mask, _, err := s.storeDicomMask(t.Context(), "docs", key, n)
	if err != nil {
		t.Fatal(err)
	}
	return mask
}

func revAsk(t *testing.T, s *Server, key, mask, more string) *dicomReviewAnswer {
	t.Helper()
	return mskDecode[*dicomReviewAnswer](t, mskCall(t, s, "/v1/dicom/review", "application/json",
		`{"collection":"docs","key":"`+key+`","mask":"`+mask+`"`+more+`}`), http.StatusOK)
}

func revFocusBody(key, mask string, f *dicomDenseFocus, more string) string {
	return `{"collection":"docs","key":"` + key + `","focus":{"mask":"` + mask + `","centre":` + revJSON(f.Centre) + `}` + more + `}`
}

func revJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func revExtract(t *testing.T, s *Server, key, mask string, f *dicomDenseFocus, more string) *dicomMaskAnswer {
	t.Helper()
	return mskDecode[*dicomMaskAnswer](t, mskCall(t, s, "/v1/dicom/segment", "application/json", revFocusBody(key, mask, f, more)), http.StatusCreated)
}

// A stone of 4 mm grows to 6 mm and moves by 4 mm while the patient lies
// elsewhere: the review follows it, and as masks of their own the two are
// measured, shown and compared.
func TestDicomDenseFocusOverTwoDates(t *testing.T) {
	s := dicomTestServer(t)
	first := revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 2))
	second := revStore(t, s, regLater, revSecond, phantom.Plain(), -90, regMove, revBall(60, -20, -68, 3), revBall(82, -20, -40, 3))

	a := revAsk(t, s, serKey, first, "")
	if len(a.DenseFoci) != 1 || a.Organ != phantom.LeftKidney || a.ContrastLimitsDenseFoci || a.Disclaimer != dicomReviewDisclaimer {
		t.Fatalf("%+v", a)
	}
	f := &a.DenseFoci[0]
	if f.Suggestion != review.SuggestStone || f.Position.Region != review.RegionCollectingSystem || math.Abs(f.MaxDiameterMm-4) > 2 ||
		math.Abs(f.VolumeMm3-33) > 20 || f.MaskKey != "" || f.ReferenceMm != nil {
		t.Errorf("%+v", f)
	}
	if len(a.FocusHistory) != 2 {
		t.Fatalf("%+v", a.FocusHistory)
	}
	h := a.FocusHistory[0].Dates
	if len(h) != 2 || h[0].State != review.StatePresent || h[1].State != review.StatePresent || h[1].Focus.VolumeMm3 <= h[0].Focus.VolumeMm3 ||
		math.Abs(*h[1].DisplacementMm-4) > 1.5 {
		t.Errorf("the stone: %+v", h)
	}
	if c := h[1].Change; math.Abs(*h[1].DisplacementMm-4) > h[1].Uncertainty["displacementMm"].PlusMinus || c.FromDate != revFirst ||
		math.Abs(c.MaxDiameterDifferenceMm-2) > c.Uncertainty["maxDiameterDifferenceMm"].PlusMinus || len(c.Beyond) != 3 {
		t.Errorf("the change: %+v %+v", h[1], c)
	}
	if h[0].Classification != dicomClassDetected || h[0].Place.FromDate != revFirst || h[0].Place.RadiusMm != 5 || h[1].Place.PeakHu < 300 {
		t.Errorf("the places: %+v %+v", h[0].Place, h[1].Place)
	}
	if h := a.FocusHistory[1].Dates; h[0].State != review.StateAbsent || h[1].State != review.StatePresent {
		t.Errorf("the new one: %+v", h)
	}

	one := revExtract(t, s, serKey, first, f, "")
	if one.Label != "Left kidney focus 1" || one.Method != dicomMaskOfFocus || one.VoxelCount != int64(f.Voxels) || *one.VolumeMm3 > 60 ||
		one.Focus.ParentMask != first || one.Focus.Suggestion != f.Suggestion || !slices.Equal(one.SizeMm, f.SizeMm[:]) {
		t.Errorf("%+v %+v", one, one.Focus)
	}
	b := revAsk(t, s, regLater, second, `,"reference":"`+first+`"`)
	if len(b.DenseFoci) != 2 || b.Registration.Status != register.StatusRegistered || register.Distance(*b.DenseFoci[0].ReferenceMm, f.CentreMm) > 6 {
		t.Fatalf("%+v", b)
	}
	// The labels follow the place: the stone keeps its own, the new focus gets
	// the next.
	labels := map[string]string{}
	for i := range b.DenseFoci {
		m := revExtract(t, s, regLater, second, &b.DenseFoci[i], "")
		labels[b.DenseFoci[i].Position.Region] = m.Label
	}
	if labels[review.RegionCollectingSystem] != one.Label || labels[review.RegionParenchyma] != "Left kidney focus 2" {
		t.Errorf("%v", labels)
	}
	if again := revExtract(t, s, serKey, first, f, ""); again.Key != one.Key {
		t.Errorf("stored twice: %s", again.Key)
	}
	if again := revAsk(t, s, serKey, first, ""); again.DenseFoci[0].MaskKey != one.Key {
		t.Errorf("%+v", again.DenseFoci)
	}
	for _, m := range timRead(t, s) {
		if m.Key == one.Key && (m.Focus == nil || *m.Focus != *one.Focus || !slices.Equal(m.SizeMm, one.SizeMm)) {
			t.Errorf("in the timeline %+v", m)
		}
	}
	revCompare(t, s, one)
}

// revCompare compares the stone of the two dates and shows it.
func revCompare(t *testing.T, s *Server, one *dicomMaskAnswer) {
	t.Helper()
	ask := `{"collection":"docs","series":["` + serKey + `","` + regLater + `"],"label":"` + one.Label + `"}`
	points := mskDecode[*imgcompare.Result](t, mskCall(t, s, "/v1/dicom/compare", "application/json", ask), http.StatusOK).Points
	if len(points) != 2 || points[0].Focus == nil || points[1].Focus == nil || points[1].Outline != nil {
		t.Fatalf("%+v", points)
	}
	was, is := points[0].Focus, points[1].Focus
	if was.DisplacementMm != nil || is.MaxDiameterMm <= was.MaxDiameterMm || math.Abs(*is.DisplacementMm-4) > 1.5 ||
		points[1].Registration.Status != register.StatusRegistered {
		t.Errorf("%+v %+v", was, is)
	}
	later := strings.Replace(one.Key, serKey, regLater, 1)
	for _, path := range []string{
		"/v1/dicom/surface?collection=docs&key=" + serKey + "&mask=" + one.Key,
		"/v1/dicom/surface?collection=docs&key=" + regLater + "&mask=" + later + "&reference=" + one.Key,
	} {
		_, meta, err := mesh.ReadGLB(regGet(s, path).Body)
		if err != nil {
			t.Fatal(err)
		}
		if v := meta.Report.MeshVolumeMm3; v < 10 || v > 160 {
			t.Errorf("%s encloses %g mm³", path, v)
		}
	}
	count, _, _, report := regHeaders(t, regGet(s, "/v1/dicom/region?collection=docs&key="+regLater+"&mask="+later+"&reference="+one.Key+"&spacing=0.5"))
	if count[0] < 60 || report.Status != register.StatusRegistered {
		t.Errorf("%v %+v", count, report)
	}
	// By hand: a click on the stone, with a range of high values.
	grown := mskDecode[*dicomMaskAnswer](t, mskCall(t, s, "/v1/dicom/segment", "application/json",
		`{"collection":"docs","key":"`+serKey+`","label":"by hand","seeds":[`+revJSON(revSeed(t, s, one))+`],"huMin":400,"huMax":3000}`), http.StatusCreated)
	if math.Abs(*grown.VolumeMm3-*one.VolumeMm3) > 15 || len(grown.SizeMm) != 3 {
		t.Errorf("by hand %g mm³, extracted %g", *grown.VolumeMm3, *one.VolumeMm3)
	}
	// Without the mask of the organ the place is not known any more.
	if err := s.deleteDocumentInternal("docs", one.Focus.ParentMask, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	if rec := regGet(s, "/v1/dicom/region?collection=docs&key="+regLater+"&mask="+later+"&reference="+one.Key); rec.Code != http.StatusConflict {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// revSeed is a voxel of a mask.
func revSeed(t *testing.T, s *Server, m *dicomMaskAnswer) dicomSeed {
	t.Helper()
	mask, err := s.loadDicomMask(t.Context(), "docs", m.Key)
	if err != nil {
		t.Fatal(err)
	}
	at := (m.Bounds.Slices.Start + m.Bounds.Slices.End) / 2
	run := mask.Mask.Slice(at)[0]
	return dicomSeed{at, run.Row, run.Start}
}

func TestDicomReviewWithContrastAgent(t *testing.T) {
	s := dicomTestServer(t)
	mask := revStore(t, s, serKey, revFirst, phantom.Plain(), 500, [3]float64{})
	a := revAsk(t, s, serKey, mask, "")
	if !a.ContrastLimitsDenseFoci || a.ContrastReason != review.ContrastFilled || len(a.DenseFoci) != 0 {
		t.Errorf("%+v", a)
	}
	body := revFocusBody(serKey, mask, &dicomDenseFocus{}, "")
	if rec := mskCall(t, s, "/v1/dicom/segment", "application/json", body); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"reason":"contrast"`) {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestDicomFocusRefusals(t *testing.T) {
	s := dicomTestServer(t)
	mask := revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 3))
	f := &revAsk(t, s, serKey, mask, "").DenseFoci[0]
	good := revFocusBody(serKey, mask, f, "")
	for name, c := range map[string]struct {
		body string
		code int
		want string
	}{
		"nothing there":    {revFocusBody(serKey, mask, &dicomDenseFocus{}, ""), http.StatusConflict, `"reason":"notFound"`},
		"with an organ":    {revFocusBody(serKey, mask, f, `,"organ":"liver"`), http.StatusBadRequest, "leave out"},
		"with a range":     {revFocusBody(serKey, mask, f, `,"huMin":1`), http.StatusBadRequest, "leave out"},
		"no mask":          {revFocusBody(serKey, "", f, ""), http.StatusBadRequest, "missing focus.mask"},
		"no centre":        {strings.Replace(good, `"centre"`, `"center"`, 1), http.StatusBadRequest, "missing focus.centre"},
		"unknown organ":    {strings.Replace(good, `"centre"`, `"organ":"heart","centre"`, 1), http.StatusBadRequest, "organ must be"},
		"another organ":    {strings.Replace(good, `"centre"`, `"organ":"other","centre"`, 1), http.StatusBadRequest, "focus.organ"},
		"too many voxels":  {strings.Replace(good, `"centre"`, `"denseMinVoxels":20000,"centre"`, 1), http.StatusBadRequest, "denseMinVoxels"},
		"no such mask":     {revFocusBody(serKey, mask+"x", f, ""), http.StatusNotFound, "mask"},
		"an unusable name": {revFocusBody(serKey, mask, f, `,"label":"好"`), http.StatusBadRequest, "no key"},
	} {
		if rec := mskCall(t, s, "/v1/dicom/segment", "application/json", c.body); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if m := revExtract(t, s, serKey, mask, f, `,"label":"Stone","name":"mine"`); m.Label != "Stone" || !strings.HasSuffix(m.Key, "/masks/mine") {
		t.Errorf("%+v", m)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	req := &dicomSegmentRequest{Collection: "docs", Key: serKey, Focus: &dicomFocusRequest{Mask: mask, Centre: &f.Centre}}
	if err := req.validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.dicomSegment(stopped, req); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestDicomReviewRequest(t *testing.T) {
	for more, want := range map[string]string{
		`{}`: "missing collection", `{"collection":"c","key":"k"}`: "missing mask",
		`{"collection":"c","key":"k","mask":"m","organ":"heart"}`:                  "organ must be",
		`{"collection":"c","key":"k","mask":"m","minZ":0.5}`:                       "minZ must be 1 to 20",
		`{"collection":"c","key":"k","mask":"m","denseMinHu":9}`:                   "denseMinHu must be",
		`{"collection":"c","key":"k","mask":"m","denseMinVoxels":0}`:               "denseMinVoxels must be",
		`{"collection":"c","key":"k","mask":"m","organ":"other","minZ":4}`:         "",
		`{"collection":"c","key":"k","mask":"m","minVolumeMl":2,"denseMinHu":200}`: "",
	} {
		q := &dicomReviewRequest{}
		if err := json.Unmarshal([]byte(more), q); err != nil {
			t.Fatal(err)
		}
		if err := q.validate(); want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", more, err)
		}
	}
	for organ, c := range map[string]struct {
		mask dicomMaskInfo
		want review.Kind
	}{
		"":            {dicomMaskInfo{Label: "left KIDNEY"}, review.Kidney},
		"other":       {dicomMaskInfo{Label: "Left kidney"}, review.Other},
		"gallbladder": {dicomMaskInfo{Label: "x"}, review.Gallbladder},
		"rightKidney": {dicomMaskInfo{Organ: "liver"}, review.Kidney},
	} {
		if got := dicomReviewKind(dicomOrganOf(organ, &c.mask)); got != c.want {
			t.Errorf("%q: %v", organ, got)
		}
	}
	if dicomOrganOf("", &dicomMaskInfo{Label: "Tumour"}) != "" || dicomOrganOf("", &dicomMaskInfo{Organ: "liver"}) != "liver" {
		t.Error("organs")
	}
}

func TestDicomReviewStops(t *testing.T) {
	s, first, _ := regServer(t)
	q := &dicomReviewRequest{Collection: "docs", Key: serKey, Mask: first}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	long := dicomSegmentDeadline
	dicomSegmentDeadline = time.Nanosecond
	_, err := s.dicomReview(t.Context(), q)
	dicomSegmentDeadline = long
	if !errors.Is(err, errDicomReviewTooLong) {
		t.Errorf("%v", err)
	}
	q.Mask += "x"
	if _, err := s.dicomReview(t.Context(), q); !errors.Is(err, errDicomNoMask) {
		t.Errorf("%v", err)
	}
}
