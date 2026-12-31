package main

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"

	"mddb/internal/storage"
)

// The studies of a subject up to the one a report is about, each with the results
// of the analyses there are.

// dicomAnalysisKinds are in the order they are made: the spine helps the others, and
// the wall helps the bowel, the bowel the appendix, and the vessels the attachments of tendons.
var dicomAnalysisKinds = [8]string{dicomAnalysisSpine, dicomAnalysisAorta, dicomAnalysisBody, dicomAnalysisWall, dicomAnalysisBowel, dicomAnalysisVessels, dicomAnalysisAppendix, dicomAnalysisEntheses}

type dicomAnalysedStudy struct {
	key, date string
	// results and from, the key of the series it was measured in, are by analysis.
	results map[string]any
	from    map[string]string
	// best is the series to measure when there is no result, empty when none can
	// be measured.
	best string
}

// analysedStudies returns them by date, that of the report last.
func (s *Server) analysedStudies(ctx context.Context, collection string, study *storage.Doc) ([]dicomAnalysedStudy, error) {
	docs := []storage.Doc{*study}
	if subject := first(study.Meta[dicomMetaSubjectID]); subject != "" {
		all, err := s.dicomDocsByMeta(collection, dicomKindStudy, map[string][]string{dicomMetaSubjectID: {subject}})
		if err != nil {
			return nil, errDicomDocumentRead
		}
		date := first(study.Meta[dicomMetaStudyDate])
		docs = slices.DeleteFunc(all, func(d storage.Doc) bool { return d.Key == study.Key || first(d.Meta[dicomMetaStudyDate]) > date })
		sortByStudyDate(docs)
		docs = append(docs, *study)
	}
	series, err := s.dicomChildDocs(ctx, collection, dicomKindSeries, docs)
	if err != nil {
		return nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	of := groupByParent(series)
	var out []dicomAnalysedStudy
	var failed error
	for i := range docs {
		one := dicomAnalysedStudy{key: docs[i].Key, date: first(docs[i].Meta[dicomMetaStudyDate]), results: map[string]any{}, from: map[string]string{}}
		failed = errors.Join(failed, s.findResults(ctx, collection, &one, of[one.key]))
		if one.best != "" || len(one.results) > 0 || i == len(docs)-1 {
			out = append(out, one)
		}
	}
	return out, failed
}

// findResults takes each result from the first series with one.
func (s *Server) findResults(ctx context.Context, collection string, one *dicomAnalysedStudy, series []storage.Doc) error {
	var failed error
	slices.SortStableFunc(series, betterToMeasure)
	for i := range series {
		if first(series[i].Meta[dicomMetaModality]) != "CT" {
			continue
		}
		d, err := s.openDicomSeries(ctx, collection, series[i].Key)
		if err != nil {
			if refused := (*dicomError)(nil); !errors.As(err, &refused) {
				failed = err // else there are no pixels, for example: nothing was measured in it
			}
			continue
		}
		if d.calibrated {
			one.best = cmp.Or(one.best, d.key)
		}
		for _, kind := range dicomAnalysisKinds {
			if one.results[kind] != nil {
				continue
			}
			if result, _ := s.latestAnalysis(collection, d, kind); result != nil {
				one.results[kind], one.from[kind] = result, d.key
			}
		}
	}
	return failed
}

// betterToMeasure puts the series that shows most of the body first, and of those
// that show about the same the one with the thinnest slices.
func betterToMeasure(a, b storage.Doc) int {
	of := func(d *storage.Doc) (float64, float64) {
		m := dicomMeta(d.Meta)
		return math.Round(derefFloat64(m.number(dicomMetaCoverageMm), 0) / 50), derefFloat64(m.number(dicomMetaSliceThickness), math.Inf(1))
	}
	longA, thinA := of(&a)
	longB, thinB := of(&b)
	return cmp.Or(cmp.Compare(longB, longA), cmp.Compare(thinA, thinB), cmp.Compare(a.Key, b.Key))
}
