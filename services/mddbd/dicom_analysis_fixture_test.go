package main

import (
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mddb/internal/volume"
)

// A drawn trunk with a spine, an aorta, fat and muscle as a stored CT series,
// for the tests of the analyses. Places are in the axes of the patient, in mm.

const (
	trunkBefore = "dicom/71/1"
	trunkAfter  = "dicom/72/1"
	trunkPlain  = "dicom/74/1" // later, without contrast agent
	trunkBare   = "dicom/73/1" // of S8, with no level that has a name
	trunkLevel  = 37.0         // from one vertebra to the next: 28 mm of bone and 9 mm of disc
)

// trunkAnalyses are those the drawn trunk is made for.
var trunkAnalyses = []string{dicomAnalysisSpine, dicomAnalysisAorta, dicomAnalysisBody}

// drawnTrunk says what differs between the drawn scans.
type drawnTrunk struct {
	// fat is the thickness of the fat under the skin.
	fat float64
	// bulge is mm added to the radius of the aorta near L3.
	bulge float64
	// calcium: there is some in the wall of the aorta.
	calcium bool
	// flat: L2 is lower in front, and its disc holds gas.
	flat bool
	// plain is a scan without contrast agent.
	plain bool
	// bare leaves out the ribs and the sacrum, so that no level has a name.
	bare bool
}

// trunkNames are the vertebrae from the feet to the head; S1 lies at z = 0.
var trunkNames = []string{"S1", "L5", "L4", "L3", "L2", "L1", "T12", "T11", "T10"}

func (d *drawnTrunk) value(x, y, z float64) float64 {
	wide, deep := 95+d.fat, 70+d.fat
	if math.Hypot(x/wide, y/deep) > 1 {
		return -1000
	}
	if hu, ok := d.bone(x, y, z); ok {
		return hu
	}
	if hu, ok := d.vessel(x, y, z); ok {
		return hu
	}
	r := math.Hypot(x/95, y/70)
	switch {
	case r > 1:
		return -100
	case r > 0.87 || y > 40 || math.Hypot((math.Abs(x)-42)/16, (y-22)/15) < 1:
		return 50
	case z > 6*trunkLevel && math.Abs(x) > 30 && !d.bare:
		return -850
	}
	return -100
}

// bone is the value in the vertebral column and the ribs.
func (d *drawnTrunk) bone(x, y, z float64) (float64, bool) {
	level := int(math.Round(z / trunkLevel))
	level = max(0, min(level, len(trunkNames)-1))
	h, v := z-float64(level)*trunkLevel, 20-y // up, and to the front
	name := trunkNames[level]
	r := math.Hypot(x/23, v/17)
	top := 14.0
	if d.flat && name == "L2" {
		top -= 10 * min(1, max(0, v/34+0.5))
	}
	switch {
	case r <= 1 && h >= -14 && h <= top:
		if min((1-r)*17, h+14, top-h) < 2 {
			return 550, true
		}
		return 170, true
	case name == "S1" && !d.bare && math.Abs(x) < 62 && math.Abs(v) < 15 && h > -40 && h < 12:
		return 260, true
	case r <= 1:
		if d.flat && name == "L2" && h < 0 && math.Hypot(x, v) < 8 && h > -17 {
			return -900, true
		}
		return 90, true
	}
	back := v + 17 + 8.5 // from the middle of the canal
	switch {
	case math.Abs(back) < 8.5 && math.Abs(x) < 11:
		return 25, true
	case math.Abs(h) < 10 && v < 0 && math.Hypot(x/16, back/13.5) < 1, math.Abs(h) < 10 && math.Abs(x) < 4 && back < 0 && back > -36:
		return 500, true
	}
	if t := (math.Abs(x) - 20) / 55; name[0] == 'T' && !d.bare && t >= 0 && t <= 1 && math.Hypot(v+22+10*math.Sin(math.Pi*t), h-6+22*t) < 5 {
		return 450, true
	}
	return 0, false
}

// vessel is the value in the aorta and its branches: blood with contrast agent.
func (d *drawnTrunk) vessel(x, y, z float64) (float64, bool) {
	wall := func(r, outer float64) (float64, bool) {
		switch {
		case r > outer:
			return 0, false
		case d.calcium && r > outer-3 && x > 8 && z > 150 && z < 160:
			return 900, true
		case r > outer-1.5:
			return 50, true
		}
		if d.plain {
			return 45, true
		}
		return 320, true
	}
	if split := 55.0; z < split {
		return wall(math.Hypot((math.Abs(x-8)-5.5-0.45*(split-z))*0.91, y+13), 7)
	}
	off := (z - 3*trunkLevel) / 18
	return wall(math.Hypot(x-8, y+13-d.bulge), 11+d.bulge*math.Exp(-off*off))
}

