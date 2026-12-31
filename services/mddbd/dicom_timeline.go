package main

import (
	"cmp"
	"context"
	"net/http"

	"mddb/internal/storage"
)

// GET /v1/dicom/timeline and the dicom_timeline tool: one subject's studies
// by date, with their series, findings, masks (dicom_timeline_masks.go) and
// descriptions (dicom_describe_docs.go).

// dicomTimelineMaxStudies bounds an answer; the newest studies are kept.
const dicomTimelineMaxStudies = 500

// dicomReviewCandidate is the state of a finding nobody has reviewed, and of
// one that does not say.
const (
	dicomReviewCandidate = "candidate"
	dicomReviewRejected  = "rejected"
)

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
	// Modality and BodyPart are the first ones of a study that has several;
	// each series has its own.
	Modality string `json:"modality"`
	BodyPart string `json:"bodyPart"`
	// Description is stored only with MDDB_DICOM_KEEP_DESCRIPTIONS.
	Description string `json:"description,omitempty"`
	// PatientSex (F, M or O) and PatientAgeBand (as 40-44) are stored only with
	// MDDB_DICOM_KEEP_DEMOGRAPHICS.
	PatientSex     string `json:"patientSex,omitempty"`
	PatientAgeBand string `json:"patientAgeBand,omitempty"`
	// PatientWeightKg and PatientHeightM are what the files of this study state.
	PatientWeightKg *float64              `json:"patientWeightKg,omitempty"`
	PatientHeightM  *float64              `json:"patientHeightM,omitempty"`
	Series          []dicomTimelineSeries `json:"series"`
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
	// Recognizable is yes, no or unknown: whether a person could be recognized
	// from the images, as from a face.
	Recognizable string `json:"recognizable"`
	// Calibrated says that the pixel values are Hounsfield units.
	Calibrated     bool     `json:"calibrated"`
	GeometryIssues []string `json:"geometryIssues"`
	// HasPixels says that images, measurements and surfaces are available.
	HasPixels bool `json:"hasPixels"`
	// ImportState is partial while an import writes the series, then complete.
	ImportState string                 `json:"importState"`
	Findings    []dicomTimelineFinding `json:"findings"`
	Masks       []dicomTimelineMask    `json:"masks"`
	// Descriptions are texts a language model wrote about images of the series.
	Descriptions []dicomDescriptionInfo `json:"descriptions"`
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

// dicomTimeline reads the studies and what belongs to them for a validated
// request. An unknown subject gives an empty list.
func (s *Server) dicomTimeline(ctx context.Context, q *dicomTimelineRequest) (*dicomTimelineResponse, error) {
	studies, total, err := s.dicomSortedDocs(q.Collection, dicomKindStudy, dicomSubjectFilter(q.SubjectID, q.BodyPart, q.Modality),
		metaSortPrefix+dicomMetaStudyDate, false, dicomTimelineMaxStudies)
	if err != nil {
		return nil, err
	}
	if len(studies) > 0 {
		noteDicomSubject(ctx, &studies[0])
	}
	sortByStudyDate(studies)
	series, err := s.dicomChildDocs(ctx, q.Collection, dicomKindSeries, studies)
	if err != nil {
		return nil, err
	}
	findings, err := s.dicomChildDocs(ctx, q.Collection, dicomKindFinding, series)
	if err != nil {
		return nil, err
	}
	masks, err := s.dicomChildDocs(ctx, q.Collection, dicomKindMask, series)
	if err != nil {
		return nil, err
	}
	descriptions, err := s.dicomChildDocs(ctx, q.Collection, dicomKindDescription, series)
	if err != nil {
		return nil, err
	}
	resp := &dicomTimelineResponse{
		Collection: q.Collection, SubjectID: q.SubjectID, Total: total, Truncated: total > len(studies),
		Studies: make([]dicomTimelineStudy, len(studies)),
	}
	seriesOf, findingsOf, masksOf := groupByParent(series), groupByParent(findings), groupByParent(masks)
	descriptionsOf := groupByParent(descriptions)
	for i, study := range studies {
		resp.Studies[i] = newTimelineStudy(study, seriesOf[study.Key], findingsOf)
		for j, doc := range seriesOf[study.Key] {
			s.addStoredState(q.Collection, &doc, &resp.Studies[i].Series[j], masksOf[doc.Key], descriptionsOf[doc.Key])
		}
	}
	return resp, nil
}

// dicomChildDocs returns the documents of a kind that belong to any of parents.
func (s *Server) dicomChildDocs(ctx context.Context, collection, kind string, parents []storage.Doc) ([]storage.Doc, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.dicomDocsByMeta(collection, kind, map[string][]string{metaParent: dicomDocKeys(parents)})
}

func newTimelineStudy(doc storage.Doc, series []storage.Doc, findingsOf map[string][]storage.Doc) dicomTimelineStudy {
	m := dicomMeta(doc.Meta)
	study := dicomTimelineStudy{
		Key: doc.Key, StudyInstanceUID: m.text(dicomMetaStudyUID), StudyDate: m.text(dicomMetaStudyDate),
		Modality: m.text(dicomMetaModality), BodyPart: m.text(dicomMetaBodyPart), Description: m.text(dicomMetaDescription),
		PatientSex: m.text(dicomMetaPatientSex), PatientAgeBand: m.text(dicomMetaPatientAgeBand),
		PatientWeightKg: m.number(dicomMetaPatientWeight), PatientHeightM: m.number(dicomMetaPatientHeight),
		Series: make([]dicomTimelineSeries, len(series)),
	}
	for i := range series {
		study.Series[i] = newTimelineSeries(series[i], findingsOf[series[i].Key])
	}
	return study
}

func newTimelineSeries(doc storage.Doc, findings []storage.Doc) dicomTimelineSeries {
	m := dicomMeta(doc.Meta)
	series := dicomTimelineSeries{
		Key: doc.Key, SeriesInstanceUID: m.text(dicomMetaSeriesUID), Modality: m.text(dicomMetaModality),
		BodyPart: m.text(dicomMetaBodyPart), Description: m.text(dicomMetaDescription),
		FrameOfReferenceUID: m.text(dicomMetaFrameOfRef), SliceCount: derefInt(m.count(dicomMetaSliceCount), 0),
		SliceThickness: m.number(dicomMetaSliceThickness), PixelSpacing: m.numbers(dicomMetaPixelSpacing, 2),
		CoverageMm: m.number(dicomMetaCoverageMm), Orientation: m.numbers(dicomMetaOrientation, 6),
		Kernel: m.joined(dicomMetaKernel), KVP: m.number(dicomMetaKvp),
		Contrast: m.yesNo(dicomMetaContrast), BurnedIn: m.yesNo(dicomMetaBurnedIn), Recognizable: m.yesNo(dicomMetaRecognizable),
		Calibrated: m.flag(dicomMetaCalibrated), GeometryIssues: m.list(dicomMetaGeometryIssues),
		HasPixels: m.imported() && m.flag(dicomMetaHasPixels), ImportState: dicomImportPartial,
		Findings: make([]dicomTimelineFinding, len(findings)),
	}
	if m.imported() {
		series.ImportState = dicomImportComplete
	}
	for i, finding := range findings {
		f := dicomMeta(finding.Meta)
		series.Findings[i] = dicomTimelineFinding{
			Key: finding.Key, SliceIndex: f.count(dicomMetaSliceIndex), Source: f.text(dicomMetaSource),
			ReviewStatus: cmp.Or(f.text(dicomMetaReviewStatus), dicomReviewCandidate), Text: finding.ContentMD,
		}
	}
	return series
}
