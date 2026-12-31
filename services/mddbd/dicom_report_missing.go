package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"mddb/internal/aorta"
	"mddb/internal/appendix"
	"mddb/internal/bodycomp"
	"mddb/internal/bowel"
	"mddb/internal/entheses"
	"mddb/internal/spine"
	"mddb/internal/storage"
	"mddb/internal/vessels"
	"mddb/internal/wall"
)

// Measuring for a report what was not measured yet, when the request asks for it
// with measureMissing. It is the same work as the requests for the analyses, one
// after the other in their places and within their memory.

// dicomMissingDeadline bounds the work of one report. What is left is measured by
// the next one.
const dicomMissingDeadline = 5 * time.Minute

// dicomMissed has the reasons why a series could not be measured, by study and
// analysis.
type dicomMissed map[[2]string]string

func (m dicomMissed) reason(d *dicomAnalysedStudy, kind string) string {
	if d.best == "" {
		return dicomNotMeasurable
	}
	return cmp.Or(m[[2]string{d.key, kind}], dicomNotMeasured)
}

// measureMissing makes the analyses that no result is there of, in the best series
// of each study.
func (s *Server) measureMissing(ctx context.Context, collection string, study *storage.Doc) (dicomMissed, error) {
	studies, err := s.analysedStudies(ctx, collection, study)
	if err != nil {
		return nil, err
	}
	work, cancel := context.WithTimeout(ctx, dicomMissingDeadline)
	defer cancel()
	missed := dicomMissed{}
	for i := range studies {
		d := &studies[i]
		for _, kind := range dicomAnalysisKinds {
			if d.best == "" || d.results[kind] != nil {
				continue
			}
			if err := s.measureKind(work, collection, d.best, kind); err != nil {
				missed[[2]string{d.key, kind}] = dicomNotMeasured + ": " + missedReason(err)
			}
		}
	}
	return missed, ctx.Err()
}

func (s *Server) measureKind(ctx context.Context, collection, key, kind string) (err error) {
	switch kind {
	case dicomAnalysisSpine:
		_, err = analyseDicom(ctx, s, collection, key, dicomSpineAnalyser(spine.Options{}), false)
	case dicomAnalysisAorta:
		_, err = analyseDicom(ctx, s, collection, key, dicomAortaAnalyser(aorta.Options{}), false)
	case dicomAnalysisWall:
		_, err = s.measureWall(ctx, collection, key, wall.Options{}, false)
	case dicomAnalysisBowel:
		_, _, err = s.measureBowel(ctx, collection, key, bowel.Options{}, false)
	case dicomAnalysisVessels:
		_, _, err = s.measureVessels(ctx, collection, key, vessels.Options{}, false)
	case dicomAnalysisAppendix:
		_, _, err = s.measureAppendix(ctx, collection, key, appendix.Options{})
	case dicomAnalysisEntheses:
		_, _, err = s.measureEntheses(ctx, collection, key, entheses.Options{})
	default:
		_, err = analyseDicom(ctx, s, collection, key, dicomBodyAnalyser(bodycomp.Options{}), false)
	}
	return err
}

// missedReason is the refusal of a series, or that another try can work.
func missedReason(err error) string {
	var refused *dicomError
	if errors.As(err, &refused) && refused.status != http.StatusServiceUnavailable {
		return refused.message
	}
	return "the server had no time or memory for it, ask again later"
}