// series is the scan with voxels of 2 mm in slices of 3 mm.
func (d drawnTrunk) series() *serSeries {
	const slices, low, inPlane, step = 111, -20.0, 2.0, 3.0
	columns, rows := int((2*(95+d.fat)+20)/inPlane), int((2*(70+d.fat)+20)/inPlane)
	left, front := -float64(columns-1)*inPlane/2, -float64(rows-1)*inPlane/2
	c := serCT()
	c.header = volumeHeader(rows, columns)
	c.header.Geometry = &volume.Geometry{RowDirection: volume.Vector{1}, ColDirection: volume.Vector{0, 1}, SliceNormal: volume.Vector{0, 0, 1}}
	c.header.PixelSpacing = &volume.PixelSpacing{Row: inPlane, Col: inPlane, Anatomical: true}
	c.slices = nil
	for i := range slices {
		c.slices = append(c.slices, volume.Slice{
			SopHash: volume.SopHash("trunk", i), ImagePosition: volume.Vector{left, front, low + float64(i)*step}, RescaleSlope: 1, RescaleIntercept: -1024,
		})
	}
	noise := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: noise of a test picture
	c.value = func(slice, row, column int) uint16 {
		sum := 0.0
		for _, part := range [3]float64{-1, 0, 1} { // a slice shows the mean over its thickness
			sum += d.value(left+float64(column)*inPlane, front+float64(row)*inPlane, low+float64(slice)*step+part)
		}
		return uint16(max(0, math.Round(sum/3+8*noise.NormFloat64())+1024)) // #nosec G115 -- CT values
	}
	c.meta[dicomMetaSliceThickness] = "3"
	return c
}

// store stores the scan as a series of docs.
func (d drawnTrunk) store(t *testing.T, s *Server, key, date, subject string) {
	t.Helper()
	c := d.series()
	c.meta[dicomMetaSubjectID], c.meta[dicomMetaStudyDate] = subject, date
	c.meta[dicomMetaPosition], c.meta[dicomMetaContrast] = "HFS", "yes"
	if d.plain {
		c.meta[dicomMetaPosition], c.meta[dicomMetaContrast] = "HFP", "no"
	}
	c.meta[metaParent] = key[:strings.LastIndex(key, "/")]
	c.store(t, s, "docs", key)
}

// trunkStudy stores the study of a series with weight and height.
func trunkStudy(t *testing.T, s *Server, key, date, subject, weight string) {
	t.Helper()
	m := dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {subject}, dicomMetaStudyDate: {date}, dicomMetaModality: {"CT"}}
	m.set(dicomMetaPatientWeight, weight)
	m.set(dicomMetaPatientHeight, "1.8")
	addTestDoc(t, s, "docs", key[:strings.LastIndex(key, "/")], dicomDocumentLang, "a study", m)
}

// trunkScans stores two dates of one subject.
func trunkScans(t *testing.T, s *Server) {
	t.Helper()
	drawnTrunk{fat: 15}.store(t, s, trunkBefore, "2024-01-10", "S7")
	trunkStudy(t, s, trunkBefore, "2024-01-10", "S7", "80")
	drawnTrunk{fat: 25, bulge: 8, calcium: true, flat: true}.store(t, s, trunkAfter, "2025-01-09", "S7")
	trunkStudy(t, s, trunkAfter, "2025-01-09", "S7", "92.5")
	t.Cleanup(func() { dicomAnalyses.forget("") })
}

// trunkServer has them.
func trunkServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	trunkScans(t, s)
	return s
}

func anaCall(t *testing.T, s *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return mskCall(t, s, "/v1/dicom/"+path, "application/json", `{"collection":"docs",`+body+`}`)
}

func anaAsk[T any](t *testing.T, s *Server, path, body string) *T {
	t.Helper()
	return mskDecode[*T](t, anaCall(t, s, path, body), http.StatusOK)
}

// anaRefused checks the status and the reason of a refusal.
func anaRefused(t *testing.T, rec *httptest.ResponseRecorder, status int, reason string) map[string]any {
	t.Helper()
	body := mskDecode[map[string]any](t, rec, status)
	if text, _ := body["error"].(string); text == "" || reason != "" && (body["reason"] != reason || body["message"] != body["error"]) {
		t.Errorf("want the reason %s: %v", reason, body)
	}
	return body
}
