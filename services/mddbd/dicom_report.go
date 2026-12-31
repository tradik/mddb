package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"mddb/internal/storage"
)

// GET /v1/dicom/report: everything stored and measured about a study in one
// answer. Every organ that has a mask is reviewed (dicom_review.go), and what
// the reviews list is matched with the decisions of the clinician. An
// explanation for the patient is made from the same report.

const (
	// dicomReportDeadline bounds measuring a study.
	dicomReportDeadline = 3 * time.Minute

	dicomReportJSON = "json"
	dicomReportText = "text"
)

var (
	errDicomNoStudy       = dicomErrorf(http.StatusNotFound, "there is no such study")
	errDicomReportNothing = dicomReasonError(http.StatusConflict, "nothingMeasured",
		"the study has no usable mask of an organ, and no analysis of its series was made: extract the organs first")
	errDicomReportTooLong = dicomErrorf(http.StatusConflict, "measuring the study took too long and was stopped")
	errDicomReportBusy    = error(&dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomSegmentRetrySeconds,
		message: "the server is making as many reports as it can: try again later"})
)

// dicomReports has one place: a report reviews one organ after the other, and
// two of them would leave no place for a review.
var dicomReports = callerLimit{total: 1, perCaller: 1, full: errDicomReportBusy, callerFull: errDicomReportBusy}

// dicomReportRequest names a study.
type dicomReportRequest struct {
	Collection string `json:"collection"`
	// Study is the key of the study.
	Study string `json:"study"`
	// Format is json, the default, or text. The tool has JSON only.
	Format string `json:"-"`
	// Deidentify leaves out keys and the subject, and says how long before the
	// study something was in place of its date.
	Deidentify *bool `json:"deidentify,omitempty"`
	// ReferenceCollection holds studies of others to compare with by vectors.
	ReferenceCollection string `json:"referenceCollection,omitempty"`
	// MeasureMissing makes the analyses that were not made, at every date.
	MeasureMissing bool `json:"measureMissing,omitempty"`
	// References says which published reference values are given.
	References dicomReferenceChoice `json:"references,omitzero"`
}

func (q *dicomReportRequest) collectionName() string { return q.Collection }

func (*dicomReportRequest) action() string { return "report" }

func (q *dicomReportRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Study); err != nil {
		return err
	}
	if q.Format = cmp.Or(q.Format, dicomReportJSON); q.Format != dicomReportJSON && q.Format != dicomReportText {
		return dicomInvalid("format must be %s or %s", dicomReportJSON, dicomReportText)
	}
	return nil
}

func (s *Server) handleDicomReport(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2*dicomReportDeadline + dicomMissingDeadline))
	req := &dicomReportRequest{}
	serveDicom(s, w, r, dicomEndpoint[*dicomReportRequest, *dicomReport]{
		method: http.MethodGet, run: s.dicomReport,
		decode: func(r *http.Request) (*dicomReportRequest, error) {
			query := r.URL.Query()
			req.Collection, req.Study, req.Format = query.Get("collection"), query.Get("study"), query.Get("format")
			req.ReferenceCollection, req.References = query.Get("referenceCollection"), queryReferences(query.Get("references"))
			deidentify, wrong := queryFlag(query, "deidentify")
			if req.Deidentify = &deidentify; wrong == nil {
				req.MeasureMissing, wrong = queryFlag(query, "measureMissing")
			}
			return req, wrong
		},
		write: func(w http.ResponseWriter, report *dicomReport) error {
			if req.Format != dicomReportText {
				return writeDicomJSON(w, report)
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, err := w.Write([]byte(report.text()))
			return err
		},
	})
}

func queryFlag(query url.Values, name string) (bool, error) {
	switch query.Get(name) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, dicomInvalid("%s must be true or false", name)
}

func (s *Server) dicomReport(ctx context.Context, req *dicomReportRequest) (*dicomReport, error) {
	if err := s.checkReferences(&req.References); err != nil {
		return nil, err
	}
	study, err := s.loadDicomStudyDoc(ctx, req.Collection, req.Study)
	if err != nil {
		return nil, err
	}
	apart := derefBool(req.Deidentify, false)
	req.References.deidentify = apart
	var missed dicomMissed
	if req.MeasureMissing {
		if missed, err = s.measureMissing(ctx, req.Collection, study); err != nil {
			return nil, err
		}
	}
	report, err := s.studyReport(ctx, req.Collection, study, req.ReferenceCollection, missed, req.References)
	if err != nil || !apart {
		return report, err
	}
	return report.deidentified(study.Meta), nil
}

// studyReport measures a study within dicomReportDeadline.
func (s *Server) studyReport(ctx context.Context, collection string, study *storage.Doc, reference string, missed dicomMissed, asked dicomReferenceChoice) (*dicomReport, error) {
	if !s.mayCompareWith(ctx, reference) {
		return nil, errDicomNoveltyCollection
	}
	ctx, cancel := context.WithTimeoutCause(ctx, dicomReportDeadline, errDicomReportTooLong)
	defer cancel()
	report, err := s.measureStudy(ctx, collection, study, reference, missed, asked)
	if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(ctx), errDicomReportTooLong) {
		err = errDicomReportTooLong
	}
	return report, err
}

