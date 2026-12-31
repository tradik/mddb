package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/storage"
)

// The dicom module end to end: files go in through the upload, and every other
// part reads what the import stored, over HTTP and MCP with credentials. The
// steps are in order and share one server.

var (
	e2eXray     = e2eStudy{number: 6, date: "2025-06-10"}
	e2eLossless = e2eStudy{number: 7, date: "2025-07-10"}
)

func TestDicomEndToEnd(t *testing.T) {
	e := e2eStart(t)
	subject := e2eImport(t, e)
	for _, step := range []struct {
		name string
		run  func(*testing.T, *e2eEnv, string)
	}{
		{"search", e2eSearch}, {"timeline", e2eTimeline}, {"image", e2eImage}, {"measure", e2eMeasure},
		{"compare", e2eCompare}, {"compare without values", e2eCompareWithoutValues}, {"surface", e2eSurface},
		{"mcp", e2eMCP}, {"finding", e2eFinding}, {"masks", e2eMasks}, {"privacy", e2ePrivacy},
	} {
		t.Run(step.name, func(t *testing.T) {
			e.t = t
			step.run(t, e, subject)
		})
	}
	e.t = t
}

// e2eImport uploads every study and returns the subject they belong to.
func e2eImport(t *testing.T, e *e2eEnv) string {
	t.Helper()
	first, split := e2eHistory[0], e2eHistory[1]
	subject := e.imported("scans", first.files(0, e2eSlices)...).Studies[0].SubjectID
	if want := dicom.Pseudonym(e.s.Dicom.PseudonymKey, "\x00SECRET-4711"); subject != want {
		t.Fatalf("subject %q, want %q", subject, want)
	}
	// Two requests, the slices of one between those of the other.
	if a := e.imported("scans", append(split.files(0, 5), split.files(11, e2eSlices)...)...); a.Studies[0].Series[0].SliceCount != 10 {
		t.Errorf("the first part: %+v", a.Studies[0].Series[0])
	}
	if a := e.imported("scans", split.files(5, 11)...); a.Updated != 1 || a.Studies[0].Series[0].SliceCount != e2eSlices {
		t.Errorf("the second part: %+v", a.Studies[0].Series[0])
	}
	if a := e.imported("scans", e2eHistory[2].zip(t)); a.Skipped != 1 || a.Studies[0].Series[0].SliceCount != e2eSlices {
		t.Errorf("the ZIP: %+v", a)
	}
	for _, c := range e2eHistory[3:] {
		e.imported("scans", c.files(0, e2eSlices)...)
	}
	if a := e.imported("scans", e2eXray.radiograph()); !a.Studies[0].Series[0].HasPixels || a.Studies[0].SubjectID != subject {
		t.Errorf("the X-ray: %+v", a.Studies[0])
	}
	series := e.imported("scans", e2eLossless.lossless(0)).Studies[0].Series[0]
	if series.HasPixels || series.ImportState != dicomImportComplete || !strings.Contains(series.Reason, "transfer syntax") {
		t.Errorf("JPEG-LS: %+v", series)
	}
	return subject
}

// e2eSearch finds the studies with the ordinary search, sorted by date.
func e2eSearch(t *testing.T, e *e2eEnv, subject string) {
	for _, asc := range []bool{true, false} {
		var found []storage.Doc
		e.want(http.StatusOK, http.MethodPost, "/v1/search", fmt.Sprintf(
			`{"collection":"scans","filterMeta":{"kind":["dicomStudy"],"subjectId":[%q]},"sort":"meta.studyDate","asc":%t,"limit":50}`, subject, asc), &found)
		var got, want []string
		for _, doc := range found {
			got = append(got, doc.Key)
		}
		for _, c := range append(slices.Clone(e2eHistory), e2eXray, e2eLossless) {
			want = append(want, c.studyKey())
		}
		if !asc {
			slices.Reverse(want)
		}
		if !slices.Equal(got, want) {
			t.Errorf("asc=%t: %v, want %v", asc, got, want)
		}
	}
}

// e2eTimelineOf reads the subject's timeline.
func e2eTimelineOf(e *e2eEnv, subject string) dicomTimelineResponse {
	e.t.Helper()
	var line dicomTimelineResponse
	e.want(http.StatusOK, http.MethodGet, "/v1/dicom/timeline?collection=scans&subjectId="+url.QueryEscape(subject), "", &line)
	return line
}

