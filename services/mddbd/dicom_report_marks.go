package main

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"mddb/internal/aorta"
	"mddb/internal/appendix"
	"mddb/internal/bowel"
	"mddb/internal/entheses"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/vessels"
	"mddb/internal/wall"
)

// What a clinician decided about the places an analysis of a whole series lists.
// The key of such a decision is that of an entry of a review
// (dicom_report_decisions.go), with the analysis and the kind of the place first:
// {series}/findings/wall-possiblewalldefect-…-{slice}-{row}-{column}.

// dicomMarkPlace is a listed place: its name, with which the key goes on after the
// analysis, and its centre.
type dicomMarkPlace struct {
	name   string
	centre segment.Point
}

// dicomMarkPlaces has the places of a result, in the order of the marks in a report.
// An analysis that is not here has no decisions in the report.
var dicomMarkPlaces = map[string]func(result any) []dicomMarkPlace{
	// Several limits can be reached at one place, so the measurement tells them apart.
	dicomAnalysisSpine: func(result any) (out []dicomMarkPlace) {
		for i, levels := 0, result.(*spine.Spine).LevelsToReview; i < len(levels); i++ {
			out = append(out, dicomMarkPlace{levels[i].Kind + " " + levels[i].Measurement, levels[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisAorta: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*aorta.Aorta).PlacesToReview; i < len(places); i++ {
			out = append(out, dicomMarkPlace{places[i].Kind + " " + places[i].Measurement, places[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisWall: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*wall.Wall).PlacesToReview; i < len(places); i++ {
			out = append(out, dicomMarkPlace{places[i].Kind, places[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisBowel: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*bowel.Bowel).PlacesToReview; i < len(places); i++ {
			out = append(out, dicomMarkPlace{places[i].Kind, places[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisVessels: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*vessels.Vessels).PlacesToReview; i < len(places); i++ {
			out = append(out, dicomMarkPlace{places[i].Kind, places[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisAppendix: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*appendix.Appendix).PlacesToReview; i < len(places); i++ {
			out = append(out, dicomMarkPlace{places[i].Kind, places[i].Centre.Voxel})
		}
		return out
	},
	dicomAnalysisEntheses: func(result any) (out []dicomMarkPlace) {
		for i, places := 0, result.(*entheses.Entheses).PlacesToReview; i < len(places); i++ {
			p := &places[i]
			out = append(out, dicomMarkPlace{p.Kind + " " + p.Side + " " + p.Site, p.Centre.Voxel})
		}
		return out
	},
}

// dicomMarkDecision is what was decided about one place.
type dicomMarkDecision struct {
	// Place names it as in the notes.
	Place  string `json:"place"`
	Status string `json:"status"` // confirmed or rejected
	// DecidedAt is when the clinician decided, DecidedBy the user name.
	DecidedAt   string `json:"decidedAt,omitempty"`
	DecidedBy   string `json:"decidedBy,omitempty"`
	DecisionKey string `json:"decisionKey,omitempty"`
}

// markDecisions reads the decisions about the places of all these studies.
func (s *Server) markDecisions(collection string, studies []dicomAnalysedStudy) (*dicomDecisions, error) {
	var from, kinds []string
	for kind := range dicomMarkPlaces {
		kinds = append(kinds, kind)
		for i := range studies {
			if key := studies[i].from[kind]; key != "" && !slices.Contains(from, key) {
				from = append(from, key)
			}
		}
	}
	if len(from) == 0 {
		return &dicomDecisions{}, nil
	}
	findings, err := s.dicomDocsByMeta(collection, dicomKindFinding, map[string][]string{metaParent: from})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	return decisionsOf(findings, kinds), nil
}

var notInKey = regexp.MustCompile(`[^a-z0-9]+`)

// keyPart is a text as a part of a document key, made as the viewer makes it.
func keyPart(text string) string { return notInKey.ReplaceAllString(strings.ToLower(text), "-") }

// marks has the decision about each place of a result, nil without one.
func (d *dicomDecisions) marks(kind, seriesKey string, result any) []*dicomDecision {
	list := dicomMarkPlaces[kind]
	if list == nil || result == nil {
		return nil
	}
	var out []*dicomDecision
	for _, p := range list(result) {
		half := func(v float64) int { return int(math.Floor(v + 0.5)) } // as the viewer rounds
		at := centrePlace(dicomSeed{half(p.centre.Slice), half(p.centre.Row), half(p.centre.Column)})
		out = append(out, d.about(seriesKey, kind+"-"+keyPart(p.name), at))
	}
	return out
}

func (d *dicomDecision) status() string {
	if d.confirmed {
		return "confirmed"
	}
	return "rejected"
}

// words begin the line of a place that was decided about.
func (d *dicomDecision) words() string {
	return sentenceStart(d.status()) + " by a clinician on " + d.at[:len("2006-01-02")] + ", "
}

// addTo says in a section and at the earlier dates what was decided.
func (d *dicomDecisions) addTo(section *dicomReportSection, kind string, studies []dicomAnalysedStudy) {
	own := &studies[len(studies)-1]
	section.decided(d.marks(kind, own.from[kind], own.results[kind]))
	if own.results[kind] != nil {
		section.notListed(d.unused(own.from[kind] + "/findings/" + kind + "-"))
	}
	for i := range studies { // the dates are those of the studies
		at := &section.OverTime.Dates[i]
		for n, made := range d.marks(kind, studies[i].from[kind], studies[i].results[kind]) {
			if made != nil {
				at.ToReview[n] = made.words() + at.ToReview[n]
			}
		}
	}
}

const dicomToReview = "To review, "

// decided replaces how the note of each place begins. The notes list the places in
// their order.
func (s *dicomReportSection) decided(marks []*dicomDecision) {
	n := 0
	for i, note := range s.Notes {
		text, isMark := strings.CutPrefix(note, dicomToReview)
		if !isMark || n >= len(marks) {
			continue
		}
		made := marks[n]
		if n++; made == nil {
			continue
		}
		s.Notes[i] = made.words() + text
		place, _, _ := strings.Cut(text, ": ")
		s.Decisions = append(s.Decisions, dicomMarkDecision{place, made.status(), made.at, made.by, made.key})
	}
}

// notListed names the confirmed places that a later measurement does not list.
func (s *dicomReportSection) notListed(made []*dicomDecision) {
	for _, d := range made {
		s.note("%sbut no longer listed at that place: the series was measured again since, or with other options.", d.words())
	}
}

// unused are the confirmed decisions with such a key no place was found for.
func (d *dicomDecisions) unused(prefix string) (out []*dicomDecision) {
	for _, made := range d.list {
		if made.confirmed && !made.used && strings.HasPrefix(made.key, prefix) {
			out = append(out, made)
		}
	}
	return out
}
