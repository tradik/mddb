package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
	json "mddb/internal/jsonx"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/vessels"
	"mddb/internal/wall"
)

// Measuring the spine, the aorta and the build of the body in a whole series
// (packages spine, aorta and bodycomp). What the three have in common is here:
// reading a series, the limits of the work, keeping results
// (dicom_analysis_cache.go), storing masks (dicom_analysis_masks.go) and
// comparing two dates (dicom_analysis_compare.go).

// The analyses. The names are those of the routes, of the audit events and of
// the fields in the answers.
const (
	dicomAnalysisSpine = "spine"
	dicomAnalysisAorta = "aorta"
	dicomAnalysisBody  = "body"
)

// dicomAnalysisDisclaimer accompanies every answer of an analysis.
const dicomAnalysisDisclaimer = "Measurements and marks for a clinician to assess, no diagnosis. An empty list does not mean that nothing is there."

var (
	errDicomAnalysisTooLong = dicomErrorf(http.StatusConflict, "measuring the series took too long and was stopped")
)

// dicomRefusal is a refusal with a code, whose text is there as message too.
func dicomRefusal(status int, reason, message string) error {
	return &dicomError{status: status, message: message, detail: map[string]any{"reason": reason, "message": message}}
}

// dicomAnalyser is one of the analyses with its options. R is its result.
type dicomAnalyser[R any] struct {
	kind string
	// options are those of the caller; results are kept by them.
	options any
	// prepare looks up what else goes into the analysis; nil for nothing.
	prepare func(context.Context, *dicomAnalysisInput) error
	// bytes is the memory run takes at most.
	bytes func(*dicomAnalysisInput) int64
	// run measures. The result holds no masks: they are returned apart, so that
	// a kept result is small.
	run func(context.Context, *dicomAnalysisInput) (*R, []*dicomNewMask, error)
	// reduced is what a result says of a smaller volume; nil for an analysis that
	// needs every voxel.
	reduced func(*R) dicomReducedFields
}

// dicomAnalysed is what an analysis gave.
type dicomAnalysed[R any] struct {
	result *R
	series dicomMeta
	// spineUsed: the spine of the series went into it.
	spineUsed bool
	// masks are the stored ones, in the order they were made.
	masks []dicomStoredPart
	// reduced is set for a result of a smaller volume.
	reduced *segment.Reduction
}

func (a *dicomAnalysed[R]) date() string { return a.series.text(dicomMetaStudyDate) }

// analyseDicom measures a series, or returns the result kept or stored of it. To store
// the masks it always measures: they are not kept.
func analyseDicom[R any](ctx context.Context, s *Server, collection, key string, a dicomAnalyser[R], store bool) (*dicomAnalysed[R], error) {
	if store {
		if err := s.mayStoreDicom(ctx, collection); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeoutCause(ctx, dicomSegmentDeadline, errDicomAnalysisTooLong)
	defer cancel()
	memory := &dicomMemory{}
	defer memory.release()
	doc, err := s.loadDicomSeriesDoc(ctx, collection, key)
	if err != nil {
		return nil, err
	}
	out := &dicomAnalysed[R]{series: dicomMeta(doc.Meta)}
	var masks []*dicomNewMask
	var measured *dicomAnalysisName // of a new result
	err = s.readDicomSeries(ctx, collection, key, func(d *dicomSeries) error {
		in, err := s.newDicomAnalysisInput(d, collection, out.series)
		if err == nil && a.prepare != nil {
			err = a.prepare(ctx, in)
		}
		if err != nil {
			return err
		}
		out.spineUsed = in.spine != nil
		name := in.name(a.kind, a.options)
		if kept, ok := dicomAnalyses.find(name).(*R); ok && !store {
			out.result = kept
			return nil
		}
		slot := dicomAnalysisSlot(a.kind, a.options)
		if saved, options := s.savedAnalysis(collection, d, a.kind, slot); options == name.options && !store && s.stillReduced(a.reductionOf(saved)) {
			out.result, _ = saved.(*R)
			dicomAnalyses.keep(name, out.result)
			return nil
		}
		if out.result, masks, err = measureDicom(ctx, in, a, memory, store); err == nil {
			dicomAnalyses.keep(name, out.result)
			measured = &name
		}
		return err
	})
	if err == nil && measured != nil {
		s.saveAnalysis(ctx, collection, key, *measured, a.options, out.result)
	}
	if err == nil {
		out.masks, err = s.storeDicomParts(ctx, collection, key, masks)
	}
	if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(ctx), errDicomAnalysisTooLong) {
		err = errDicomAnalysisTooLong
	}
	if err != nil {
		return nil, err
	}
	out.reduced = a.reductionOf(out.result)
	return out, nil
}

// dicomAnalysisError turns an error of the packages into a refusal. One of the
// series itself is returned as it is.
func dicomAnalysisError(err error) error {
	for _, invalid := range []error{spine.ErrOptions, aorta.ErrOptions, trunk.ErrOptions, vessels.ErrOptions} {
		if errors.Is(err, invalid) {
			return dicomInvalid("%s", plainError(err))
		}
	}
	for _, apart := range []error{spine.ErrNoMatch, aorta.ErrNoMatch, bodycomp.ErrNoMatch, wall.ErrNoMatch, bowel.ErrNoMatch, vessels.ErrNoMatch} {
		if errors.Is(err, apart) {
			return dicomRefusal(http.StatusConflict, "noMatch", plainError(err))
		}
	}
	if errors.Is(err, vessels.ErrPhase) {
		return dicomRefusal(http.StatusConflict, "phase", plainError(err))
	}
	if reason, message, _ := refusalOf(err); reason != "" {
		status := http.StatusUnprocessableEntity
		if reason == spine.ReasonTooLarge {
			status = http.StatusRequestEntityTooLarge
		}
		return dicomRefusal(status, reason, message)
	}
	return err
}

// plainError is the text of an error without the names a package puts in front.
func plainError(err error) string {
	text := err.Error()
	for _, start := range []string{"spine: ", "aorta: ", "bodycomp: ", "wall: ", "bowel: ", "vessels: ", "appendix: ", "entheses: ", "invalid options: "} {
		text = strings.TrimPrefix(text, start)
	}
	return text
}

// liftAnalysisDeadline gives the answer the time of so many analyses.
func liftAnalysisDeadline(w http.ResponseWriter, r *http.Request, analyses int) {
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Duration(analyses)*dicomSegmentDeadline + dicomSegmentAnswerTime))
}

// serveAnalysis serves one of the routes. Storing masks is decided by a field of
// the request, so the permission for it is checked by analyseDicom.
func serveAnalysis[Q any, Req interface {
	*Q
	dicomRequest
}, Resp any](s *Server, w http.ResponseWriter, r *http.Request, analyses int, run func(context.Context, Req) (Resp, error)) {
	liftAnalysisDeadline(w, r, analyses)
	serveDicom(s, w, r, dicomEndpoint[Req, Resp]{
		method: http.MethodPost, run: run, write: writeDicomJSON[Resp],
		decode: func(r *http.Request) (Req, error) {
			req := Req(new(Q))
			return req, decodeDicomBody(r, req)
		},
	})
}

// dicomAnalysisText is a part of the name of a kept result.
func dicomAnalysisText(v any) string {
	text, _ := json.Marshal(v) // numbers and strings: always encodes
	return string(text)
}
