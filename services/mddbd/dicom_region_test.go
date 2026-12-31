package main

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/locate"
	"mddb/internal/mesh"
	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/volume"
)

const regLater = "dicom/2.25.5/2.25.6"

// regMove is how the body lies on the later date.
var regMove = [3]float64{6, -4, 11}

// regServer has the liver of two dates, the later one of a body that lies
// elsewhere and has a dense spot in the liver.
func regServer(t *testing.T) (s *Server, first, later string) {
	t.Helper()
	s = dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	c := phaCT(phantom.Plain(), phantom.Supine)
	for i := range c.slices {
		for a := range 3 {
			c.slices[i].ImagePosition[a] += regMove[a]
		}
	}
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = "2025-07-10", "S1", "dicom/2025-07-10"
	c.store(t, s, "docs", regLater)
	return s, phaOrgan(t, s, serKey, locate.Liver).Key, phaOrgan(t, s, regLater, locate.Liver).Key
}

func regGet(s *Server, path string) *httptest.ResponseRecorder {
	return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, path, strings.NewReader(""), nil)
}

func regHeaders(t *testing.T, rec *httptest.ResponseRecorder) (count [3]int, origin [3]float64, moved [16]float64, report register.Report) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	for i, n := range strings.Split(rec.Header().Get("X-Dicom-Dimensions"), ",") {
		count[i], _ = strconv.Atoi(n)
	}
	for i, n := range strings.Split(rec.Header().Get("X-Dicom-Origin-Mm"), ",") {
		origin[i], _ = strconv.ParseFloat(n, 64)
	}
	for i, n := range strings.Split(rec.Header().Get("X-Dicom-Transform"), ",") {
		moved[i], _ = strconv.ParseFloat(n, 64)
	}
	if err := json.Unmarshal([]byte(rec.Header().Get("X-Dicom-Registration")), &report); err != nil {
		t.Fatal(err)
	}
	return count, origin, moved, report
}

func TestDicomRegionsOfTwoDatesLieOnEachOther(t *testing.T) {
	s, first, later := regServer(t)
	own := regGet(s, "/v1/dicom/region?collection=docs&key="+serKey+"&mask="+first+"&spacing=4")
	count, origin, moved, report := regHeaders(t, own)
	if report.Status != register.StatusIdentity || moved != register.Identity().Matrix() || own.Header().Get("X-Dicom-Spacing-Mm") != "4" ||
		own.Header().Get("Cache-Control") != "no-store" || own.Body.Len() != 2*count[0]*count[1]*count[2] {
		t.Errorf("%v %+v %v", moved, report, own.Header())
	}
	other := regGet(s, "/v1/dicom/region?collection=docs&key="+regLater+"&mask="+later+"&reference="+first+"&spacing=4")
	count2, origin2, moved, report := regHeaders(t, other)
	if count2 != count || origin2 != origin || report.Status != register.StatusRegistered {
		t.Fatalf("%v at %v, want %v at %v: %+v", count2, origin2, count, origin, report)
	}
	for a, want := range regMove {
		if got := moved[4*a+3] + moved[4*a]*-62 + moved[4*a+1]*-55 + moved[4*a+2]*15 - [3]float64{-62, -55, 15}[a]; math.Abs(got-want) > 2 {
			t.Errorf("the centre of the liver moved %.1f mm along axis %d, want %.1f", got, a, want)
		}
	}
	// Away from the edges the values of both are those of the same place.
	a, b := own.Body.Bytes(), other.Body.Bytes()
	near, inside := 0, 0
	for i := 0; i < len(a); i += 2 {
		v, w := int16(binary.LittleEndian.Uint16(a[i:])), int16(binary.LittleEndian.Uint16(b[i:])) // #nosec G115 -- the answer holds signed values
		if v > 20 && v < 100 {
			inside++
			if math.Abs(float64(v)-float64(w)) < 60 {
				near++
			}
		}
	}
	if inside < 1000 || float64(near) < 0.9*float64(inside) {
		t.Errorf("%d of %d values agree", near, inside)
	}
	bits := regGet(s, "/v1/dicom/region?collection=docs&key="+regLater+"&mask="+later+"&reference="+first+"&spacing=4&content=mask")
	ones := 0
	for _, bit := range bits.Body.Bytes() {
		ones += int(bit)
	}
	if ml := float64(ones) * 64 / 1000; bits.Body.Len() != len(a)/2 || math.Abs(ml/phantom.Organs[phantom.Liver].VolumeMl()-1) > 0.2 {
		t.Errorf("the mask has %.0f ml", ml)
	}
}

