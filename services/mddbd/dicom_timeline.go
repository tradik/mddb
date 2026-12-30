package main

import (
	"context"
	"net/http"
)

// GET /v1/dicom/timeline and the dicom_timeline tool: one subject's studies
// by date, with their series and findings.

// dicomTimelineMaxStudies bounds an answer; the newest studies are kept.
const dicomTimelineMaxStudies = 500

// dicomTimelineRequest names the subject; BodyPart and Modality narrow the
// studies.
type dicomTimelineRequest struct {
	Collection string `json:"collection"`
	SubjectID  string `json:"subjectId"`
	BodyPart   string `json:"bodyPart,omitempty"`
	Modality   string `json:"modality,omitempty"`
}

// dicomTimelineResponse lists the studies in order of date, oldest first.
type dicomTimelineResponse struct {
	Collection string `json:"collection"`
	SubjectID  string `json:"subjectId"`
	// Total counts the matching studies, Truncated says that Studies leaves
	// out the oldest of them.
	Total     int                  `json:"total"`
	Truncated bool                 `json:"truncated"`
	Studies   []dicomTimelineStudy `json:"studies"`
}

// dicomTimelineStudy is one study. Lists are never null.
type dicomTimelineStudy struct {
	Key              string `json:"key"`
	StudyInstanceUID string `json:"studyInstanceUid"`
	// StudyDate is YYYY-MM-DD.
	StudyDate string `json:"studyDate"`
	Modality  string `json:"modality"`
	BodyPart  string `json:"bodyPart"`
	// Description is stored only with MDDB_DICOM_KEEP_DESCRIPTIONS.
	Description string                `json:"description,omitempty"`
	Series      []dicomTimelineSeries `json:"series"`
}

// dicomTimelineSeries is one series. A number the source does not give is
// left out.
type dicomTimelineSeries struct {
	Key                 string `json:"key"`
	SeriesInstanceUID   string `json:"seriesInstanceUid"`
	Modality            string `json:"modality"`
	BodyPart            string `json:"bodyPart"`
	Description         string `json:"description,omitempty"`
	FrameOfReferenceUID string `json:"frameOfReferenceUid,omitempty"`
	SliceCount          int    `json:"sliceCount"`
	// SliceThickness, PixelSpacing (between rows, between columns) and
	// CoverageMm are in millimetres.
	SliceThickness *float64  `json:"sliceThickness,omitempty"`
	PixelSpacing   []float64 `json:"pixelSpacing,omitempty"`
	CoverageMm     *float64  `json:"coverageMm,omitempty"`
	// Orientation holds the direction cosines of the row, then the column.
	Orientation []float64 `json:"orientation,omitempty"`
	Kernel      string    `json:"kernel,omitempty"`
	KVP         *float64  `json:"kvp,omitempty"`
	// Contrast and BurnedIn are yes, no or unknown.
	Contrast string `json:"contrast"`
	BurnedIn string `json:"burnedIn"`
	// Calibrated says that the pixel values are Hounsfield units.
	Calibrated     bool     `json:"calibrated"`
	GeometryIssues []string `json:"geometryIssues"`
	// HasPixels says that images, measurements and surfaces are available.
	HasPixels bool `json:"hasPixels"`
	// ImportState is partial while an import writes the series, then complete.
	ImportState string                 `json:"importState"`
	Findings    []dicomTimelineFinding `json:"findings"`
}

// dicomTimelineFinding is a finding document of a series.
type dicomTimelineFinding struct {
	Key string `json:"key"`
	// SliceIndex counts from 0; absent when the finding names no slice.
	SliceIndex   *int   `json:"sliceIndex,omitempty"`
	Source       string `json:"source,omitempty"`
	ReviewStatus string `json:"reviewStatus"`
	// Text is the document's content.
	Text string `json:"text"`
}

func (q *dicomTimelineRequest) validate() error {
	if q.Collection == "" {
		return dicomInvalid("missing collection")
	}
	return checkDicomSubject(q.SubjectID, q.BodyPart, q.Modality, false)
}

// checkDicomSubject verifies the parameters that select a subject's studies.
// narrowed makes the body part and the modality mandatory too.
func checkDicomSubject(subjectID, bodyPart, modality string, narrowed bool) error {
	if err := checkDicomText("subjectId", subjectID, dicomMaxSubjectLength, true); err != nil {
		return err
	}
	if err := checkDicomText("bodyPart", bodyPart, dicomMaxBodyPartLength, narrowed); err != nil {
		return err
	}
	return checkDicomText("modality", modality, dicomMaxModalityLength, narrowed)
}

func (s *Server) handleDicomTimeline(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomTimelineRequest, *dicomTimelineResponse]{
		method: http.MethodGet, decode: decodeDicomTimeline, run: s.dicomTimeline, write: writeDicomJSON[*dicomTimelineResponse],
	})
}

func decodeDicomTimeline(r *http.Request) (*dicomTimelineRequest, error) {
	q := r.URL.Query()
	return &dicomTimelineRequest{
		Collection: q.Get("collection"), SubjectID: q.Get("subjectId"),
		BodyPart: q.Get("bodyPart"), Modality: q.Get("modality"),
	}, nil
}

// dicomTimeline reads the studies, series and findings of a validated
// request. An unknown subject gives an empty list.
func (s *Server) dicomTimeline(_ context.Context, _ *dicomTimelineRequest) (*dicomTimelineResponse, error) {
	return nil, errDicomNotImplemented
}
