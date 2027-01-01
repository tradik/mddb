package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"

	"mddb/internal/hypotheses"
	"mddb/internal/register"
	"mddb/internal/storage"
)

// POST /v1/dicom/hypotheses and the dicom_hypotheses tool: the explanations for
// a followed focus, weighed by package hypotheses. The server gives what it
// measured (dicom_hypotheses_evidence.go), the clinician the events and every
// input nobody measured or published.

var (
	errDicomNoFocusHere = dicomReasonError(http.StatusConflict, "notFound", "no dense focus is followed at this place: review the mask and take a place from focusHistory")
	errDicomLaterDate   = dicomReasonError(http.StatusConflict, "laterDate", "there are later masks of this organ that a review from this mask does not reach: name a focus in the mask of a later date")
	errDicomOtherPerson = dicomReasonError(http.StatusConflict, "otherSubject", "the mask is not of this subject")
)

const dicomMaxTextLang = 35 // of a BCP 47 tag

// dicomHypothesesAsk is what the tool can ask.
type dicomHypothesesAsk struct {
	Collection string `json:"collection"`
	SubjectID  string `json:"subjectId"`
	// Focus names the mask of an organ and a voxel near the focus, or the stored
	// mask of the focus alone.
	Focus dicomFocusRequest `json:"focus"`
	// Scenario is the first one when it is absent.
	Scenario string              `json:"scenario,omitempty"`
	Settings hypotheses.Settings `json:"settings,omitzero"`
	Lang     string              `json:"lang,omitempty"`
	// Text adds the result as plain text.
	Text bool `json:"text,omitempty"`
	// Deidentify leaves out keys, the subject and dates.
	Deidentify *bool `json:"deidentify,omitempty"`

	scenario *hypotheses.Scenario // set by validate
}

type dicomHypothesesRequest struct {
	dicomHypothesesAsk

	// Store keeps the calculation with its inputs, author and time.
	Store bool `json:"store,omitempty"`
}

func (q *dicomHypothesesAsk) collectionName() string { return q.Collection }
func (*dicomHypothesesAsk) action() string           { return "hypotheses" }
func (*dicomHypothesesRequest) action() string       { return "hypotheses" } // a nil request too

// takesPlaceItself: only a review that is not kept needs a place.
func (*dicomHypothesesAsk) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

func (q *dicomHypothesesAsk) validate() error {
	if err := checkDicomSubjectOf(q.Collection, q.SubjectID); err != nil {
		return err
	}
	if err := cmp.Or(checkDicomText("focus.mask", q.Focus.Mask, dicomMaxMaskKeyLength, true), checkReviewOrgan(q.Focus.Organ),
		checkDicomText("lang", q.Lang, dicomMaxTextLang, false)); err != nil {
		return err
	}
	var err error
	if q.scenario, err = dicomScenario(q.Scenario); err != nil {
		return err
	}
	return checkDenseLimits(&q.Focus.DenseMinHu, &q.Focus.DenseMinVoxels)
}

// dicomScenario finds a scenario, the first one for no name.
func dicomScenario(id string) (*hypotheses.Scenario, error) {
	all := hypotheses.Scenarios()
	at := slices.IndexFunc(all, func(s hypotheses.Scenario) bool { return id == "" || s.ID == id })
	if at < 0 {
		return nil, dicomInvalid("there is no such scenario")
	}
	return &all[at], nil
}

// dicomHypothesesAnswer is a calculation with all that went into it.
type dicomHypothesesAnswer struct {
	// Collection and SubjectID are absent from a de-identified answer.
	Collection   string              `json:"collection,omitempty"`
	SubjectID    string              `json:"subjectId,omitempty"`
	Deidentified bool                `json:"deidentified"`
	Focus        dicomFollowedFocus  `json:"focus"`
	Evidence     dicomEvidence       `json:"evidence"`
	Settings     hypotheses.Settings `json:"settings"`
	Result       *hypotheses.Result  `json:"result"`
	Text         string              `json:"text,omitempty"`
}

