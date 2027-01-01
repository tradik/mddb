package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"mddb/internal/storage"
)

// The decisions of a patient's history about the places an analysis of a whole
// series lists (dicom_report_marks.go). They have no finding of their own: a place is
// not followed from study to study.

const (
	dicomPlaceListed    = "listed"
	dicomPlaceNotListed = "notListed"
)

// dicomFindingsPart stands between the key of a series and the name of a decision.
const dicomFindingsPart = "/findings/"

type dicomHistoryPlaces struct {
	decisions *dicomDecisions
	at        map[*dicomDecision]dicomHistoryPlace
	measured  map[string]bool // how the keys of a kept result begin
}

func newHistoryPlaces(findings []storage.Doc) *dicomHistoryPlaces {
	return &dicomHistoryPlaces{
		decisions: decisionsOf(findings, slices.Collect(maps.Keys(dicomMarkPlaces))),
		at:        map[*dicomDecision]dicomHistoryPlace{}, measured: map[string]bool{},
	}
}

func placeKeys(analysis, seriesKey string) string {
	return seriesKey + dicomFindingsPart + analysis + "-"
}

// find looks up which places of a kept result were decided about.
func (p *dicomHistoryPlaces) find(analysis, seriesKey string, result any) {
	p.measured[placeKeys(analysis, seriesKey)] = true
	for i, made := range p.decisions.marks(analysis, seriesKey, result) {
		if made != nil {
			p.at[made] = dicomHistoryPlace{analysis, dicomPlaceListed, dicomMarkPlaces[analysis](result)[i].name}
		}
	}
}

// about says what a decision is about. What the key says of a place that is not
// listed was written by a client, so only the analysis is taken from it.
func (p *dicomHistoryPlaces) about(made *dicomDecision) dicomHistoryPlace {
	if place, listed := p.at[made]; listed {
		return place
	}
	seriesKey, name, _ := strings.Cut(made.key, dicomFindingsPart)
	analysis, _, _ := strings.Cut(name, "-")
	state := dicomStateNotAnalysed
	if p.measured[placeKeys(analysis, seriesKey)] {
		state = dicomPlaceNotListed
	}
	return dicomHistoryPlace{Analysis: analysis, State: state}
}

// addPlaces adds what the clinician decided about places, after the decisions about
// findings.
func (b *dicomHistoryBuilder) addPlaces() {
	for i, made := range b.places.decisions.list {
		seriesKey, _, _ := strings.Cut(made.key, dicomFindingsPart)
		b.add(dicomHistoryEntry{
			Type: dicomEntryDecision, Ref: fmt.Sprintf("decision%d", len(b.decisions.list)+i+1),
			Decision: &dicomHistoryDecision{Key: made.key, Status: made.status(), StudyRef: b.refOf(seriesKey), Place: new(b.places.about(made)), DecidedBy: made.by},
		}, made.at[:len("2006-01-02")])
	}
}