func TestDicomSurfaceInTheFrameOfAReference(t *testing.T) {
	s, first, later := regServer(t)
	centre := func(more string) ([3]float32, mesh.Meta) {
		rec := regGet(s, "/v1/dicom/surface?collection=docs&"+more)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		m, meta, err := mesh.ReadGLB(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if (rec.Header().Get("X-Dicom-Transform") != "") != strings.Contains(more, "reference") {
			t.Errorf("%s: %v", more, rec.Header())
		}
		var c [3]float32
		for a := range c {
			c[a] = (m.BoundsMin[a] + m.BoundsMax[a]) / 2
		}
		return c, meta
	}
	want, meta := centre("key=" + serKey + "&mask=" + first)
	if meta.ReferenceMaskKey != "" {
		t.Errorf("%+v", meta)
	}
	got, meta := centre("key=" + regLater + "&mask=" + later + "&reference=" + first)
	for a := range got {
		if math.Abs(float64(got[a]-want[a])) > 5 {
			t.Errorf("the surface lies at %v, the reference at %v", got, want)
		}
	}
	if meta.ReferenceMaskKey != first {
		t.Errorf("%+v", meta)
	}
}

func TestDicomCompareSaysWhereAnOrganChanged(t *testing.T) {
	s, _, _ := regServer(t)
	compare := func(second string) *imgcompare.Result {
		return mskDecode[*imgcompare.Result](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/dicom/compare",
			strings.NewReader(`{"collection":"docs","series":["`+serKey+`","`+second+`"],"label":"Liver"}`), nil), http.StatusOK)
	}
	r := compare(regLater)
	if p := r.Points[1]; p.Outline == nil || p.Outline.Dice < 0.9 || p.Registration.Status != register.StatusRegistered || r.Points[0].Outline != nil ||
		!cmpHasCaveat(*r, dicomCaveatOutlines) || cmpHasCaveat(*r, dicomCaveatMethods) {
		t.Errorf("%+v %v", p, r.Summary.Caveats)
	}
	// Masks of slices that do not lie across the patient keep their values.
	coronal := phaCT(phantom.Plain(), phantom.Lying{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}})
	coronal.meta[dicomMetaStudyDate], coronal.meta[dicomMetaSubjectID] = "2025-07-10", "S1"
	coronal.store(t, s, "docs", "dicom/c/c")
	s3StoreMask(t, s, "docs", "dicom/c/c", "Liver", func(slice, row, col int) bool { return slice < 20 && row > 20 && row < 40 && col > 20 && col < 40 })
	if r = compare("dicom/c/c"); r.Points[1].Outline != nil || !cmpHasCaveat(*r, "points[1] was not compared") {
		t.Errorf("%+v %v", r.Points[1], r.Summary.Caveats)
	}
}