// dicomHypothesesResponse is the answer of the route, which can store.
type dicomHypothesesResponse struct {
	dicomHypothesesAnswer

	Stored *dicomHypothesisSaved `json:"stored,omitempty"`
}

// dicomFollowedFocus says which focus is meant.
type dicomFollowedFocus struct {
	Organ string `json:"organ"`
	// SeriesKey and Mask are those of the reviewed organ; absent from a
	// de-identified answer.
	SeriesKey string `json:"seriesKey,omitempty"`
	Mask      string `json:"mask,omitempty"`
	// Centre and CentreMm are where the focus lies in the reviewed series.
	Centre   dicomSeed    `json:"centre"`
	CentreMm register.Vec `json:"centreMm"`
	// DenseMinHu and DenseMinVoxels are what counted as a focus.
	DenseMinHu     float64 `json:"denseMinHu"`
	DenseMinVoxels int     `json:"denseMinVoxels"`
}

func (s *Server) dicomHypotheses(ctx context.Context, q *dicomHypothesesRequest) (*dicomHypothesesResponse, error) {
	if q.Store {
		if err := s.mayStoreDicom(ctx, q.Collection); err != nil {
			return nil, err
		}
	}
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	review, history, err := s.askedFocus(ctx, q)
	if err != nil {
		return nil, err
	}
	answer := &dicomHypothesesResponse{dicomHypothesesAnswer: dicomHypothesesAnswer{
		Collection: q.Collection, SubjectID: q.SubjectID, Focus: review.followed(history, &q.Focus), Settings: q.Settings,
	}}
	evidence, err := s.gatherEvidence(ctx, q, studies, review, history)
	if err != nil {
		return nil, err
	}
	answer.Evidence = *evidence
	if answer.Settings.Factors == nil {
		answer.Settings.Factors = map[string]hypotheses.Estimate{}
	}
	if answer.Result, err = weighHypotheses(q.scenario, evidence, q.Settings); err != nil {
		return nil, err
	}
	if q.Text {
		answer.Text = hypotheses.RenderText(*answer.Result, q.Lang)
	}
	if q.Store {
		if answer.Stored, err = s.storeHypothesis(ctx, q.Collection, &answer.dicomHypothesesAnswer, review); err != nil {
			return nil, err
		}
	}
	if q.Deidentify != nil && *q.Deidentify {
		answer.deidentify()
	}
	return answer, nil
}

// weighHypotheses runs a scenario. That it does not fit, or needs more input, is
// an answer and no error.
func weighHypotheses(scenario *hypotheses.Scenario, e *dicomEvidence, settings hypotheses.Settings) (*hypotheses.Result, error) {
	result, err := hypotheses.Evaluate(*scenario, e.input(), settings)
	switch {
	case errors.Is(err, hypotheses.ErrSettings):
		return nil, dicomRefusal(http.StatusBadRequest, "settings", plainError(err))
	case err != nil:
		return nil, dicomRefusal(http.StatusUnprocessableEntity, "evidence", plainError(err))
	}
	return result, nil
}

// deidentify leaves out what says whose focus it is, and when.
func (a *dicomHypothesesResponse) deidentify() {
	a.Deidentified, a.Collection, a.SubjectID, a.Stored = true, "", "", nil
	a.Focus.SeriesKey, a.Focus.Mask = "", ""
	a.Evidence.deidentify()
}

// studyOfSeries loads the study a series belongs to.
func (s *Server) studyOfSeries(ctx context.Context, collection, seriesKey string) (*storage.Doc, error) {
	series, err := s.loadDicomSeriesDoc(ctx, collection, seriesKey)
	if err != nil {
		return nil, err
	}
	return s.loadDicomStudyDoc(ctx, collection, first(series.Meta[metaParent]))
}
