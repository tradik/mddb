package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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

// Collecting the entries of a patient's history.

type dicomHistoryBuilder struct {
	s          *Server
	collection string
	timeline   *dicomTimelineResponse
	masks      []dicomMaskInfo
	stale      map[string]bool // by key of a mask
	decisions  *dicomDecisions
	places     *dicomHistoryPlaces
	findings   []storage.Doc
	explained  []storage.Doc
	events     []dicomEvent
	facts      []dicomFactEntry
	measured   map[int][]dicomMeasuredInput // by study
	calculated []dicomStoredHypothesis
	// studyOf is the place of a study in the timeline by the key of its series
	// and its own.
	studyOf map[string]int
	out     *dicomPatientHistory
}

// newHistoryBuilder reads all that is stored about a subject.
func (s *Server) newHistoryBuilder(ctx context.Context, q *dicomHistoryRequest, subjectStudies []storage.Doc) (*dicomHistoryBuilder, error) {
	timeline, err := s.dicomTimeline(ctx, &dicomTimelineRequest{Collection: q.Collection, SubjectID: q.SubjectID})
	if err != nil {
		return nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	b := &dicomHistoryBuilder{s: s, collection: q.Collection, timeline: timeline, stale: map[string]bool{}, studyOf: map[string]int{}, measured: map[int][]dicomMeasuredInput{}}
	var studies, series []string
	for i := range timeline.Studies {
		study := &timeline.Studies[i]
		studies, b.studyOf[study.Key] = append(studies, study.Key), i
		for j := range study.Series {
			series, b.studyOf[study.Series[j].Key] = append(series, study.Series[j].Key), i
			for _, mask := range study.Series[j].Masks {
				b.stale[mask.Key] = mask.Stale
			}
		}
	}
	children := func(kind string, parents []string) []storage.Doc {
		docs, childErr := s.dicomDocsByMeta(q.Collection, kind, map[string][]string{metaParent: parents})
		err = errors.Join(err, childErr)
		return docs
	}
	b.masks = s.finishedMasks(q.Collection, children(dicomKindMask, series))
	b.findings, b.explained = children(dicomKindFinding, series), children(dicomKindExplanation, studies)
	b.decisions, b.places = newDicomDecisions(b.findings), newHistoryPlaces(b.findings)
	if err != nil {
		return nil, errDicomDocumentRead
	}
	if b.events, err = s.eventsOf(q.Collection, q.SubjectID); err != nil {
		return nil, err
	}
	if b.facts, err = s.factsOf(q.Collection, q.SubjectID, subjectStudies); err != nil {
		return nil, err
	}
	if b.calculated, err = s.hypothesesOf(q.Collection, q.SubjectID); err != nil {
		return nil, err
	}
	b.out = &dicomPatientHistory{
		Collection: q.Collection, SubjectID: q.SubjectID, StudiesTotal: timeline.Total, Truncated: timeline.Truncated,
		Entries: []dicomHistoryEntry{}, Organs: []dicomHistoryOrgan{}, Findings: []dicomHistoryFinding{}, Disclaimer: dicomHistoryDisclaimer,
	}
	return b, nil
}

func studyRef(i int) string { return fmt.Sprintf("study%d", i+1) }

// refOf names the study of a series or a study by key, empty for one that was
// left out.
func (b *dicomHistoryBuilder) refOf(key string) string {
	if i, known := b.studyOf[key]; known {
		return studyRef(i)
	}
	return ""
}

func (b *dicomHistoryBuilder) at(i int) dicomHistoryAt {
	return dicomHistoryAt{StudyRef: studyRef(i), StudyDate: b.timeline.Studies[i].StudyDate}
}

func (b *dicomHistoryBuilder) add(e dicomHistoryEntry, date string) *dicomHistoryEntry {
	e.Date, e.day = date, date
	b.out.Entries = append(b.out.Entries, e)
	return &b.out.Entries[len(b.out.Entries)-1]
}

func (b *dicomHistoryBuilder) addStudies(ctx context.Context) {
	for i := range b.timeline.Studies {
		from := &b.timeline.Studies[i]
		study := &dicomHistoryStudy{Key: from.Key, Modality: from.Modality, BodyPart: from.BodyPart, Series: []dicomHistorySeries{}}
		for j := range from.Series {
			series := &from.Series[j]
			study.Series = append(study.Series, dicomHistorySeries{
				Key: series.Key, Modality: series.Modality, BodyPart: series.BodyPart, SliceCount: series.SliceCount, HasPixels: series.HasPixels,
				Analyses: b.analyses(ctx, series.Key),
			})
		}
		b.add(dicomHistoryEntry{Type: dicomEntryStudy, Ref: studyRef(i), Study: study}, from.StudyDate)
	}
}

// analyses are the results that are kept of a series.
func (b *dicomHistoryBuilder) analyses(ctx context.Context, seriesKey string) []dicomHistoryAnalysis {
	out := []dicomHistoryAnalysis{{Analysis: dicomAnalysisSpine}, {Analysis: dicomAnalysisAorta}, {Analysis: dicomAnalysisBody}, {Analysis: dicomAnalysisWall}, {Analysis: dicomAnalysisBowel}, {Analysis: dicomAnalysisVessels}, {Analysis: dicomAnalysisAppendix}, {Analysis: dicomAnalysisEntheses}}
	d, err := b.s.openDicomSeries(ctx, b.collection, seriesKey)
	for i := range out {
		out[i].State = dicomStateNotAnalysed
		if err != nil {
			continue // no pixels, and so no measurements
		}
		kept, _ := b.s.latestAnalysis(b.collection, d, out[i].Analysis)
		var section *dicomReportSection
		switch v := kept.(type) {
		case *spine.Spine:
			section = reportSpine(v)
		case *aorta.Aorta:
			section = reportAorta(v)
		case *bodycomp.Body:
			section = reportBody(v)
		case *wall.Wall:
			section = reportWall(v)
		case *bowel.Bowel:
			section = reportBowel(v)
		case *vessels.Vessels:
			section = reportVessels(v)
		case *appendix.Appendix:
			section = reportAppendix(v)
		case *entheses.Entheses:
			section = reportEntheses(v)
		default:
			continue
		}
		out[i].State = dicomStateMeasured
		b.places.find(out[i].Analysis, seriesKey, kept)
		b.measure(seriesKey, section)
		for _, m := range section.Measures {
			out[i].Measures = append(out[i].Measures, dicomHistoryMeasure{m.Name, m.Value, m.Unit, m.Uncertainty})
		}
	}
	return out
}

// addOrgans lists each organ that has a mask, at every study.
func (b *dicomHistoryBuilder) addOrgans() {
	of := make([]map[string]dicomMaskInfo, len(b.timeline.Studies)) // by organ
	var organs []string
	for i := range of {
		of[i] = map[string]dicomMaskInfo{}
		for _, mask := range reportedMasks(b.masksOf(i), b.decisions) {
			organ := dicomOrganOf("", &mask)
			of[i][organ], organs = mask, append(organs, organ)
		}
	}
	slices.Sort(organs)
	for _, organ := range slices.Compact(organs) {
		o := dicomHistoryOrgan{Organ: organ, Dates: make([]dicomHistorySize, len(of))}
		for i := range of {
			o.Dates[i] = dicomHistorySize{dicomHistoryAt: b.at(i), State: dicomStateNotAnalysed}
			if mask, found := of[i][organ]; found {
				o.Dates[i].measured(&mask, b.stale[mask.Key])
			}
		}
		b.out.Organs = append(b.out.Organs, o)
	}
}

// masksOf are the masks of the study at place i of the timeline.
func (b *dicomHistoryBuilder) masksOf(i int) (out []dicomMaskInfo) {
	for _, mask := range b.masks {
		if b.studyOf[mask.SeriesKey] == i {
			out = append(out, mask)
		}
	}
	return out
}

// measured fills in what is known from the mask of the organ.
func (d *dicomHistorySize) measured(mask *dicomMaskInfo, stale bool) {
	d.State, d.MaskKey, d.Incomplete = dicomStateMeasured, mask.Key, mask.Incomplete
	if stale {
		d.State = dicomStateStale
	}
	d.MeanHu, d.Uncertainty = new(roundTo(mask.MeanHu, 1)), dicomErrors{"meanHu": mask.Errors.meanHu}
	if mask.VolumeMm3 != nil {
		d.VolumeMl, d.Uncertainty["volumeMl"] = new(roundTo(*mask.VolumeMm3/1000, 2)), mask.Errors.volumeMm3.Times(1e-3, 3)
	}
	d.Uncertainty.known()
}

// inOrder sorts the entries and counts the days between them.
func (b *dicomHistoryBuilder) inOrder() {
	entries := b.out.Entries
	slices.SortStableFunc(entries, func(a, b dicomHistoryEntry) int { return strings.Compare(a.day, b.day) })
	first := ""
	for i := range entries {
		if first == "" {
			first = entries[i].day
		}
		entries[i].DaysFromFirst = daysBetween(first, entries[i].day)
		if i > 0 {
			entries[i].DaysSincePrevious = daysBetween(entries[i-1].day, entries[i].day)
		}
	}
	b.out.Patient.countDays(first)
	for i := range b.out.Organs {
		for j := range b.out.Organs[i].Dates {
			d := &b.out.Organs[i].Dates[j]
			d.DaysFromFirst = daysBetween(first, d.StudyDate)
		}
	}
	for i := range b.out.Findings {
		for j := range b.out.Findings[i].Dates {
			d := &b.out.Findings[i].Dates[j]
			d.DaysFromFirst = daysBetween(first, d.StudyDate)
		}
	}
}