func TestDicomRegionRefusals(t *testing.T) {
	s, first, later := regServer(t)
	base := "/v1/dicom/region?collection=docs&key=" + regLater + "&mask=" + later
	other := phaCT(phantom.Plain(), phantom.Supine)
	other.meta[dicomMetaSubjectID] = "S2"
	other.store(t, s, "docs", "dicom/7/8")
	foreign := phaOrgan(t, s, "dicom/7/8", locate.Spleen).Key
	uneven := phaCT(phantom.Plain(), phantom.Supine)
	uneven.header.GeometryIssues = []string{volume.IssueIrregularSpacing}
	uneven.slices[7].ImagePosition[2] += 4
	uneven.meta[dicomMetaSubjectID] = "S1"
	uneven.store(t, s, "docs", "dicom/9/9")
	crooked := s3StoreMask(t, s, "docs", "dicom/9/9", "Liver", func(slice, row, col int) bool { return slice < 20 && row > 20 && row < 40 && col > 20 && col < 40 })
	for path, status := range map[string]int{
		"/v1/dicom/region?collection=docs&key=" + regLater: http.StatusBadRequest,
		base + "&spacing=0.1":                              http.StatusBadRequest,
		base + "&spacing=x":                                http.StatusBadRequest,
		base + "&size=161":                                 http.StatusBadRequest,
		base + "&content=png":                              http.StatusBadRequest,
		base + "&reference=none":                           http.StatusNotFound,
		base + "&reference=" + foreign:                     http.StatusBadRequest,
		base + "&reference=" + crooked:                     http.StatusConflict,
		"/v1/dicom/region?collection=docs&key=dicom/9/9&mask=" + crooked:                            http.StatusConflict,
		"/v1/dicom/region?collection=docs&key=" + regLater + "&mask=" + first:                       http.StatusBadRequest,
		"/v1/dicom/surface?collection=docs&huMin=1&huMax=2&key=" + regLater + "&reference=" + first: http.StatusBadRequest,
		"/v1/dicom/surface?collection=docs&key=" + regLater + "&mask=" + later + "&reference=none":  http.StatusNotFound,
	} {
		if rec := regGet(s, path); rec.Code != status {
			t.Errorf("%s: %d %s, want %d", path, rec.Code, rec.Body.String(), status)
		}
	}
}

// The context ends at each look at it in turn, and the memory is given back.
func TestDicomRegionEndsWithItsContext(t *testing.T) {
	s, first, later := regServer(t)
	for _, content := range []string{dicomRegionHU, dicomRegionMask} {
		req := &dicomRegionRequest{Collection: "docs", Key: regLater, Mask: later, Reference: first, Spacing: new(4.0), Content: content}
		if err := req.validate(); err != nil {
			t.Fatal(err)
		}
		done := false
		for looks := 0; looks < 100_000 && !done; looks += int(sweepStep(1, int64(looks), 4)) {
			dicomFits.mu.Lock()
			dicomFits.kept = nil
			dicomFits.mu.Unlock()
			_, err := s.dicomRegion(&phaCountdown{t.Context(), looks}, req)
			if done = err == nil; err != nil && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
		if !done {
			t.Errorf("%s: never finished", content)
		}
	}
	// With the fit known, every slice of the reading and of the filling.
	req := &dicomRegionRequest{Collection: "docs", Key: regLater, Mask: later, Reference: first, Spacing: new(4.0), Content: dicomRegionHU}
	if err := req.validate(); err != nil {
		t.Fatal(err)
	}
	revSweep(t, 1, func(ctx context.Context) error { _, err := s.dicomRegion(ctx, req); return err })
	if !dicomMaskMemory.TryAcquire(dicomMaskMemoryBytes) {
		t.Fatal("memory was kept")
	}
	defer dicomMaskMemory.Release(dicomMaskMemoryBytes)
	wait := dicomSegmentWait
	dicomSegmentWait = 0
	defer func() { dicomSegmentWait = wait }()
	dicomFits.mu.Lock()
	dicomFits.kept = nil
	dicomFits.mu.Unlock()
	for _, reference := range []string{first, ""} {
		if rec := regGet(s, "/v1/dicom/region?collection=docs&key="+regLater+"&mask="+later+"&reference="+reference); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("without memory: %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestDicomFitCacheIsBounded(t *testing.T) {
	c := &dicomFitCache{}
	for i := range dicomMaxFits + 3 {
		c.keep(strconv.Itoa(i), dicomFit{})
		c.keep(strconv.Itoa(i), dicomFit{})
	}
	if _, ok := c.find("0"); ok || len(c.kept) != dicomMaxFits || len(c.order) != dicomMaxFits {
		t.Errorf("%d fits kept", len(c.kept))
	}
}

func TestPaddingIsShownAsAir(t *testing.T) {
	s := serServer(t)
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	values := make([]int16, serRows*serCols)
	if err := d.regionReader().ReadSlice(t.Context(), 0, values); err != nil || values[0] != register.Outside {
		t.Errorf("%d %v", values[0], err)
	}
	d.manifest.PaddingValue = nil
	if err := d.regionReader().ReadSlice(t.Context(), 0, values); err != nil || values[0] != serPadding-1024 {
		t.Errorf("%d %v", values[0], err)
	}
}
