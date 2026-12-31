package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/imgcompare"
)

// The end-to-end step of the masks: one structure grown on three dates, then
// measured, drawn, meshed and compared inside its masks.

// e2eBall is a study with a ball of 150 HU in the middle of the block.
type e2eBall struct {
	e2eStudy
	radius int // in voxels
}

// e2eBalls belong to the subject of the other studies; the third has grown.
var e2eBalls = []e2eBall{
	{e2eStudy{21, "2025-07-10", 0}, 3}, {e2eStudy{22, "2025-08-10", 0}, 3}, {e2eStudy{23, "2025-09-10", 0}, 5},
}

// holds reports whether a voxel is in the ball around slice 8, row 16, column 16.
func (b e2eBall) holds(slice, row, col int) bool {
	return (slice-8)*(slice-8)+(row-16)*(row-16)+(col-16)*(col-16) <= b.radius*b.radius
}

// files are the slices of the study; count is the voxels of the ball.
func (b e2eBall) files() (files [][]byte, count int64) {
	for slice := range e2eSlices {
		var pixels []byte
		for row := range e2eSide {
			for col := range e2eSide {
				hu := 40
				if b.holds(slice, row, col) {
					hu = 150
					count++
				}
				pixels = binary.LittleEndian.AppendUint16(pixels, uint16(hu+1024)) // #nosec G115 -- 1064 or 1174
			}
		}
		files = append(files, b.file(slice, dicomElement{0x7FE0, 0x0010, "OW", string(pixels)}))
	}
	return files, count
}

// e2eMasks runs in the collection "more", so that the other steps see their
// own studies only.
func e2eMasks(t *testing.T, e *e2eEnv, subject string) {
	voxels := make([]int64, len(e2eBalls))
	masks := make([]string, len(e2eBalls))
	for i, b := range e2eBalls {
		var files [][]byte
		files, voxels[i] = b.files()
		e.imported("more", files...)
		request := map[string]any{"collection": "more", "key": b.key(), "label": "Ball", "huMin": 100, "huMax": 200,
			"seeds": []any{map[string]any{"slice": 8, "row": 16, "column": 16}}}
		if i == 0 {
			body, _ := json.Marshal(request)
			e.want(http.StatusCreated, http.MethodPost, "/v1/dicom/segment", string(body), nil)
		} else if res := e.tool("clinician", "dicom_segment", request); res.IsError {
			t.Fatalf("segment: %+v", res)
		}
		var line dicomTimelineResponse
		e.want(http.StatusOK, http.MethodGet, "/v1/dicom/timeline?collection=more&subjectId="+subject, "", &line)
		masks[i] = line.Studies[i].Series[0].Masks[0].Key
	}

	grown := e2eBalls[2]
	var measured, byTool dicomMeasureResponse
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/measure", fmt.Sprintf(`{"collection":"more","key":%q,"mask":%q}`, grown.key(), masks[2]), &measured)
	res := e.tool("clinician", "dicom_measure", map[string]any{"collection": "more", "key": grown.key(), "mask": masks[2]})
	if err := json.Unmarshal([]byte(res.Content[0].Text), &byTool); err != nil {
		t.Fatal(err)
	}
	for _, m := range []dicomMeasureResponse{measured, byTool} {
		if m.Voxels != voxels[2] || m.Mask == nil || m.Mask.VoxelCount != voxels[2] || m.Statistics.Min != 150 || m.Statistics.Max != 150 {
			t.Errorf("measure: %+v, mask %+v", m, m.Mask)
		}
	}

	image := "/v1/dicom/image?collection=more&index=8&key=" + grown.key()
	plain := e.want(http.StatusOK, http.MethodGet, image, "", nil)
	drawn := e.want(http.StatusOK, http.MethodGet, image+"&mask="+masks[2], "", nil)
	if drawn.header.Get("X-Dicom-Mask") != dicomMaskOutline || slices.Equal(drawn.body, plain.body) || e2ePNG(t, drawn.body).GrayAt(21, 16).Y != 255 {
		t.Errorf("no outline: %v", drawn.header)
	}
	res = e.tool("clinician", "dicom_image", map[string]any{"collection": "more", "key": grown.key(), "index": 8, "mask": masks[2]})
	if data, err := base64.StdEncoding.DecodeString(res.Content[len(res.Content)-1].Data); err != nil || !slices.Equal(data, drawn.body) {
		t.Errorf("the tool draws another image: %v", err)
	}

	glb := e2eReadGLB(t, e.want(http.StatusOK, http.MethodGet, "/v1/dicom/surface?collection=more&key="+grown.key()+"&mask="+masks[2], "", nil).body)
	if report := glb.Asset.Extras.Report; report.Voxels != int(voxels[2]) || report.Open {
		t.Errorf("surface: %+v", report)
	}

	var compared, compareTool imgcompare.Result
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/compare", fmt.Sprintf(`{"collection":"more","subjectId":%q,"bodyPart":"CHEST","modality":"CT","label":"Ball"}`, subject), &compared)
	res = e.tool("clinician", "dicom_compare", map[string]any{"collection": "more", "subjectId": subject, "bodyPart": "CHEST", "modality": "CT", "label": "Ball"})
	if err := json.Unmarshal([]byte(res.Content[0].Text), &compareTool); err != nil {
		t.Fatalf("%v: %+v", err, res)
	}
	for _, c := range []imgcompare.Result{compared, compareTool} {
		e2eGrownBall(t, c, float64(voxels[2])*e2eVoxelMm3)
	}
}

// e2eGrownBall requires the volume of the third date, and no other date, to be
// up for review.
func e2eGrownBall(t *testing.T, got imgcompare.Result, volume float64) {
	t.Helper()
	found := false
	for _, c := range got.Summary.Candidates {
		if c.SeriesKey != e2eBalls[2].key() {
			t.Errorf("candidate %+v", c)
		}
		found = found || c.Measure == "volumeMm3" && math.Abs(c.Value-volume) < 1e-6
	}
	if !found {
		t.Errorf("the change is no candidate: %+v", got.Summary)
	}
}
