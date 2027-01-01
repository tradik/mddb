package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"mddb/internal/locate"
	"mddb/internal/stats"
)

// POST /v1/dicom/organs and the dicom_organs tool: find all organs the server can
// find in a series, one after the other, and store their masks. Each goes the way
// of POST /v1/dicom/segment. The answer has an entry for every organ, so that a
// missing one is never silent.

// What became of an organ.
const (
	dicomOrganFound         = "found"
	dicomOrganNotFound      = "notFound"
	dicomOrganNotAssessable = "notAssessable"

	dicomReasonTooLong = "tooLong"
	// dicomReasonFailed is an error of the server, or a lack of memory or space.
	dicomReasonFailed = "failed"

	dicomCaveatNotFound = "An organ that was not found can still be there. Nothing here says that an organ is healthy."
)

// dicomOrgansDeadline bounds the whole request; every organ has the deadline of
// POST /v1/dicom/segment too.
const dicomOrgansDeadline = 5 * time.Minute

// dicomOrgansRequest names the series and what to look for.
type dicomOrgansRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	// Organs are those wanted; none means all.
	Organs []string `json:"organs,omitempty"`
	// Prefer is that of POST /v1/dicom/segment.
	Prefer string `json:"prefer,omitempty"`
	// Replace makes the masks again that are there already.
	Replace bool `json:"replace,omitempty"`
}

func (q *dicomOrgansRequest) collectionName() string { return q.Collection }
func (*dicomOrgansRequest) action() string           { return "organs" }

// takesPlaceItself: the spine may have to be measured first, in a place of its
// own.
func (*dicomOrgansRequest) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

func (q *dicomOrgansRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if len(q.Organs) == 0 {
		for _, organ := range locate.Organs() {
			q.Organs = append(q.Organs, string(organ))
		}
	}
	for i, organ := range q.Organs {
		if slices.Contains(q.Organs[:i], organ) {
			return dicomInvalid("organs names %.40q twice", organ)
		}
		if err := q.segment(organ).validate(); err != nil {
			return err
		}
	}
	return nil
}

// segment is the request for one organ.
func (q *dicomOrgansRequest) segment(organ string) *dicomSegmentRequest {
	return &dicomSegmentRequest{Collection: q.Collection, Key: q.Key, Organ: organ, Prefer: q.Prefer}
}

// dicomOrganResult is what became of one organ.
type dicomOrganResult struct {
	Organ string `json:"organ"`
	Label string `json:"label"`
	// Status is found, notFound or notAssessable; the last means that the scan or
	// the search does not allow to say.
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Confidence is that of the algorithm, 0 to 1, and no probability.
	Confidence *float64       `json:"confidence,omitempty"`
	Checks     []locate.Check `json:"checks,omitempty"`
	// The rest describes the mask of an organ that was found. Kept: it was stored
	// before.
	MaskKey     string         `json:"maskKey,omitempty"`
	Kept        bool           `json:"kept,omitempty"`
	Source      string         `json:"source,omitempty"`
	Incomplete  bool           `json:"incomplete,omitempty"`
	VolumeMl    *float64       `json:"volumeMl,omitempty"`
	MeanHu      *float64       `json:"meanHu,omitempty"`
	Uncertainty dicomErrors    `json:"uncertainty,omitempty"`
	Fallback    *dicomFallback `json:"fallback,omitempty"`
	Caveats     []string       `json:"caveats,omitempty"`
}

// dicomNotLocated is a structure the server does not look for.
type dicomNotLocated struct {
	Structure string `json:"structure"`
	Reason    string `json:"reason"`
}

// dicomNotLocatedStructures are those a reader could expect.
var dicomNotLocatedStructures = []dicomNotLocated{
	{"head of the pancreas", "without contrast agent it cannot be told from the duodenum"},
	{"duodenum", "without contrast agent it cannot be told from the head of the pancreas and other loops of bowel"},
	{"adrenal glands", "their thin limbs touch vessels and organs of the same density, so an outline would not be reliable"},
	{"prostate, uterus and ovaries", "they cannot be told from the muscles and organs around them reliably"},
	{"heart", "a scan of the abdomen shows only its lowest part, which cannot be told from the liver below it"},
	{"oesophagus", "its short part in the scan cannot be told from the stomach and the diaphragm"},
}

// dicomOrgansAnswer has an entry for every organ of the request, in its order.
type dicomOrgansAnswer struct {
	Collection string             `json:"collection"`
	Key        string             `json:"key"`
	Organs     []dicomOrganResult `json:"organs"`
	// NotLocated are structures no request can ask for, with the reason.
	NotLocated []dicomNotLocated `json:"notLocated"`
	Caveats    []string          `json:"caveats"`
	Disclaimer string            `json:"disclaimer"`
}

