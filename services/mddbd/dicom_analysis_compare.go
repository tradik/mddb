package main

import (
	"errors"
	"maps"

	"mddb/internal/segment"
)

// Two dates of one subject.

// dicomAnalysisPair names the series of a comparison.
type dicomAnalysisPair struct {
	Collection string `json:"collection"`
	BeforeKey  string `json:"beforeKey"`
	AfterKey   string `json:"afterKey"`
}

func (q *dicomAnalysisPair) collectionName() string { return q.Collection }

// takesPlaceItself: see dicomAnalysisTarget.
func (*dicomAnalysisPair) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

func (q *dicomAnalysisPair) validate() error {
	if err := checkDicomSeries(q.Collection, q.BeforeKey); err != nil {
		return dicomEntryError("beforeKey", err)
	}
	if err := checkDicomSeries(q.Collection, q.AfterKey); err != nil {
		return dicomEntryError("afterKey", err)
	}
	if q.BeforeKey == q.AfterKey {
		return dicomInvalid("beforeKey and afterKey name the same series")
	}
	return nil
}

// dicomPairHead says which series an answer compares.
type dicomPairHead struct {
	Collection string `json:"collection"`
	BeforeKey  string `json:"beforeKey"`
	AfterKey   string `json:"afterKey"`
	BeforeDate string `json:"beforeDate"`
	AfterDate  string `json:"afterDate"`
}

// dicomPairAnswer is the part of the answer the comparisons share.
type dicomPairAnswer struct {
	dicomPairHead

	// The reductions are absent for a series measured in all its voxels.
	BeforeReduced *segment.Reduction `json:"beforeReducedResolution,omitempty"`
	AfterReduced  *segment.Reduction `json:"afterReducedResolution,omitempty"`
}

// noted puts in front of warnings that a series was measured at reduced resolution.
func (p *dicomPairAnswer) noted(warnings []string) []string {
	out := []string{}
	if p.BeforeReduced != nil {
		out = append(out, "The earlier series: "+p.BeforeReduced.Reason)
	}
	if p.AfterReduced != nil {
		out = append(out, "The later series: "+p.AfterReduced.Reason)
	}
	return append(out, warnings...)
}

// comparedPair checks that two results may be compared: of one subject, and
// not the later one first. days is nil when a date is not known.
func comparedPair[R any](q *dicomAnalysisPair, before, after *dicomAnalysed[R]) (answer dicomPairAnswer, days *int, err error) {
	answer = dicomPairAnswer{dicomPairHead{q.Collection, q.BeforeKey, q.AfterKey, before.date(), after.date()}, before.reduced, after.reduced}
	if before.series.text(dicomMetaSubjectID) != after.series.text(dicomMetaSubjectID) {
		return answer, nil, dicomInvalid("the two series are of different subjects")
	}
	days = daysBetween(answer.BeforeDate, answer.AfterDate)
	if days != nil && *days < 0 {
		return answer, nil, dicomInvalid("the series of beforeKey is the later one")
	}
	return answer, days, nil
}

// analysePair measures both series, one after the other.
func analysePair[R any](q *dicomAnalysisPair, analyse func(key string) (*dicomAnalysed[R], error)) (before, after *dicomAnalysed[R], err error) {
	if before, err = analyse(q.BeforeKey); err != nil {
		return nil, nil, dicomOfSeries("before", err)
	}
	if after, err = analyse(q.AfterKey); err != nil {
		return nil, nil, dicomOfSeries("after", err)
	}
	return before, after, nil
}

// dicomOfSeries adds to a refusal which of the two series it is about.
func dicomOfSeries(which string, err error) error {
	var refused *dicomError
	if !errors.As(err, &refused) {
		return err
	}
	of := *refused
	of.detail = map[string]any{"series": which}
	maps.Copy(of.detail, refused.detail)
	return &of
}
