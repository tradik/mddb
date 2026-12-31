package main

import (
	"context"
	"net/http"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"

	"mddb/internal/describe"
)

// POST /v1/dicom/explain: a language model outside the server gets measured
// results of a study, and writes a draft that explains them to the patient.
// POST /v1/dicom/explain/approve: a clinician submits the text the patient may
// see. GET /v1/dicom/explanations lists both.
//
// The model is that of dicom_describe.go, under the same switch and the same
// conditions, and there is no MCP tool. What is sent is put together here
// (dicom_explain_facts.go) from the report of the study (dicom_report.go): the
// caller names a study and cannot send results.

const (
	dicomExplainSimple   = "simple"
	dicomExplainStandard = "standard"
)

var (
	errDicomNoExplanation = dicomErrorf(http.StatusNotFound, "there is no such draft of an explanation")
	errDicomApproveNoAuth = dicomReasonError(http.StatusForbidden, "noAuth",
		"an explanation is approved by a signed-in user: set MDDB_AUTH_ENABLED=true")
	errDicomExplainIdentifies = dicomInvalid("focus holds the ID, the name or a date of the patient, which must not be sent to a model")
)

// dicomExplainRequest names a study and how to write about it.
type dicomExplainRequest struct {
	Collection string `json:"collection"`
	// Key is that of the study.
	Key string `json:"key"`
	// Language is the BCP 47 tag of the language to write in.
	Language string `json:"language"`
	// ReadingLevel is simple or standard, the default.
	ReadingLevel string `json:"readingLevel"`
	// Focus is what the clinician wants explained in more detail; sent to the
	// model as it is.
	Focus string `json:"focus"`
	// IncludeOutcomeEstimates also sends the published rates of success for a stone
	// the clinician confirmed, with the factors of planning. They describe groups of
	// patients, so a clinician decides whether they belong into the explanation.
	IncludeOutcomeEstimates bool `json:"includeOutcomeEstimates,omitempty"`
}

func (q *dicomExplainRequest) collectionName() string { return q.Collection }

func (*dicomExplainRequest) action() string { return "explain" }

func (q *dicomExplainRequest) validate() (err error) {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if q.Language, err = checkDicomLanguage(q.Language); err != nil {
		return err
	}
	switch q.ReadingLevel {
	case "":
		q.ReadingLevel = dicomExplainStandard
	case dicomExplainSimple, dicomExplainStandard:
	default:
		return dicomInvalid("readingLevel must be %s or %s", dicomExplainSimple, dicomExplainStandard)
	}
	q.Focus, err = checkDicomFocusText(q.Focus)
	return err
}

// checkDicomLanguage returns the tag of the language a model writes in, English
// by default.
func checkDicomLanguage(text string) (string, error) {
	if text == "" {
		return "en", nil
	}
	tag, err := language.Parse(text)
	if err != nil || len(text) > dicomMaxLanguage || len(tag.Extensions()) > 0 {
		return "", dicomInvalid("language must be a BCP 47 tag such as en or pt-BR")
	}
	return tag.String(), nil
}

// checkDicomFocusText returns what a user asks the model to attend to, on one
// line.
func checkDicomFocusText(text string) (string, error) {
	if utf8.RuneCountInString(text) > dicomDescribeMaxFocus {
		return "", dicomInvalid("focus is longer than %d characters", dicomDescribeMaxFocus)
	}
	return clipDicomText(text, len(text)), nil
}

func (s *Server) handleDicomExplain(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r) // as for handleDicomDescribe
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(describe.MaxTimeout + dicomReportDeadline + dicomDescribeAnswerTime))
	r.Body = http.MaxBytesReader(w, r.Body, dicomDescribeMaxBody)
	serveDicom(s, w, r, dicomEndpoint[*dicomExplainRequest, *dicomExplainResponse]{
		method: http.MethodPost, run: s.dicomExplain, write: writeDicomJSON[*dicomExplainResponse], writes: true,
		decode: func(r *http.Request) (*dicomExplainRequest, error) {
			req := &dicomExplainRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

// dicomExplain has the results of a study explained and stores the draft.
func (s *Server) dicomExplain(ctx context.Context, req *dicomExplainRequest) (*dicomExplainResponse, error) {
	model, err := s.describingModel()
	if err != nil {
		return nil, err
	}
	study, err := s.loadDicomStudyDoc(ctx, req.Collection, req.Key)
	if err != nil {
		return nil, err
	}
	if identifiesPatient(req.Focus, study.Meta) {
		return nil, errDicomExplainIdentifies
	}
	report, err := s.studyReport(ctx, req.Collection, study, "", nil, dicomReferenceChoice{off: true})
	if err != nil {
		return nil, err
	}
	sent := dicomExplainSent{Instructions: dicomExplainRules, Message: req.message(report.forModel(study.Meta, req.IncludeOutcomeEstimates))}
	text, err := askDescribingModel(ctx, model, sent.Instructions, sent.Message, nil)
	if err != nil {
		return nil, err
	}
	if text = plainModelText(text); text == "" {
		return nil, dicomModelError(describe.ErrInvalidResponse)
	}
	return s.storeDicomExplanation(ctx, req, model.Model(), text, &sent, report.notIncluded)
}