func (s *Server) handleDicomOrgans(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(dicomOrgansDeadline + dicomSegmentDeadline + dicomSegmentAnswerTime))
	serveDicom(s, w, r, dicomEndpoint[*dicomOrgansRequest, *dicomOrgansAnswer]{
		method: http.MethodPost, run: s.dicomOrgans, write: writeDicomJSON[*dicomOrgansAnswer], writes: true,
		decode: func(r *http.Request) (*dicomOrgansRequest, error) {
			req := &dicomOrgansRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

// dicomOrgans finds the organs of a validated request.
func (s *Server) dicomOrgans(ctx context.Context, q *dicomOrgansRequest) (*dicomOrgansAnswer, error) {
	asked := ctx
	ctx, cancel := context.WithTimeoutCause(ctx, dicomOrgansDeadline, errDicomSegmentTooLong)
	defer cancel()
	stored, err := s.storedOrgans(ctx, q)
	if err != nil {
		return nil, err
	}
	first := &dicomSegmentRequest{Collection: q.Collection, Key: q.Key}
	for _, organ := range q.Organs {
		if besideSpine[locate.Organ(organ)] && stored[organ] == nil {
			first.Organ = organ
		}
	}
	noSpine := s.findSacrum(ctx, first)
	release, err := takeDicomShare(ctx, dicomSegmentPlaces, 1)
	if err != nil {
		return nil, err
	}
	defer release()
	memory, search := &dicomMemory{}, &dicomOrganSearch{}
	defer memory.release()
	answer := &dicomOrgansAnswer{
		Collection: q.Collection, Key: q.Key, Organs: []dicomOrganResult{}, NotLocated: dicomNotLocatedStructures,
		Caveats: []string{dicomCaveatLocated, dicomCaveatNotFound, dicomCaveatConfidence}, Disclaimer: dicomReviewDisclaimer,
	}
	for _, organ := range q.Organs {
		if mask := stored[organ]; mask != nil {
			answer.Organs = append(answer.Organs, keptOrgan(organ, mask))
			continue
		}
		req := q.segment(organ)
		_ = req.validate() // done before; fills in the label
		req.search, req.sacrum = search, first.sacrum
		if noSpine != nil && besideSpine[locate.Organ(organ)] {
			answer.Organs = append(answer.Organs, organWithout(ctx, req, noSpine))
		} else {
			answer.Organs = append(answer.Organs, s.oneOrgan(ctx, req, memory))
		}
		if err := asked.Err(); err != nil {
			return nil, err // nobody waits for the answer
		}
	}
	return answer, nil
}

// storedOrgans are the usable masks by organ; none when all are made again.
func (s *Server) storedOrgans(ctx context.Context, q *dicomOrgansRequest) (map[string]*dicomMaskInfo, error) {
	d, err := s.openDicomSeries(ctx, q.Collection, q.Key)
	if err != nil {
		return nil, err
	}
	out := map[string]*dicomMaskInfo{}
	masks, err := s.currentMasksOf(q.Collection, q.Key)
	for i := range masks {
		if m := &masks[i]; !q.Replace && m.Focus == nil && m.checkSeries(d.manifest) == nil {
			out[dicomOrganOf("", m)] = m
		}
	}
	return out, err
}

func keptOrgan(organ string, m *dicomMaskInfo) dicomOrganResult {
	out := dicomOrganResult{
		Organ: organ, Label: m.Label, Status: dicomOrganFound, Confidence: m.Confidence, MaskKey: m.Key, Kept: true, Source: m.source(), Incomplete: m.Incomplete,
	}
	return out.measured(organ, m.VolumeMm3, m.MeanHu, m.Errors.volumeMm3, m.Errors.meanHu)
}

func (r dicomOrganResult) measured(organ string, mm3 *float64, hu float64, volume, mean *stats.Uncertainty) dicomOrganResult {
	r.MeanHu = new(roundTo(hu, 1))
	r.Uncertainty = dicomErrors{"volumeMl": volume.Times(1e-3, 2), "meanHu": mean}.known()
	if mm3 != nil {
		r.VolumeMl = new(roundTo(*mm3/1000, 2))
	}
	if caveat := dicomOrganCaveats[locate.Organ(organ)]; caveat != "" {
		r.Caveats = append(r.Caveats, caveat)
	}
	return r
}

// oneOrgan finds one organ. Whatever goes wrong is said in its result, so that the
// others are still searched and every mask that was stored is reported.
func (s *Server) oneOrgan(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) dicomOrganResult {
	ctx, cancel, explain := limitSegmentTime(ctx)
	defer cancel()
	mask, err := s.segmentOrgan(ctx, req, memory)
	if err != nil {
		return organWithout(ctx, req, explain(err))
	}
	out := dicomOrganResult{
		Organ: req.Organ, Label: req.Label, Status: dicomOrganFound, Confidence: mask.Confidence, Checks: mask.Checks,
		MaskKey: mask.Key, Source: mask.Source, Incomplete: mask.Incomplete, Fallback: mask.Fallback,
	}
	return out.measured(req.Organ, mask.VolumeMm3, mask.MeanHu, mask.Uncertainty["volumeMm3"], mask.Uncertainty["meanHu"])
}

// organWithout is the result of an organ that got no mask because of err.
func organWithout(ctx context.Context, req *dicomSegmentRequest, err error) dicomOrganResult {
	out := dicomOrganResult{
		Organ: req.Organ, Label: req.Label, Status: dicomOrganNotAssessable, Reason: dicomReasonFailed, Message: "the search failed; the log of the server says why",
	}
	var refused *dicomError
	if !errors.As(err, &refused) {
		slog.ErrorContext(ctx, "DICOM organ not searched", "organ", req.Organ, "err", err)
		return out
	}
	out.Message = refused.message
	switch reason := refused.reason(); {
	case refused == errDicomSegmentTooLong:
		out.Reason, out.Message = dicomReasonTooLong, "the time ran out; search for this organ again"
	case reason == locate.ReasonNotFound:
		out.Status, out.Reason = dicomOrganNotFound, reason
	case refused.status == http.StatusConflict && reason != "":
		out.Reason = reason
	}
	if confidence, ok := refused.detail["confidence"].(float64); ok {
		out.Confidence = &confidence
		out.Checks, _ = refused.detail["checks"].([]locate.Check)
	}
	out.Fallback, _ = refused.detail["fallback"].(*dicomFallback)
	return out
}