func newDicomReport(study *storage.Doc) *dicomReport {
	m := dicomMeta(study.Meta)
	r := &dicomReport{
		SchemaVersion: dicomReportSchema, GeneratedAt: time.Now().UTC().Format(time.RFC3339), Software: "mddbd " + VERSION,
		Study: dicomReportStudy{
			Key: study.Key, SubjectID: m.text(dicomMetaSubjectID), StudyDate: m.text(dicomMetaStudyDate), Modality: m.joined(dicomMetaModality),
			BodyPart: m.joined(dicomMetaBodyPart), PatientSex: m.text(dicomMetaPatientSex), PatientAgeBand: m.text(dicomMetaPatientAgeBand),
			PatientWeightKg: m.number(dicomMetaPatientWeight), PatientHeightM: m.number(dicomMetaPatientHeight),
		},
		Series: []dicomReportSeries{}, Organs: []dicomReportOrgan{}, NotReviewed: []dicomReportSkipped{}, KidneyAsymmetry: []dicomReportMeasure{},
		References: []dicomReportReference{}, Limits: append([]string{}, dicomReportLimits...), Disclaimer: dicomReportDisclaimer,
	}
	return r
}

func (s *Server) measureStudy(ctx context.Context, collection string, study *storage.Doc, reference string, missed dicomMissed, asked dicomReferenceChoice) (*dicomReport, error) {
	var failed error
	children := func(kind string, parents []storage.Doc) []storage.Doc {
		docs, err := s.dicomChildDocs(ctx, collection, kind, parents)
		failed = cmp.Or(failed, err)
		return docs
	}
	series := children(dicomKindSeries, []storage.Doc{*study})
	findings, masks := children(dicomKindFinding, series), children(dicomKindMask, series)
	if failed != nil {
		return nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	report, decisions := newDicomReport(study), newDicomDecisions(findings)
	report.asked = asked
	stored := s.finishedMasks(collection, masks)
	for _, mask := range reportedMasks(stored, decisions) {
		request := &dicomReviewRequest{Collection: collection, Key: mask.SeriesKey, Mask: mask.Key, References: asked}
		if dicomReviewKind(dicomOrganOf("", &mask)).HasCandidates() {
			request.Novelty = &dicomNoveltyRequest{ReferenceCollection: reference}
		}
		answer, err := runDicom(ctx, s, request, s.dicomReview)
		if refused, final := refusedForGood(err); final {
			// Out of date, for example. Its confirmed findings are named as not included.
			report.NotReviewed = append(report.NotReviewed, dicomReportSkipped{dicomReportOrgans[dicomOrganOf("", &mask)], refused.message})
			continue
		}
		if err != nil {
			return nil, err
		}
		used, err := s.reportedSeries(ctx, collection, report, answer)
		if err != nil {
			return nil, err
		}
		report.addOrgan(answer, &mask, used, otherOutlines(&mask, stored))
		report.addFindings(answer, decisions)
		report.addStones(answer)
	}
	if err := s.addAnalyses(ctx, collection, report, study, missed); err != nil {
		return nil, err
	}
	if len(report.Organs)+len(report.analyses()) == 0 {
		return nil, errDicomReportNothing
	}
	report.compareKidneys()
	report.Findings.number()
	report.nameStones()
	if err := cmp.Or(s.addPatient(collection, report, study), s.addHypotheses(collection, report)); err != nil {
		return nil, err
	}
	report.explainTerms()
	report.notIncluded = decisions.notIncluded()
	return report, s.addEntered(collection, report)
}

// reportedSeries returns the name of the series of a review in the report, and
// describes it there the first time.
func (s *Server) reportedSeries(ctx context.Context, collection string, r *dicomReport, a *dicomReviewAnswer) (string, error) {
	enhanced := a.ContrastLimitsDenseFoci || a.LiverDensity != nil &&
		(a.LiverDensity.ContrastReason == dicomLiverContrastKidney || a.LiverDensity.ContrastReason == dicomLiverContrastSpleen)
	for i := range r.Series {
		if known := &r.Series[i]; known.Key == a.Key {
			known.ContrastSeen = known.ContrastSeen || enhanced
			return known.Ref, nil
		}
	}
	doc, err := s.loadDicomSeriesDoc(ctx, collection, a.Key)
	if err != nil {
		return "", err
	}
	series, err := s.openDicomSeries(ctx, collection, a.Key)
	if err != nil {
		return "", err
	}
	m := dicomMeta(doc.Meta)
	l := dicomMeasures{}
	l.add("sliceCount", m.number(dicomMetaSliceCount), nil)
	if v := dicomMaskSpacing(series.manifest); v != nil {
		l.add("sliceSpacingMm", new(roundTo(v.Slice, 3)), nil)
		l.add("pixelRowsMm", new(roundTo(v.Row, 3)), nil)
		l.add("pixelColumnsMm", new(roundTo(v.Column, 3)), nil)
	}
	l.add("sliceThicknessMm", m.number(dicomMetaSliceThickness), nil)
	l.add("tubeVoltageKv", m.number(dicomMetaKvp), nil)
	if a.Noise != nil {
		l.add("noiseSdHu", &a.Noise.SdHu, nil)
	}
	r.Series = append(r.Series, dicomReportSeries{
		Ref: "series" + dicomNumber(float64(len(r.Series)+1)), Key: a.Key, Kernel: m.joined(dicomMetaKernel), PatientPosition: m.text(dicomMetaPosition),
		ContrastStated: m.yesNo(dicomMetaContrast), ContrastSeen: enhanced, Measures: l,
	})
	return r.Series[len(r.Series)-1].Ref, nil
}