func e2eTimeline(t *testing.T, e *e2eEnv, subject string) {
	line := e2eTimelineOf(e, subject)
	all := append(slices.Clone(e2eHistory), e2eXray, e2eLossless)
	if line.Total != len(all) || line.Truncated || len(line.Studies) != len(all) {
		t.Fatalf("%+v", line)
	}
	for i, c := range all {
		study := line.Studies[i]
		if study.StudyDate != c.date || study.Key != c.studyKey() || len(study.Series) != 1 {
			t.Fatalf("study %d: %+v", i, study)
		}
		series := study.Series[0]
		isHistory := i < len(e2eHistory)
		if series.Key != c.key() || series.ImportState != dicomImportComplete || series.HasPixels != (c != e2eLossless) || len(series.Findings) != 0 {
			t.Errorf("series %d: %+v", i, series)
		}
		if isHistory && (!series.Calibrated || series.SliceCount != e2eSlices || series.CoverageMm == nil || *series.CoverageMm != e2eSlices*e2eSliceMm ||
			len(series.GeometryIssues) != 0 || series.BurnedIn != "no") {
			t.Errorf("CT %d: %+v", i, series)
		}
		if c == e2eXray && (series.Calibrated || series.Modality != "DX" || series.BurnedIn != "yes" || series.PixelSpacing != nil) {
			t.Errorf("X-ray: %+v", series)
		}
	}
}

// e2eGray is a value drawn with a window, by the formula of the standard
// (PS3.3 C.11.2.1.2).
func e2eGray(value, center, width float64) float64 {
	return 255 * min(1, max(0, (value-(center-0.5))/(width-1)+0.5))
}

func e2eImage(t *testing.T, e *e2eEnv, _ string) {
	c := e2eHistory[2]
	const slice = 7
	for _, w := range []struct {
		query         string
		center, width float64
	}{{"", 40, 400}, {"&center=300&width=800", 300, 800}} {
		reply := e.want(http.StatusOK, http.MethodGet, fmt.Sprintf("/v1/dicom/image?collection=scans&key=%s&index=%d%s", c.key(), slice, w.query), "", nil)
		for name, want := range map[string]string{
			"Content-Type": "image/png", "Cache-Control": "no-store", "X-Dicom-Index": "7", "X-Dicom-Slice-Count": "16",
			"X-Dicom-Rows": "32", "X-Dicom-Columns": "32", "X-Dicom-Unit": "HU", "X-Dicom-Slice-Position-Mm": "10",
			"X-Dicom-Window-Center": fmt.Sprint(w.center), "X-Dicom-Window-Width": fmt.Sprint(w.width),
			"X-Dicom-Burned-In": "no", "X-Dicom-Warning": "",
		} {
			if got := reply.header.Get(name); got != want {
				t.Errorf("%s: %q, want %q", name, got, want)
			}
		}
		img := e2ePNG(t, reply.body)
		for row := range e2eSide {
			for col := range e2eSide {
				want := e2eGray(float64(c.hu(slice, row, col)), w.center, w.width)
				if got := float64(img.GrayAt(col, row).Y); math.Abs(got-want) > 1 {
					t.Fatalf("window %v: row %d column %d is %g, want %g", w, row, col, got, want)
				}
			}
		}
	}
	// REST serves a marked image and says so.
	reply := e.want(http.StatusOK, http.MethodGet, "/v1/dicom/image?collection=scans&key="+e2eXray.key(), "", nil)
	if reply.header.Get("X-Dicom-Burned-In") != "yes" || reply.header.Get("X-Dicom-Warning") == "" || reply.header.Get("X-Dicom-Unit") != "" {
		t.Errorf("X-ray: %v", reply.header)
	}
	e2ePNG(t, reply.body)
	e.want(http.StatusConflict, http.MethodGet, "/v1/dicom/image?collection=scans&key="+e2eLossless.key(), "", nil)
}

// e2ePNG decodes an image of the synthetic size.
func e2ePNG(t *testing.T, data []byte) *image.Gray {
	t.Helper()
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	img, isGray := decoded.(*image.Gray)
	if !isGray || img.Bounds() != image.Rect(0, 0, e2eSide, e2eSide) {
		t.Fatalf("a %T of %v", decoded, decoded.Bounds())
	}
	return img
}
